package importer

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path"
 "path/filepath"
 "reflect"
 "strings"
 "time"

 "github.com/pkg/sftp"
 integration "github.com/PlakarKorp/integration-sdk"
 "github.com/PlakarKorp/integration-sdk/location"
 "example.com/plakar-integration-sylve/internal/runner"
 "example.com/plakar-integration-sylve/internal/sylve"
)

const protocolName = "sylve+backup"

func init() { if err := integration.RegisterImporter(protocolName, 0, NewSylveImporter); err != nil { panic(err) } }

type pendingSnapshot struct { dataset, snap string }

type SylveImporter struct {
 cfg        *sylve.Config
 r          runner.Runner
 label      string
 sftpClient *sftp.Client
 pending    []pendingSnapshot
}

func NewSylveImporter(ctx context.Context, opts *integration.Options, name string, config map[string]string) (integration.Importer, error) {
 cfg, err := sylve.ParseConfig(config)
 if err != nil { return nil, err }
 r, err := sylve.NewRunner(cfg)
 if err != nil { return nil, err }
 label := ""
 if cfg.Guest != "" {
  if g, gerr := sylve.ResolveGuest(ctx, r, cfg); gerr == nil { label = sylve.GuestLabel(g) }
 }
 return &SylveImporter{cfg: cfg, r: r, label: label}, nil
}
func (s *SylveImporter) Origin() string { if s.label != "" { return s.label }; return s.cfg.Origin() }
func (s *SylveImporter) Type() string { return protocolName }
func (s *SylveImporter) Root() string { return "/" }
func (s *SylveImporter) Flags() location.Flags { return location.FLAG_STREAM }
func (s *SylveImporter) Ping(ctx context.Context) error { return sylve.CheckZFS(ctx, s.r) }
func (s *SylveImporter) Close(ctx context.Context) error {
 for _, p := range s.pending { sylve.DestroySnapshot(context.Background(), s.r, p.dataset, p.snap) }
 s.pending = nil
 if s.sftpClient != nil { _ = s.sftpClient.Close(); s.sftpClient = nil }
 return s.r.Close()
}

func (s *SylveImporter) Import(ctx context.Context, records chan<- *integration.Record, results <-chan *integration.Result) (map[string]string, error) {
 defer close(records)
 if err := s.Ping(ctx); err != nil { return nil, err }
 guest, err := sylve.ResolveGuest(ctx, s.r, s.cfg)
 if err != nil { return nil, err }
 snap := sylve.SnapshotName()
 if err := sylve.CreateSnapshot(ctx, s.r, guest.Dataset, snap); err != nil { return nil, err }
 manifest := sylve.Manifest{Format: 1, Kind: guest.Kind, ID: guest.ID, Name: guest.Name, Dataset: guest.Dataset, Snapshot: snap, Created: time.Now().UTC().Format(time.RFC3339)}
 if (guest.Kind == "jail" || guest.Kind == "container") && s.cfg.Format != "dataset" {
  if err := s.emitFiles(ctx, records, guest, snap); err != nil {
   sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap)
   return nil, err
  }
  s.pending = append(s.pending, pendingSnapshot{dataset: guest.Dataset, snap: snap})
  return nil, nil
 }
 if guest.Kind == "vm" {
  manifest.Mode = "snapshot-only"
  mdata, err := json.MarshalIndent(manifest, "", "  ")
  if err != nil { sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap); return nil, err }
  mdata = append(mdata, '\n')
  if err := emit(ctx, records, record("manifest.json", int64(len(mdata)), io.NopCloser(bytes.NewReader(mdata)))); err != nil {
   sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap)
   return nil, err
  }
  return nil, nil
 }
 mdata, err := json.MarshalIndent(manifest, "", "  ")
 if err != nil { sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap); return nil, err }
 mdata = append(mdata, '\n')
 if err := emit(ctx, records, record("manifest.json", int64(len(mdata)), io.NopCloser(bytes.NewReader(mdata)))); err != nil { sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap); return nil, err }
 sr, err := sylve.NewSendReader(ctx, s.r, guest.Dataset, snap)
 if err != nil { return nil, err }
 if err := emit(ctx, records, record("dataset.zfs", -1, sr)); err != nil { _ = sr.Close(); return nil, err }
 return nil, nil
}

func (s *SylveImporter) emitFiles(ctx context.Context, records chan<- *integration.Record, guest sylve.Guest, snap string) error {
 stdout, stderr, err := s.r.Run(ctx, "zfs", "list", "-H", "-o", "mountpoint", guest.Dataset)
 if err != nil { return fmt.Errorf("zfs mountpoint failed: %w: %s", err, strings.TrimSpace(stderr)) }
 mp := strings.TrimSpace(stdout)
 if mp == "" || mp == "-" || !strings.HasPrefix(mp, "/") { return fmt.Errorf("invalid mountpoint %q", mp) }
 root := path.Join(mp, ".zfs", "snapshot", snap)
 if s.cfg.Mode == "remote" {
  sr, ok := s.r.(interface{ SFTP() (*sftp.Client, error) })
  if !ok { return fmt.Errorf("sftp unavailable in remote mode") }
  cl, err := sr.SFTP(); if err != nil { return err }
  s.sftpClient = cl
  return walkSFTP(ctx, records, cl, root)
 }
 return walkLocal(ctx, records, root)
}

func walkSFTP(ctx context.Context, records chan<- *integration.Record, cl *sftp.Client, root string) error {
 var walk func(string) error
 walk = func(rel string) error {
  dir := root
  if rel != "" { dir = path.Join(root, rel) }
  ents, err := cl.ReadDir(dir)
  if err != nil { return err }
  for _, de := range ents {
   r := path.Join(rel, de.Name())
   full := path.Join(root, r)
   info, err := cl.Lstat(full)
   if err != nil { return err }
   recPath := "/" + r
   if info.IsDir() {
    if err := emit(ctx, records, &integration.Record{Pathname: recPath, FileInfo: toFileInfo(recPath, info)}); err != nil { return err }
    if err := walk(r); err != nil { return err }
    continue
   }
   mode := info.Mode()
   if mode&os.ModeSymlink != 0 {
    target, err := cl.ReadLink(full)
    if err != nil { return err }
    if err := emit(ctx, records, &integration.Record{Pathname: recPath, Target: target, FileInfo: toFileInfo(recPath, info)}); err != nil { return err }
    continue
   }
   if !mode.IsRegular() { continue }
   fullCopy := full
   rec := integration.NewRecord(recPath, "", toFileInfo(recPath, info), nil, func() (io.ReadCloser, error) { return cl.Open(fullCopy) })
   if err := emit(ctx, records, rec); err != nil { return err }
  }
  return nil
 }
 return walk("")
}

func walkLocal(ctx context.Context, records chan<- *integration.Record, root string) error {
 var walk func(string) error
 walk = func(rel string) error {
  dir := root
  if rel != "" { dir = filepath.Join(root, filepath.FromSlash(rel)) }
  ents, err := os.ReadDir(dir)
  if err != nil { return err }
  for _, de := range ents {
   r := path.Join(rel, de.Name())
   full := filepath.Join(dir, de.Name())
   info, err := os.Lstat(full)
   if err != nil { return err }
   recPath := "/" + r
   if info.IsDir() {
    if err := emit(ctx, records, &integration.Record{Pathname: recPath, FileInfo: toFileInfo(recPath, info)}); err != nil { return err }
    if err := walk(r); err != nil { return err }
    continue
   }
   mode := info.Mode()
   if mode&os.ModeSymlink != 0 {
    target, err := os.Readlink(full)
    if err != nil { return err }
    if err := emit(ctx, records, &integration.Record{Pathname: recPath, Target: target, FileInfo: toFileInfo(recPath, info)}); err != nil { return err }
    continue
   }
   if !mode.IsRegular() { continue }
   fullCopy := full
   rec := integration.NewRecord(recPath, "", toFileInfo(recPath, info), nil, func() (io.ReadCloser, error) { return os.Open(fullCopy) })
   if err := emit(ctx, records, rec); err != nil { return err }
  }
  return nil
 }
 return walk("")
}

func toFileInfo(pathname string, info os.FileInfo) integration.FileInfo {
 uid, gid := uidGid(info)
 return integration.FileInfo{Lname: path.Base(pathname), Lsize: info.Size(), Lmode: info.Mode(), LmodTime: info.ModTime(), Luid: uid, Lgid: gid, Lnlink: 1}
}

func uidGid(info os.FileInfo) (uint64, uint64) {
 v := reflect.ValueOf(info.Sys())
 if v.Kind() == reflect.Ptr {
  if v.IsNil() { return 0, 0 }
  v = v.Elem()
 }
 if v.Kind() != reflect.Struct { return 0, 0 }
 get := func(names ...string) uint64 {
  for _, n := range names {
   f := v.FieldByName(n)
   if f.IsValid() && f.CanUint() { return f.Uint() }
  }
  return 0
 }
 return get("Uid", "UID"), get("Gid", "GID")
}

func record(name string, size int64, rc io.ReadCloser) *integration.Record {
 return &integration.Record{Pathname: path.Join("/", name), FileInfo: integration.FileInfo{Lname: name, Lsize: size, Lmode: 0600, LmodTime: time.Now(), Ldev: 1}, Reader: rc}
}
func emit(ctx context.Context, records chan<- *integration.Record, rec *integration.Record) error {
 select { case <-ctx.Done(): if rec.Reader != nil { _ = rec.Reader.Close() }; return ctx.Err(); case records <- rec: return nil }
}

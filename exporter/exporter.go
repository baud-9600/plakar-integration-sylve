package exporter

import (
 "context"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path"
 "strings"

 integration "github.com/PlakarKorp/integration-sdk"
 "github.com/PlakarKorp/integration-sdk/location"
 "example.com/plakar-integration-sylve/internal/runner"
 "example.com/plakar-integration-sylve/internal/sylve"
)

const protocolName = "sylve+backup"

func init() { if err := integration.RegisterExporter(protocolName, 0, NewSylveExporter); err != nil { panic(err) } }

type SylveExporter struct { cfg *sylve.Config; r runner.Runner }

func NewSylveExporter(ctx context.Context, opts *integration.Options, name string, config map[string]string) (integration.Exporter, error) {
 cfg, err := sylve.ParseConfig(config)
 if err != nil { return nil, err }
 r, err := sylve.NewRunner(cfg)
 if err != nil { return nil, err }
 return &SylveExporter{cfg: cfg, r: r}, nil
}

func (e *SylveExporter) Origin() string { return e.cfg.Origin() }
func (e *SylveExporter) Type() string { return protocolName }
func (e *SylveExporter) Root() string { return "/" }
func (e *SylveExporter) Flags() location.Flags { return location.FLAG_WALKDIRORDER }
func (e *SylveExporter) Ping(ctx context.Context) error { return sylve.CheckZFS(ctx, e.r) }
func (e *SylveExporter) Close(ctx context.Context) error { return e.r.Close() }

type pendingStream struct { rec *integration.Record; tmp string }

func (e *SylveExporter) Export(ctx context.Context, _ map[string]string, records <-chan *integration.Record, results chan<- *integration.Result) error {
 defer close(results)
 if err := e.Ping(ctx); err != nil { drain(records, results, err); return err }
 var manifest *sylve.Manifest
 var pending []pendingStream
 defer func() {
  for _, p := range pending { _ = os.Remove(p.tmp) }
 }()
 for rec := range records {
  if rec.Err != nil || rec.IsXattr {
   results <- rec.Ok()
   continue
  }
  base := path.Base(rec.Pathname)
  switch base {
  case "manifest.json":
   data, err := io.ReadAll(io.LimitReader(rec.Reader, 1<<20))
   _ = closeReader(rec)
   if err == nil {
    var m sylve.Manifest
    if jerr := json.Unmarshal(data, &m); jerr != nil { err = fmt.Errorf("invalid sylve manifest: %w", jerr) } else { manifest = &m }
   }
   results <- result(rec, err)
  case "dataset.zfs":
   if manifest != nil {
    err := e.receiveStream(ctx, rec.Reader, manifest)
    _ = closeReader(rec)
    results <- result(rec, err)
    continue
   }
   tmp, err := bufferStream(rec)
   _ = closeReader(rec)
   if err != nil { results <- rec.Error(err); continue }
   pending = append(pending, pendingStream{rec: rec, tmp: tmp})
  default:
   _ = closeReader(rec)
   results <- rec.Ok()
  }
 }
 if len(pending) == 0 { return nil }
 if manifest == nil {
  for _, p := range pending { results <- p.rec.Error(fmt.Errorf("manifest.json missing before dataset stream")) }
  return nil
 }
 for _, p := range pending {
  f, err := os.Open(p.tmp)
  if err == nil { err = e.receiveStream(ctx, f, manifest); _ = f.Close() }
  _ = os.Remove(p.tmp)
  results <- result(p.rec, err)
 }
 pending = nil
 return nil
}

func bufferStream(rec *integration.Record) (string, error) {
 f, err := os.CreateTemp("", "plakar-sylve-restore-*.zfs")
 if err != nil { return "", fmt.Errorf("create restore buffer: %w", err) }
 name := f.Name()
 _, copyErr := io.Copy(f, rec.Reader)
 closeErr := f.Close()
 if copyErr != nil { _ = os.Remove(name); return "", fmt.Errorf("buffer dataset stream: %w", copyErr) }
 if closeErr != nil { _ = os.Remove(name); return "", closeErr }
 return name, nil
}

func (e *SylveExporter) receiveStream(ctx context.Context, src io.Reader, m *sylve.Manifest) error {
 target := m.Dataset
 if e.cfg.Target != "" { target = e.cfg.Target }
 if !sylve.ValidDataset(target) { return fmt.Errorf("invalid target dataset %q", target) }
 if sylve.DatasetExists(ctx, e.r, target) {
  if !e.cfg.ForceRestore { return fmt.Errorf("target dataset %s already exists; pass -o force_restore=true", target) }
  _, stderr, err := e.r.Run(ctx, "zfs", "destroy", "-r", "-f", target)
  if err != nil { return fmt.Errorf("zfs destroy %s failed: %w: %s", target, err, strings.TrimSpace(stderr)) }
 }
 w, err := e.r.Pipe(ctx, "zfs", "receive", "-F", target)
 if err != nil { return err }
 _, copyErr := io.Copy(w, src)
 closeErr := w.Close()
 if copyErr != nil { return fmt.Errorf("stream copy failed: %w", copyErr) }
 if closeErr != nil { return closeErr }
 return nil
}

func closeReader(rec *integration.Record) error { if rec.Reader != nil { return rec.Reader.Close() }; return nil }
func result(rec *integration.Record, err error) *integration.Result { if err != nil { return rec.Error(err) }; return rec.Ok() }
func drain(records <-chan *integration.Record, results chan<- *integration.Result, err error) {
 for rec := range records { _ = closeReader(rec); results <- rec.Error(err) }
}

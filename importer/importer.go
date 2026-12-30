package importer

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "path"
 "time"

 integration "github.com/PlakarKorp/integration-sdk"
 "github.com/PlakarKorp/integration-sdk/location"
 "example.com/plakar-integration-sylve/internal/runner"
 "example.com/plakar-integration-sylve/internal/sylve"
)
const protocolName = "sylve+backup"
func init() { if err := integration.RegisterImporter(protocolName, 0, NewSylveImporter); err != nil { panic(err) } }
type SylveImporter struct { cfg *sylve.Config; r runner.Runner; label string }
func NewSylveImporter(ctx context.Context, opts *integration.Options, name string, config map[string]string) (integration.Importer, error) {
 cfg, err := sylve.ParseConfig(config); if err != nil { return nil, err }
 r, err := sylve.NewRunner(cfg); if err != nil { return nil, err }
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
func (s *SylveImporter) Close(ctx context.Context) error { return s.r.Close() }
func (s *SylveImporter) Import(ctx context.Context, records chan<- *integration.Record, results <-chan *integration.Result) (map[string]string, error) {
 defer close(records)
 if err := s.Ping(ctx); err != nil { return nil, err }
 guest, err := sylve.ResolveGuest(ctx, s.r, s.cfg); if err != nil { return nil, err }
 snap := sylve.SnapshotName()
 if err := sylve.CreateSnapshot(ctx, s.r, guest.Dataset, snap); err != nil { return nil, err }
 manifest := sylve.Manifest{Format: 1, Kind: guest.Kind, ID: guest.ID, Name: guest.Name, Dataset: guest.Dataset, Snapshot: snap, Created: time.Now().UTC().Format(time.RFC3339)}
 mdata, err := json.MarshalIndent(manifest, "", "  "); if err != nil { sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap); return nil, err }
 mdata = append(mdata, '\n')
 if err := emit(ctx, records, record("manifest.json", int64(len(mdata)), io.NopCloser(bytes.NewReader(mdata)))); err != nil { sylve.DestroySnapshot(context.Background(), s.r, guest.Dataset, snap); return nil, err }
 sr, err := sylve.NewSendReader(ctx, s.r, guest.Dataset, snap); if err != nil { return nil, err }
 if err := emit(ctx, records, record("dataset.zfs", -1, sr)); err != nil { _ = sr.Close(); return nil, err }
 return nil, nil
}
func record(name string, size int64, rc io.ReadCloser) *integration.Record {
 return &integration.Record{Pathname: path.Join("/", name), FileInfo: integration.FileInfo{Lname: name, Lsize: size, Lmode: 0600, LmodTime: time.Now(), Ldev: 1}, Reader: rc}
}
func emit(ctx context.Context, records chan<- *integration.Record, rec *integration.Record) error {
 select { case <-ctx.Done(): if rec.Reader != nil { _ = rec.Reader.Close() }; return ctx.Err(); case records <- rec: return nil }
}

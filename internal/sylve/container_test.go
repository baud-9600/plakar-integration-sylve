package sylve

import (
 "context"
 "io"
 "net"
 "strings"
 "testing"

 "example.com/plakar-integration-sylve/internal/runner"
)

type fakeRunner struct {
 datasets map[string]bool
 mounts   map[string]string
 files    map[string]string
}
func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
 if name == "sh" { return "", "", nil }
 if name == "zfs" && len(args) >= 2 {
  outfmt, ds := "", ""
  for i := 0; i < len(args)-1; i++ { if args[i] == "-o" { outfmt = args[i+1] } }
  ds = args[len(args)-1]
  if !f.datasets[ds] { return "", "dataset does not exist", io.EOF }
  switch outfmt {
  case "name": return ds + "\n", "", nil
  case "mountpoint": return f.mounts[ds] + "\n", "", nil
  }
 }
 return "", "", io.EOF
}
func (f *fakeRunner) Stream(context.Context, string, ...string) (*runner.CommandStream, error) { return nil, io.EOF }
func (f *fakeRunner) Pipe(context.Context, string, ...string) (io.WriteCloser, error) { return nil, io.EOF }
func (f *fakeRunner) Open(ctx context.Context, filepath string) (io.ReadCloser, error) {
 v, ok := f.files[filepath]
 if !ok { return nil, io.EOF }
 return io.NopCloser(strings.NewReader(v)), nil
}
func (f *fakeRunner) Create(context.Context, string) (io.WriteCloser, error) { return nil, io.EOF }
func (f *fakeRunner) Remove(context.Context, string) error { return nil }
func (f *fakeRunner) ListenUnix(string) (net.Listener, error) { return nil, io.EOF }
func (f *fakeRunner) DialUnix(string) (net.Conn, error) { return nil, io.EOF }
func (f *fakeRunner) Close() error { return nil }

func TestResolveContainer(t *testing.T) {
 f := &fakeRunner{
  datasets: map[string]bool{"rpool/sylve/containers/7": true},
  mounts: map[string]string{"rpool/sylve/containers/7": "/rpool/sylve/containers/7"},
  files: map[string]string{"/rpool/sylve/containers/7/.sylve/container.json": `{"version":1,"container":{"ocId":7,"name":"pod1"}}`},
 }
 g, err := ResolveGuest(context.Background(), f, &Config{Guest: "7", Kind: "container"})
 if err != nil { t.Fatal(err) }
 if g.Kind != "container" || g.ID != "7" || g.Name != "pod1" || g.Dataset != "rpool/sylve/containers/7" {
  t.Fatalf("unexpected guest: %+v", g)
 }
 g, err = ResolveGuest(context.Background(), f, &Config{Guest: "7", Kind: "auto"})
 if err != nil || g.Kind != "container" { t.Fatalf("auto resolve: %+v %v", g, err) }
 if _, err := ParseConfig(map[string]string{"location":"srv01","mode":"local","guest":"7","kind":"container"}); err != nil { t.Fatal(err) }
}

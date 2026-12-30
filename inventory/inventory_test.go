package inventory

import (
 "context"
 "io"
 "net"
 "strings"
 "testing"

 integration "github.com/PlakarKorp/integration-sdk"
 "example.com/plakar-integration-sylve/internal/runner"
 "example.com/plakar-integration-sylve/internal/sylve"
)

type fakeRunner struct {
 datasets map[string]bool
 mounts   map[string]string
 files    map[string]string
}
func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
 if name == "sh" { return "", "", nil }
 if name == "zfs" && len(args) >= 2 {
  outfmt := ""
  for i := 0; i < len(args)-1; i++ { if args[i] == "-o" { outfmt = args[i+1] } }
  ds := args[len(args)-1]
  if !f.datasets[ds] { return "", "dataset does not exist", io.EOF }
  if outfmt == "name,mountpoint" {
   parent := ds
   var b strings.Builder
   b.WriteString(parent + " " + f.mounts[parent] + "\n")
   for d, mp := range f.mounts {
    if d != parent && strings.HasPrefix(d, parent+"/") && !strings.Contains(strings.TrimPrefix(d, parent+"/"), "/") {
     b.WriteString(d + " " + mp + "\n")
    }
   }
   return b.String(), "", nil
  }
  return ds + "\n", "", nil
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

func TestListContainers(t *testing.T) {
 f := &fakeRunner{
  datasets: map[string]bool{"rpool/sylve/containers": true},
  mounts: map[string]string{
   "rpool/sylve/containers": "/rpool/sylve/containers",
   "rpool/sylve/containers/7": "/rpool/sylve/containers/7",
   "rpool/sylve/containers/images": "/rpool/sylve/containers/images",
  },
  files: map[string]string{"/rpool/sylve/containers/7/.sylve/container.json": `{"version":1,"container":{"ocId":7,"name":"pod1"}}`},
 }
 inv := &SylveInventory{cfg: &sylve.Config{Location: "srv01"}, r: f}
 ch := make(chan *integration.InventoryEntry, 10)
 if err := inv.List(context.Background(), ch); err != nil { t.Fatal(err) }
 var entries []*integration.InventoryEntry
 for e := range ch { entries = append(entries, e) }
 if len(entries) != 1 { t.Fatalf("got %d entries: %+v", len(entries), entries) }
 e := entries[0]
 if e.URN != "urn:sylve:srv01:container:rpool:7" || e.Name != "pod1" || e.Resource != "sylve:container" {
  t.Fatalf("unexpected entry: %+v", e)
 }
 if e.Endpoints[0].Attributes["kind"] != "container" || e.Endpoints[0].Attributes["guest"] != "7" || e.Endpoints[0].Attributes["pool"] != "rpool" {
  t.Fatalf("unexpected attrs: %+v", e.Endpoints[0].Attributes)
 }
}

package inventory

import (
 "context"
 "encoding/json"
 "fmt"
 "io"
 "path"
 "strings"

 integration "github.com/PlakarKorp/integration-sdk"
 "example.com/plakar-integration-sylve/internal/runner"
 "example.com/plakar-integration-sylve/internal/sylve"
)

// SylveInventory lists Sylve jails and VMs from ZFS datasets and .sylve configs.
type SylveInventory struct {
 cfg *sylve.Config
 r   runner.Runner
}

// NewSylveInventory returns an inventory using the same connection options as the importer.
func NewSylveInventory(ctx context.Context, config map[string]string) (integration.Inventory, error) {
 cfg, err := sylve.ParseConfig(config)
 if err != nil { return nil, err }
 r, err := sylve.NewRunner(cfg)
 if err != nil { return nil, err }
 return &SylveInventory{cfg: cfg, r: r}, nil
}

// Close releases the runner connection.
func (inv *SylveInventory) Close(ctx context.Context) error { return inv.r.Close() }

type guest struct {
 Kind    string
 Pool    string
 ID      string
 Name    string
 Dataset string
 Raw     []byte
}

// List discovers jails and VMs in rpool and vmpool and sends one entry per guest.
func (inv *SylveInventory) List(ctx context.Context, entries chan<- *integration.InventoryEntry) error {
 defer close(entries)
 if err := sylve.CheckZFS(ctx, inv.r); err != nil { return err }
 guests, err := inv.listGuests(ctx)
 if err != nil { return err }
 scope := strings.NewReplacer("/", "_", ":", "_").Replace(inv.cfg.Location)
 if scope == "" { scope = "sylve" }
 for _, g := range guests {
  tags := []string{"pool=" + g.Pool, "type=" + g.Kind}
  var details json.RawMessage
  if len(g.Raw) > 0 { details = json.RawMessage(g.Raw) }
  entry := &integration.InventoryEntry{
   Class:    integration.ResourceClassCompute,
   Tags:     tags,
   URN:      fmt.Sprintf("urn:sylve:%s:%s:%s:%s", scope, g.Kind, g.Pool, g.ID),
   Name:     g.Name,
   Region:   inv.cfg.Location,
   Service:  g.Kind,
   Resource: "sylve:" + g.Kind,
   Details:  details,
   Endpoints: []integration.HostEndpoint{{
    Type:     integration.EndpointIdentifier,
    Endpoint: inv.cfg.Location,
    Attributes: map[string]string{
     "guest": g.ID,
     "kind":  g.Kind,
     "pool":  g.Pool,
    },
   }},
  }
  select {
  case entries <- entry:
  case <-ctx.Done():
   return ctx.Err()
  }
 }
 return nil
}

func (inv *SylveInventory) listGuests(ctx context.Context) ([]guest, error) {
 pools := []string{"rpool", "vmpool"}
 kinds := []struct{ kind, suffix string }{{"jail", "sylve/jails"}, {"vm", "sylve/virtual-machines"}, {"container", "sylve/containers"}}
 var guests []guest
 for _, kind := range kinds {
  for _, pool := range pools {
   parent := pool + "/" + kind.suffix
   rows, err := listChildren(ctx, inv.r, parent)
   if err != nil { return nil, err }
   for _, row := range rows {
    if !isNumericID(row.id) { continue }
    name, raw := readGuestConfig(ctx, inv.r, row.mountpoint, kind.kind, row.id)
    guests = append(guests, guest{Kind: kind.kind, Pool: pool, ID: row.id, Name: name, Dataset: row.dataset, Raw: raw})
   }
  }
 }
 return guests, nil
}

type childRow struct { dataset, mountpoint, id string }

func listChildren(ctx context.Context, r runner.Runner, parent string) ([]childRow, error) {
 stdout, stderr, err := r.Run(ctx, "zfs", "list", "-H", "-o", "name,mountpoint", "-d", "1", "-r", parent)
 if err != nil {
  if strings.Contains(stderr, "does not exist") { return nil, nil }
  return nil, fmt.Errorf("zfs list %s: %w: %s", parent, err, strings.TrimSpace(stderr))
 }
 var rows []childRow
 for _, line := range strings.Split(stdout, "\n") {
  fields := strings.Fields(line)
  if len(fields) < 2 { continue }
  name, mp := fields[0], fields[1]
  if name == parent || !strings.HasPrefix(name, parent+"/") { continue }
  id := strings.TrimPrefix(name, parent+"/")
  if strings.Contains(id, "/") || id == "" { continue }
  rows = append(rows, childRow{dataset: name, mountpoint: mp, id: id})
 }
 return rows, nil
}

func isNumericID(s string) bool {
 if s == "" { return false }
 for _, r := range s { if r < '0' || r > '9' { return false } }
 return true
}

func readGuestConfig(ctx context.Context, r runner.Runner, mountpoint, kind, fallback string) (string, []byte) {
 file := ".sylve/jail.json"
 if kind == "vm" { file = ".sylve/vm.json" }
 if kind == "container" { file = ".sylve/container.json" }
 rc, err := r.Open(ctx, path.Join(mountpoint, file))
 if err != nil { return fallback, nil }
 data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
 _ = rc.Close()
 if err != nil { return fallback, nil }
 name := fallback
 var m map[string]any
 if json.Unmarshal(data, &m) == nil {
  name = nameFromMap(m)
  if name == "" {
   if sub, ok := m["container"].(map[string]any); ok { name = nameFromMap(sub) }
  }
  if name == "" { name = fallback }
 }
 return name, data
}
func nameFromMap(m map[string]any) string {
 for _, k := range []string{"name", "hostname"} {
  if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" { return strings.TrimSpace(v) }
 }
 return ""
}

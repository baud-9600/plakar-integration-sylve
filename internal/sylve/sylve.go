package sylve

import (
 "context"
 "encoding/json"
 "fmt"
 "io"
 "regexp"
 "strings"
 "time"

 "example.com/plakar-integration-sylve/internal/runner"
)
type Config struct {
 Location string
 Mode string
 ConnMethod string
 ConnUsername string
 ConnPassword string
 ConnIdentityFile string
 ConnIdentityKey string
 Guest string
 Kind string
 Format string
 Pool string
 ForceRestore bool
 Target string
 RetryCount int
 RetryDelay time.Duration
}
func ParseConfig(m map[string]string) (*Config, error) {
 loc := strings.TrimSpace(m["location"])
 if i := strings.Index(loc, "://"); i >= 0 { loc = loc[i+3:] }
 loc = strings.TrimSuffix(loc, "/")
 c := &Config{
  Location: loc,
  Mode: strings.ToLower(strings.TrimSpace(m["mode"])),
  ConnMethod: strings.ToLower(strings.TrimSpace(m["conn_method"])),
  ConnUsername: strings.TrimSpace(m["conn_username"]),
  ConnPassword: m["conn_password"],
  ConnIdentityFile: strings.TrimSpace(m["conn_identity_file"]),
  ConnIdentityKey: m["conn_identity_key"],
  Guest: strings.TrimSpace(m["guest"]),
  Kind: strings.ToLower(strings.TrimSpace(m["kind"])),
  Format: strings.ToLower(strings.TrimSpace(m["format"])),
  Pool: strings.TrimSpace(m["pool"]),
  Target: strings.TrimSpace(m["target"]),
  RetryCount: 3,
  RetryDelay: 2 * time.Second,
 }
 if c.Location == "" { return nil, fmt.Errorf("missing location") }
 if c.Mode != "local" && c.Mode != "remote" { return nil, fmt.Errorf("invalid mode %q", c.Mode) }
 if c.Kind == "" { c.Kind = "auto" }
 if c.Kind != "auto" && c.Kind != "jail" && c.Kind != "vm" && c.Kind != "container" { return nil, fmt.Errorf("invalid kind %q", c.Kind) }
 if c.Format == "" { c.Format = "files" }
 if c.Format != "files" && c.Format != "dataset" { return nil, fmt.Errorf("invalid format %q", c.Format) }
 if v, ok := m["force_restore"]; ok {
  switch strings.ToLower(strings.TrimSpace(v)) {
  case "true", "1", "yes": c.ForceRestore = true
  case "false", "0", "no", "": c.ForceRestore = false
  default: return nil, fmt.Errorf("invalid force_restore %q", v)
  }
 }
 if v := strings.TrimSpace(m["ssh_retry_count"]); v != "" {
  var n int
  if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 0 { return nil, fmt.Errorf("invalid ssh_retry_count %q", v) }
  c.RetryCount = n
 }
 if v := strings.TrimSpace(m["ssh_retry_delay"]); v != "" {
  d, err := time.ParseDuration(v)
  if err != nil { return nil, fmt.Errorf("invalid ssh_retry_delay %q: %w", v, err) }
  c.RetryDelay = d
 }
 if c.Mode == "remote" {
  if c.ConnUsername == "" { return nil, fmt.Errorf("missing conn_username for remote mode") }
  if c.ConnMethod == "" { c.ConnMethod = "identity" }
  if c.ConnMethod != "identity" && c.ConnMethod != "password" { return nil, fmt.Errorf("invalid conn_method %q", c.ConnMethod) }
  if c.ConnMethod == "identity" && c.ConnIdentityFile == "" && c.ConnIdentityKey == "" { return nil, fmt.Errorf("missing conn_identity_file or conn_identity_key") }
  if c.ConnMethod == "password" && c.ConnPassword == "" { return nil, fmt.Errorf("missing conn_password") }
 }
 return c, nil
}
func (c *Config) Origin() string { return c.Location }
func NewRunner(c *Config) (runner.Runner, error) {
 if c.Mode == "local" { return &runner.Local{}, nil }
 return runner.NewSSH(runner.SSHConfig{Host: c.Location, User: c.ConnUsername, Password: c.ConnPassword, IdentityFile: c.ConnIdentityFile, IdentityKey: c.ConnIdentityKey, RetryCount: c.RetryCount, RetryDelay: c.RetryDelay})
}
type Guest struct { Kind string; ID string; Name string; Dataset string }
type Manifest struct {
 Format int `json:"format"`
 Kind string `json:"kind"`
 ID string `json:"id"`
 Name string `json:"name,omitempty"`
 Dataset string `json:"dataset"`
 Snapshot string `json:"snapshot"`
 Created string `json:"created"`
 Mode string `json:"mode,omitempty"`
}
var safeName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var safeDataset = regexp.MustCompile(`^[A-Za-z0-9_.:/-]+$`)
func CheckZFS(ctx context.Context, r runner.Runner) error {
 _, stderr, err := r.Run(ctx, "sh", "-c", "command -v zfs >/dev/null 2>&1")
 if err != nil { return fmt.Errorf("zfs command not available: %w: %s", err, strings.TrimSpace(stderr)) }
 return nil
}
func datasetExists(ctx context.Context, r runner.Runner, ds string) bool {
 _, _, err := r.Run(ctx, "zfs", "list", "-H", "-o", "name", "-t", "filesystem", ds)
 return err == nil
}
func ResolveGuest(ctx context.Context, r runner.Runner, cfg *Config) (Guest, error) {
 id := strings.TrimSpace(cfg.Guest)
 if id == "" { return Guest{}, fmt.Errorf("missing guest: pass -o guest=<id>") }
 if !safeName.MatchString(id) { return Guest{}, fmt.Errorf("invalid guest id %q", id) }
 kind := cfg.Kind
 if kind == "" { kind = "auto" }
 tryJail := func() (Guest, bool) {
  for _, ds := range []string{"rpool/sylve/jails/" + id, "vmpool/sylve/jails/" + id} {
   if datasetExists(ctx, r, ds) { return Guest{Kind: "jail", ID: id, Name: guestName(ctx, r, ds, id), Dataset: ds}, true }
  }
  return Guest{}, false
 }
 tryVM := func() (Guest, bool, error) {
  var found []string
  if cfg.Pool != "" {
   if !safeName.MatchString(cfg.Pool) { return Guest{}, false, fmt.Errorf("invalid pool %q", cfg.Pool) }
   ds := cfg.Pool + "/sylve/virtual-machines/" + id
   if datasetExists(ctx, r, ds) { found = append(found, ds) }
  } else {
   for _, pool := range []string{"rpool", "vmpool"} {
    ds := pool + "/sylve/virtual-machines/" + id
    if datasetExists(ctx, r, ds) { found = append(found, ds) }
   }
  }
  if len(found) == 0 { return Guest{}, false, nil }
  if len(found) > 1 { return Guest{}, false, fmt.Errorf("VM id %s exists in multiple pools (%s); set pool=", id, strings.Join(found, ", ")) }
  ds := found[0]
  return Guest{Kind: "vm", ID: id, Name: guestName(ctx, r, ds, id), Dataset: ds}, true, nil
 }
 tryContainer := func() (Guest, bool, error) {
  var found []string
  if cfg.Pool != "" {
   if !safeName.MatchString(cfg.Pool) { return Guest{}, false, fmt.Errorf("invalid pool %q", cfg.Pool) }
   ds := cfg.Pool + "/sylve/containers/" + id
   if datasetExists(ctx, r, ds) { found = append(found, ds) }
  } else {
   for _, pool := range []string{"rpool", "vmpool"} {
    ds := pool + "/sylve/containers/" + id
    if datasetExists(ctx, r, ds) { found = append(found, ds) }
   }
  }
  if len(found) == 0 { return Guest{}, false, nil }
  if len(found) > 1 { return Guest{}, false, fmt.Errorf("container id %s exists in multiple pools (%s); set pool=", id, strings.Join(found, ", ")) }
  ds := found[0]
  return Guest{Kind: "container", ID: id, Name: guestName(ctx, r, ds, id), Dataset: ds}, true, nil
 }
 switch kind {
 case "jail":
  if g, ok := tryJail(); ok { return g, nil }
  return Guest{}, fmt.Errorf("jail %s not found", id)
 case "vm":
  g, ok, err := tryVM()
  if err != nil { return Guest{}, err }
  if !ok { return Guest{}, fmt.Errorf("VM %s not found", id) }
  return g, nil
 case "container":
  g, ok, err := tryContainer()
  if err != nil { return Guest{}, err }
  if !ok { return Guest{}, fmt.Errorf("container %s not found", id) }
  return g, nil
 case "auto":
  if g, ok := tryJail(); ok { return g, nil }
  g, ok, err := tryVM()
  if err != nil { return Guest{}, err }
  if ok { return g, nil }
  g, ok, err = tryContainer()
  if err != nil { return Guest{}, err }
  if ok { return g, nil }
  return Guest{}, fmt.Errorf("guest %s not found as jail, VM or container", id)
 }
 return Guest{}, fmt.Errorf("unsupported kind %q", kind)
}
func guestName(ctx context.Context, r runner.Runner, ds, fallback string) string {
 stdout, _, err := r.Run(ctx, "zfs", "list", "-H", "-o", "mountpoint", ds)
 if err != nil { return fallback }
 mp := strings.TrimSpace(stdout)
 if mp == "" || mp == "-" || mp == "none" || !strings.HasPrefix(mp, "/") { return fallback }
 for _, file := range []string{"/.sylve/jail.json", "/.sylve/vm.json", "/.sylve/container.json"} {
  rc, err := r.Open(ctx, mp+file)
  if err != nil { continue }
  data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
  _ = rc.Close()
  if err != nil { continue }
  var m map[string]any
  if json.Unmarshal(data, &m) == nil {
   if kindName := nameFromMap(m); kindName != "" { return kindName }
   if sub, ok := m["container"].(map[string]any); ok {
    if kindName := nameFromMap(sub); kindName != "" { return kindName }
   }
  }
 }
 return fallback
}
func nameFromMap(m map[string]any) string {
 for _, k := range []string{"name", "hostname"} {
  if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" { return strings.TrimSpace(v) }
 }
 return ""
}
func SnapshotName() string { return "plakar-" + time.Now().UTC().Format("20060102T150405.000000000") }
func CreateSnapshot(ctx context.Context, r runner.Runner, ds, snap string) error {
 _, stderr, err := r.Run(ctx, "zfs", "snapshot", "-r", ds+"@"+snap)
 if err != nil { return fmt.Errorf("zfs snapshot failed: %w: %s", err, strings.TrimSpace(stderr)) }
 return nil
}
func DestroySnapshot(ctx context.Context, r runner.Runner, ds, snap string) {
 _, _, _ = r.Run(ctx, "zfs", "destroy", "-r", ds+"@"+snap)
}
type SendReader struct {
 r runner.Runner
 ds string
 snap string
 stream *runner.CommandStream
 stderr strings.Builder
 done bool
}
func NewSendReader(ctx context.Context, r runner.Runner, ds, snap string) (*SendReader, error) {
 stream, err := r.Stream(ctx, "zfs", "send", "-R", ds+"@"+snap)
 if err != nil { DestroySnapshot(context.Background(), r, ds, snap); return nil, err }
 s := &SendReader{r: r, ds: ds, snap: snap, stream: stream}
 go func(){ _, _ = io.Copy(&s.stderr, stream.Stderr) }()
 return s, nil
}
func (s *SendReader) Read(p []byte) (int, error) {
 n, err := s.stream.Stdout.Read(p)
 if err == io.EOF && !s.done {
  s.done = true
  ferr := s.stream.Finish()
  DestroySnapshot(context.Background(), s.r, s.ds, s.snap)
  if ferr != nil { return n, fmt.Errorf("zfs send failed: %w: %s", ferr, strings.TrimSpace(s.stderr.String())) }
 }
 return n, err
}
func (s *SendReader) Close() error {
 if !s.done {
  s.done = true
  _ = s.stream.Abort()
  DestroySnapshot(context.Background(), s.r, s.ds, s.snap)
 }
 return nil
}
func DatasetExists(ctx context.Context, r runner.Runner, ds string) bool { return datasetExists(ctx, r, ds) }
func ValidDataset(ds string) bool { return safeDataset.MatchString(ds) }

var labelUnsafe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)
func GuestLabel(g Guest) string {
 name := strings.TrimSpace(g.Name)
 if name == "" { name = g.ID }
 name = strings.Trim(labelUnsafe.ReplaceAllString(name, "-"), "-")
 if name == "" { name = g.ID }
 return g.Kind + "-" + g.ID + "-" + name
}

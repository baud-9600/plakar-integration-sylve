package runner

import (
 "bytes"
 "context"
 "fmt"
 "io"
 "os/exec"
 "strings"
 "syscall"

 "golang.org/x/crypto/ssh"
)
func (r *Local) Pipe(ctx context.Context, name string, args ...string) (io.WriteCloser, error) {
 cmd := exec.CommandContext(ctx, name, args...)
 cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
 cmd.WaitDelay = killDelay
 stdin, err := cmd.StdinPipe()
 if err != nil { return nil, err }
 var stderr bytes.Buffer
 cmd.Stderr = &stderr
 if err := cmd.Start(); err != nil { _ = stdin.Close(); return nil, err }
 done := false
 return &pipeWriteCloser{stdin: stdin, wait: func() error {
  if done { return nil }
  done = true
  err := cmd.Wait()
  if err != nil { return fmt.Errorf("local pipe %s failed: %w: %s", name, err, strings.TrimSpace(stderr.String())) }
  return nil
 }}, nil
}
func (r *SSH) Pipe(ctx context.Context, name string, args ...string) (io.WriteCloser, error) {
 session, err := r.newSession(ctx)
 if err != nil { return nil, err }
 stdin, err := session.StdinPipe()
 if err != nil { _ = session.Close(); return nil, err }
 var stderr bytes.Buffer
 session.Stderr = &stderr
 if err := session.Start(shellCommand(name, args...)); err != nil { _ = stdin.Close(); _ = session.Close(); return nil, err }
 stop := context.AfterFunc(ctx, func(){ terminate(session) })
 done := false
 return &pipeWriteCloser{stdin: stdin, wait: func() error {
  if done { return nil }
  done = true
  err := session.Wait()
  stop()
  _ = session.Close()
  if err != nil { return fmt.Errorf("remote pipe %s failed: %w: %s", name, err, strings.TrimSpace(stderr.String())) }
  return nil
 }}, nil
}
type pipeWriteCloser struct {
 stdin io.WriteCloser
 wait func() error
}
func (w *pipeWriteCloser) Write(p []byte) (int, error) { return w.stdin.Write(p) }
func (w *pipeWriteCloser) Close() error { _ = w.stdin.Close(); return w.wait() }
var _ = ssh.SIGTERM

package runner

import (
 "context"
 "io"
 "net"
 "time"
)
const killDelay = 5 * time.Minute
type Runner interface {
 Run(ctx context.Context, name string, args ...string) (string, string, error)
 Stream(ctx context.Context, name string, args ...string) (*CommandStream, error)
 Pipe(ctx context.Context, name string, args ...string) (io.WriteCloser, error)
 Open(ctx context.Context, filepath string) (io.ReadCloser, error)
 Create(ctx context.Context, filepath string) (io.WriteCloser, error)
 Remove(ctx context.Context, filepath string) error
 ListenUnix(socketPath string) (net.Listener, error)
 DialUnix(socketPath string) (net.Conn, error)
 Close() error
}
func sparseWriteArgs(filepath string) []string {
 return []string{"dd", "of=" + filepath, "bs=1M", "iflag=fullblock", "conv=sparse", "status=none"}
}
type CommandStream struct {
 Stdout io.Reader
 Stderr io.Reader
 finish func() error
 abort func() error
}
func (s *CommandStream) Finish() error { if s == nil || s.finish == nil { return nil }; return s.finish() }
func (s *CommandStream) Abort() error { if s == nil || s.abort == nil { return nil }; return s.abort() }
func NewCommandStream(stdout, stderr io.Reader, finish, abort func() error) *CommandStream {
 return &CommandStream{Stdout: stdout, Stderr: stderr, finish: finish, abort: abort}
}

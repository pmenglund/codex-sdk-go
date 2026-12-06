package rpc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"time"
)

const stdioCloseTimeout = 2 * time.Second

// DefaultMaxMessageBytes is the maximum JSON payload accepted from a built-in
// line-oriented transport. The trailing newline is not counted.
const DefaultMaxMessageBytes = 8 << 20

// ErrMessageTooLarge identifies an inbound JSON-RPC line over the configured
// client or built-in transport limit.
var ErrMessageTooLarge = errors.New("rpc message exceeds size limit")

// Transport reads and writes JSON-RPC lines. ReadLine implementations must
// enforce a finite allocation limit and should return ErrMessageTooLarge when
// it is exceeded; implementations backed by bufio.Reader can use
// ReadLineLimited. Implementations should not block WriteLine indefinitely,
// and Close must unblock in-flight reads and writes so bounded SDK cleanup
// cannot leave transport goroutines running.
type Transport interface {
	// ReadLine reads one JSON-RPC line within the transport's allocation limit.
	ReadLine() (string, error)
	// WriteLine writes one JSON-RPC line.
	WriteLine(line string) error
	// Close releases the transport and unblocks pending reads and writes.
	Close() error
}

// ContextTransport is an optional Transport capability for writes that can be
// interrupted when their request context ends. Client also bounds callers that
// use a legacy Transport, but the underlying legacy write can remain blocked
// until Transport.Close unblocks it.
type ContextTransport interface {
	Transport
	// WriteLineContext writes one JSON-RPC line, observing context cancellation.
	WriteLineContext(ctx context.Context, line string) error
}

// StdioTransport wraps a spawned process using stdin/stdout JSONL.
type StdioTransport struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
}

// SpawnStdio starts a command and uses its stdin/stdout for JSON-RPC.
// Optional env entries ("KEY=value") are appended to the parent process
// environment, so a later entry overrides an inherited variable of the same
// name; passing none inherits the parent environment unchanged.
func SpawnStdio(ctx context.Context, binary string, args []string, stderr io.Writer, env ...string) (*StdioTransport, error) {
	if binary == "" {
		return nil, errors.New("codex binary path is empty")
	}

	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stderr = stderr
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return &StdioTransport{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReader(stdout),
	}, nil
}

// ReadLine reads a single line from stdout.
func (t *StdioTransport) ReadLine() (string, error) {
	return ReadLineLimited(t.stdout, DefaultMaxMessageBytes)
}

// WriteLine writes a single line to stdin.
func (t *StdioTransport) WriteLine(line string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}

	_, err := io.WriteString(t.stdin, line)
	return err
}

// Close shuts down the process.
func (t *StdioTransport) Close() error {
	var errs []error
	if t.stdin != nil {
		if err := t.stdin.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close stdin: %w", err))
		}
	}
	if t.cmd == nil {
		return errors.Join(errs...)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- t.cmd.Wait()
	}()

	select {
	case err := <-waitCh:
		if err != nil {
			errs = append(errs, fmt.Errorf("wait for process: %w", err))
		}
	case <-time.After(stdioCloseTimeout):
		if t.cmd.Process != nil {
			if err := t.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				errs = append(errs, fmt.Errorf("kill process: %w", err))
			}
		}
		if err := <-waitCh; err != nil {
			errs = append(errs, fmt.Errorf("wait after kill: %w", err))
		}
	}

	return errors.Join(errs...)
}

// ConnTransport wraps an io.ReadWriteCloser.
type ConnTransport struct {
	conn   io.ReadWriteCloser
	reader *bufio.Reader
	mu     sync.Mutex
}

// NewConnTransport wraps the connection in a Transport. It panics if conn is nil.
// Use NewConnTransportChecked when the dependency is not statically known.
func NewConnTransport(conn io.ReadWriteCloser) *ConnTransport {
	transport, err := NewConnTransportChecked(conn)
	if err != nil {
		panic(err)
	}
	return transport
}

// NewConnTransportChecked wraps the connection in a Transport.
func NewConnTransportChecked(conn io.ReadWriteCloser) (*ConnTransport, error) {
	if isNilInterface(conn) {
		return nil, errors.New("rpc connection is nil")
	}
	return &ConnTransport{conn: conn, reader: bufio.NewReader(conn)}, nil
}

// ReadLine reads a line from the connection.
func (t *ConnTransport) ReadLine() (string, error) {
	return ReadLineLimited(t.reader, DefaultMaxMessageBytes)
}

// ReadLineLimited reads one newline-delimited payload. The payload may contain
// at most maxBytes bytes, excluding the newline. maxBytes must be positive.
func ReadLineLimited(reader *bufio.Reader, maxBytes int) (string, error) {
	if reader == nil {
		return "", errors.New("rpc line reader is nil")
	}
	if maxBytes <= 0 {
		return "", errors.New("rpc line limit must be positive")
	}
	var line []byte
	for {
		fragment, err := reader.ReadSlice('\n')
		if err == nil {
			fragment = fragment[:len(fragment)-1]
		}
		if len(fragment) > maxBytes-len(line) {
			return "", ErrMessageTooLarge
		}
		if err == nil || (errors.Is(err, io.EOF) && len(line)+len(fragment) > 0) {
			if line == nil {
				// The complete payload fits in the reader buffer. Copy it
				// directly into the string before the buffer is reused.
				return string(fragment), nil
			}
			return string(append(line, fragment...)), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		line = append(line, fragment...)
	}
}

// WriteLine writes a line to the connection.
func (t *ConnTransport) WriteLine(line string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}

	_, err := io.WriteString(t.conn, line)
	return err
}

// Close closes the connection.
func (t *ConnTransport) Close() error {
	return t.conn.Close()
}

// DefaultStderr returns a safe default for spawned processes.
func DefaultStderr() io.Writer {
	return os.Stderr
}

func isNilInterface(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrPluginTimeout  = errors.New("plugin timeout")
	ErrPluginCrashed  = errors.New("plugin crashed")
	ErrInvalidTimeout = errors.New("invalid plugin timeout")
)

// RPCError represents a JSON-RPC 2.0 error returned by a plugin subprocess.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("plugin rpc error (%d): %s", e.Code, e.Message)
}

type readLine struct {
	data []byte
	err  error
}

// Host manages a long-lived JSON-RPC 2.0 stdio plugin subprocess.
type Host struct {
	command    string
	args       []string
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	lines      chan readLine
	nextID     atomic.Int64
	callMu     sync.Mutex
	closeMu    sync.Mutex
	userClosed bool
	alive      bool
	waitOnce   sync.Once
	waitErr    error
	stderrMu   sync.Mutex
	stderrBuf  []string
}

// Start spawns the plugin subprocess and attaches JSON-RPC stdio pipes.
func Start(ctx context.Context, command string, args ...string) (*Host, error) {
	if command == "" {
		return nil, errors.New("plugin command is required")
	}

	h := &Host{
		command: command,
		args:    append([]string(nil), args...),
	}
	if err := h.spawn(); err != nil {
		return nil, err
	}

	if ctx != nil && ctx.Err() != nil {
		_ = h.Close()
		return nil, ctx.Err()
	}
	return h, nil
}

func (h *Host) spawn() error {
	cmd := exec.Command(h.command, h.args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("plugin stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return fmt.Errorf("plugin stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		return fmt.Errorf("plugin stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("start plugin %s: %w", h.command, err)
	}

	h.closeMu.Lock()
	h.cmd = cmd
	h.stdin = stdin
	h.lines = make(chan readLine, 1)
	h.alive = true
	h.waitOnce = sync.Once{}
	h.waitErr = nil
	h.closeMu.Unlock()

	go h.readLoop(stdout, h.lines)
	go h.readStderrLoop(stderr)
	return nil
}

func (h *Host) readLoop(stdout io.Reader, lines chan readLine) {
	defer close(lines)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		lines <- readLine{data: line}
	}
	if err := scanner.Err(); err != nil {
		lines <- readLine{err: err}
	}
}

func (h *Host) readStderrLoop(stderr io.Reader) {
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		line := scanner.Text()
		h.stderrMu.Lock()
		h.stderrBuf = append(h.stderrBuf, line)
		if len(h.stderrBuf) > 64 {
			h.stderrBuf = h.stderrBuf[len(h.stderrBuf)-64:]
		}
		h.stderrMu.Unlock()
	}
}

// Stderr returns the captured recent stderr lines from the plugin subprocess.
func (h *Host) Stderr() string {
	h.stderrMu.Lock()
	defer h.stderrMu.Unlock()
	return strings.Join(h.stderrBuf, "\n")
}

func (h *Host) killCurrent() {
	h.closeMu.Lock()
	if !h.alive {
		h.closeMu.Unlock()
		return
	}
	h.alive = false
	stdin := h.stdin
	cmd := h.cmd
	h.closeMu.Unlock()

	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	_ = h.wait()
}

func (h *Host) wait() error {
	h.waitOnce.Do(func() {
		h.waitErr = h.cmd.Wait()
	})
	return h.waitErr
}

// Call dispatches a JSON-RPC 2.0 request to the plugin and waits up to timeout for a response.
func (h *Host) Call(ctx context.Context, method string, params any, timeout time.Duration) (json.RawMessage, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("%w: %v", ErrInvalidTimeout, timeout)
	}
	if method == "" {
		return nil, errors.New("plugin method is required")
	}

	h.callMu.Lock()
	defer h.callMu.Unlock()

	h.closeMu.Lock()
	userClosed := h.userClosed
	alive := h.alive
	h.closeMu.Unlock()
	if userClosed {
		return nil, ErrPluginCrashed
	}
	if !alive {
		if err := h.spawn(); err != nil {
			return nil, fmt.Errorf("%w: respawn failed: %v", ErrPluginCrashed, err)
		}
	}

	id := h.nextID.Add(1)
	req := struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int64  `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal plugin request: %w", err)
	}
	payload = append(payload, '\n')

	if _, err := h.stdin.Write(payload); err != nil {
		h.killCurrent()
		return nil, h.formatErr(ErrPluginCrashed, fmt.Sprintf("write stdin: %v", err))
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			h.killCurrent()
			return nil, h.formatErr(ErrPluginTimeout, ctx.Err().Error())

		case <-timer.C:
			h.killCurrent()
			return nil, h.formatErr(ErrPluginTimeout, fmt.Sprintf("exceeded %v", timeout))

		case msg, ok := <-h.lines:
			if !ok {
				waitErr := h.wait()
				h.killCurrent()
				return nil, h.formatErr(ErrPluginCrashed, fmt.Sprintf("%v", waitErr))
			}
			if msg.err != nil {
				h.killCurrent()
				return nil, h.formatErr(ErrPluginCrashed, msg.err.Error())
			}
			if len(msg.data) == 0 {
				continue
			}

			var resp struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      int64           `json:"id"`
				Result  json.RawMessage `json:"result"`
				Error   *RPCError       `json:"error"`
			}
			if err := json.Unmarshal(msg.data, &resp); err != nil {
				continue
			}
			if resp.ID != id {
				continue
			}
			if resp.Error != nil {
				return nil, resp.Error
			}
			return resp.Result, nil
		}
	}
}

func (h *Host) formatErr(base error, detail string) error {
	if tail := strings.TrimSpace(h.Stderr()); tail != "" {
		return fmt.Errorf("%w: %s (stderr: %s)", base, detail, tail)
	}
	return fmt.Errorf("%w: %s", base, detail)
}

// Close terminates the plugin subprocess and releases its stdio pipes.
func (h *Host) Close() error {
	h.closeMu.Lock()
	if h.userClosed {
		h.closeMu.Unlock()
		return nil
	}
	h.userClosed = true
	h.closeMu.Unlock()

	h.killCurrent()
	return nil
}

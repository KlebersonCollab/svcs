package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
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
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	lines    chan readLine
	nextID   atomic.Int64
	callMu   sync.Mutex
	closeMu  sync.Mutex
	closed   bool
	waitOnce sync.Once
	waitErr  error
}

// Start spawns the plugin subprocess and attaches JSON-RPC stdio pipes.
func Start(ctx context.Context, command string, args ...string) (*Host, error) {
	if command == "" {
		return nil, errors.New("plugin command is required")
	}

	cmd := exec.Command(command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("plugin stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("plugin stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("start plugin %s: %w", command, err)
	}

	h := &Host{
		cmd:   cmd,
		stdin: stdin,
		lines: make(chan readLine, 1),
	}

	go h.readLoop(stdout)

	if ctx != nil && ctx.Err() != nil {
		_ = h.Close()
		return nil, ctx.Err()
	}
	return h, nil
}

func (h *Host) readLoop(stdout io.Reader) {
	defer close(h.lines)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		h.lines <- readLine{data: line}
	}
	if err := scanner.Err(); err != nil {
		h.lines <- readLine{err: err}
	}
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
	closed := h.closed
	h.closeMu.Unlock()
	if closed {
		return nil, ErrPluginCrashed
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
		_ = h.Close()
		return nil, fmt.Errorf("%w: write stdin: %v", ErrPluginCrashed, err)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = h.Close()
			return nil, fmt.Errorf("%w: %v", ErrPluginTimeout, ctx.Err())

		case <-timer.C:
			_ = h.Close()
			return nil, fmt.Errorf("%w: exceeded %v", ErrPluginTimeout, timeout)

		case msg, ok := <-h.lines:
			if !ok {
				waitErr := h.wait()
				return nil, fmt.Errorf("%w: %v", ErrPluginCrashed, waitErr)
			}
			if msg.err != nil {
				_ = h.Close()
				return nil, fmt.Errorf("%w: %v", ErrPluginCrashed, msg.err)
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

// Close terminates the plugin subprocess and releases its stdio pipes.
func (h *Host) Close() error {
	h.closeMu.Lock()
	if h.closed {
		h.closeMu.Unlock()
		return nil
	}
	h.closed = true
	h.closeMu.Unlock()

	_ = h.stdin.Close()
	if h.cmd.Process != nil {
		_ = h.cmd.Process.Kill()
	}
	_ = h.wait()
	return nil
}

// Package acp is a small client for the Agent Client Protocol (JSON-RPC 2.0,
// one JSON object per line, over the stdin and stdout of an agent process).
// RunExecAi uses it to drive the Zero engine.
package acp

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
)

// RPCError is an error returned by the agent for a call.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("agente: %s (código %d)", e.Message, e.Code) }

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type reply struct {
	result json.RawMessage
	err    error
}

// Handler receives what the agent sends on its own initiative.
type Handler interface {
	// Notify handles a notification. It is called in arrival order, from the
	// reading goroutine, so it must not block.
	Notify(method string, params json.RawMessage)
	// Request answers a request from the agent. It may block (a permission
	// request waits for a person); it runs in its own goroutine.
	Request(ctx context.Context, method string, params json.RawMessage) (any, error)
}

// Client is one running agent process.
type Client struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	handler Handler

	writeMu sync.Mutex
	mu      sync.Mutex
	nextID  int
	pending map[string]chan reply
	closed  bool
	stderr  []string

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// Start launches the agent process and begins reading from it.
func Start(cmd *exec.Cmd, handler Handler) (*Client, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		cmd: cmd, stdin: stdin, handler: handler,
		pending: map[string]chan reply{},
		ctx:     ctx, cancel: cancel, done: make(chan struct{}),
	}
	go c.readStderr(stderr)
	go c.read(stdout)
	return c, nil
}

// Done is closed when the agent process has ended.
func (c *Client) Done() <-chan struct{} { return c.done }

// Stderr returns the last lines the agent wrote to its error output.
func (c *Client) Stderr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.stderr, "\n")
}

func (c *Client) readStderr(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		c.mu.Lock()
		c.stderr = append(c.stderr, scanner.Text())
		if len(c.stderr) > 40 {
			c.stderr = c.stderr[len(c.stderr)-40:]
		}
		c.mu.Unlock()
	}
}

func (c *Client) read(r io.Reader) {
	defer func() {
		c.mu.Lock()
		c.closed = true
		for id, ch := range c.pending {
			ch <- reply{err: errors.New("el motor se cerró antes de responder")}
			delete(c.pending, id)
		}
		c.mu.Unlock()
		c.cancel()
		_ = c.cmd.Wait()
		close(c.done)
	}()
	reader := bufio.NewReaderSize(r, 256*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			c.dispatch(line)
		}
		if err != nil {
			return
		}
	}
}

func (c *Client) dispatch(line []byte) {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		go func() {
			result, err := c.handler.Request(c.ctx, m.Method, m.Params)
			out := message{JSONRPC: "2.0", ID: m.ID}
			if err != nil {
				out.Error = &RPCError{Code: -32000, Message: err.Error()}
			} else {
				raw, merr := json.Marshal(result)
				if merr != nil {
					out.Error = &RPCError{Code: -32603, Message: merr.Error()}
				} else {
					out.Result = raw
				}
			}
			_ = c.write(out)
		}()
	case m.Method != "":
		c.handler.Notify(m.Method, m.Params)
	default:
		key := string(m.ID)
		c.mu.Lock()
		ch := c.pending[key]
		delete(c.pending, key)
		c.mu.Unlock()
		if ch == nil {
			return
		}
		if m.Error != nil {
			ch <- reply{err: m.Error}
		} else {
			ch <- reply{result: m.Result}
		}
	}
}

func (c *Client) write(m message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// Call sends a request and waits for its answer. If ctx ends first, Call
// returns; the answer, when it arrives, is dropped.
func (c *Client) Call(ctx context.Context, method string, params any, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errors.New("el motor no está en marcha")
	}
	c.nextID++
	id := fmt.Sprintf("%d", c.nextID)
	ch := make(chan reply, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.write(message{JSONRPC: "2.0", ID: json.RawMessage(id), Method: method, Params: raw}); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return r.err
		}
		if result != nil && len(r.result) > 0 {
			return json.Unmarshal(r.result, result)
		}
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return ctx.Err()
	}
}

// Notify sends a notification: no answer is expected.
func (c *Client) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.write(message{JSONRPC: "2.0", Method: method, Params: raw})
}

// Close ends the agent process.
func (c *Client) Close() {
	c.cancel()
	_ = c.stdin.Close()
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

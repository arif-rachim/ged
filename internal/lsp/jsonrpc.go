// Package lsp is a small Language Server Protocol client: JSON-RPC 2.0 over
// stdio, a server manager, document sync and position conversion. All
// conversion between editor positions (line, rune column) and LSP
// positions happens in this package.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// RPCError is a JSON-RPC error response.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("%s (code %d)", e.Message, e.Code) }

// ErrMethodNotFound is the JSON-RPC "method not found" code.
const ErrMethodNotFound = -32601

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// Handler receives messages initiated by the server. For requests the
// returned value (or error) is sent back; for notifications it is ignored.
type Handler func(method string, params json.RawMessage, isRequest bool) (any, error)

// Conn is a JSON-RPC 2.0 connection with LSP base-protocol framing.
type Conn struct {
	w       io.Writer
	wmu     sync.Mutex
	r       *bufio.Reader
	handler Handler

	mu      sync.Mutex
	nextID  int64
	pending map[string]chan *message
	closed  bool
	err     error
	done    chan struct{}
}

// NewConn starts reading from r in a goroutine.
func NewConn(r io.Reader, w io.Writer, h Handler) *Conn {
	c := &Conn{w: w, r: bufio.NewReaderSize(r, 64<<10), handler: h, pending: map[string]chan *message{}, done: make(chan struct{})}
	go c.readLoop()
	return c
}

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err returns why the connection ended.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) write(msg *message) error {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = c.w.Write(body)
	return err
}

func readMessage(r *bufio.Reader) (*message, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
			length, err = strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return nil, fmt.Errorf("bad Content-Length %q", v)
			}
		}
	}
	if length < 0 {
		return nil, errors.New("missing Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	var msg message
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (c *Conn) readLoop() {
	var err error
	for {
		var msg *message
		msg, err = readMessage(c.r)
		if err != nil {
			break
		}
		switch {
		case msg.Method != "" && len(msg.ID) > 0: // request from server
			go c.answer(msg)
		case msg.Method != "": // notification
			if c.handler != nil {
				_, _ = c.handler(msg.Method, msg.Params, false)
			}
		default: // response
			c.mu.Lock()
			ch := c.pending[string(msg.ID)]
			delete(c.pending, string(msg.ID))
			c.mu.Unlock()
			if ch != nil {
				ch <- msg
			}
		}
	}
	c.mu.Lock()
	c.closed = true
	c.err = err
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.mu.Unlock()
	close(c.done)
}

func (c *Conn) answer(msg *message) {
	var res any
	err := error(&RPCError{Code: ErrMethodNotFound, Message: "method not found: " + msg.Method})
	if c.handler != nil {
		res, err = c.handler(msg.Method, msg.Params, true)
	}
	reply := &message{ID: msg.ID}
	if err != nil {
		var re *RPCError
		if !errors.As(err, &re) {
			re = &RPCError{Code: -32603, Message: err.Error()}
		}
		reply.Error = re
	} else {
		b, _ := json.Marshal(res)
		reply.Result = b
	}
	_ = c.write(reply)
}

// Call sends a request and decodes the result into result (may be nil).
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errors.New("connection closed")
	}
	c.nextID++
	id := json.RawMessage(strconv.FormatInt(c.nextID, 10))
	ch := make(chan *message, 1)
	c.pending[string(id)] = ch
	c.mu.Unlock()

	p, err := json.Marshal(params)
	if err != nil {
		return err
	}
	if err := c.write(&message{ID: id, Method: method, Params: p}); err != nil {
		return err
	}
	select {
	case resp, ok := <-ch:
		if !ok {
			return errors.New("connection closed")
		}
		if resp.Error != nil {
			return resp.Error
		}
		if result != nil && len(resp.Result) > 0 {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, string(id))
		c.mu.Unlock()
		_ = c.Notify("$/cancelRequest", map[string]any{"id": json.RawMessage(id)})
		return ctx.Err()
	}
}

// Notify sends a notification.
func (c *Conn) Notify(method string, params any) error {
	p, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.write(&message{Method: method, Params: p})
}

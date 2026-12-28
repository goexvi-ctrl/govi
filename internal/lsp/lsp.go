// Package lsp is the client side of the Language Server Protocol's transport:
// JSON-RPC messages, each with a Content-Length header, over a pair of pipes.
// It has what an editor needs to ask a server questions and nothing about any
// one language or method.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// maxMessage bounds a message from the server, against a corrupt header.
const maxMessage = 1 << 30

// ErrClosed is the error of a call whose server has gone away.
var ErrClosed = errors.New("connection closed")

// Error is an error reply from the server.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

const methodNotFound = -32601

// Conn is a connection to a language server. One goroutine reads what the
// server sends for as long as the connection lasts, and another writes, so
// no method blocks on the pipes. The methods may be called concurrently.
type Conn struct {
	w    io.WriteCloser
	wake chan struct{} // buffered(1): out, closing or err has changed
	done chan struct{} // closed when the reader has ended

	mu      sync.Mutex
	out     [][]byte // messages not yet written
	closing bool
	err     error // why the connection ended
	nextID  int64
	calls   map[int64]*Call
}

// Call is a request sent to the server.
type Call struct {
	conn   *Conn
	id     int64
	done   chan struct{}
	result json.RawMessage
	err    error
}

type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// NewConn returns a connection to the server that writes to r and reads w.
func NewConn(r io.Reader, w io.WriteCloser) *Conn {
	c := &Conn{
		w:     w,
		wake:  make(chan struct{}, 1),
		done:  make(chan struct{}),
		calls: map[int64]*Call{},
	}
	go c.read(bufio.NewReader(r))
	go c.write()
	return c
}

// Done is closed once the server's output has ended.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err returns why the connection ended, or nil while it is up.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close closes the server's input once what was sent before has been written.
func (c *Conn) Close() {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	c.signal()
}

// Notify sends a message that has no reply.
func (c *Conn) Notify(method string, params any) error {
	p, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.send(message{Method: method, Params: p})
}

// Call sends a request. A failure to send it is reported by Result.
func (c *Conn) Call(method string, params any) *Call {
	call := &Call{conn: c, done: make(chan struct{})}
	p, err := json.Marshal(params)
	if err == nil {
		c.mu.Lock()
		c.nextID++
		call.id = c.nextID
		if err = c.err; err == nil {
			c.calls[call.id] = call
		}
		c.mu.Unlock()
	}
	if err != nil {
		call.err = err
		close(call.done)
		return call
	}
	_ = c.send(message{ID: idOf(call.id), Method: method, Params: p})
	return call
}

// Done is closed when the reply is in, or can no longer come.
func (call *Call) Done() <-chan struct{} { return call.done }

// Result waits for the reply and stores its result in v.
func (call *Call) Result(v any) error {
	<-call.done
	if call.err != nil {
		return call.err
	}
	if len(call.result) == 0 {
		return nil
	}
	return json.Unmarshal(call.result, v)
}

// Cancel gives up on the call: the server is told, and any reply is dropped.
func (call *Call) Cancel() {
	if call.conn.take(call.id) == nil {
		return // already answered
	}
	call.err = errors.New("canceled")
	close(call.done)
	_ = call.conn.Notify("$/cancelRequest", map[string]any{"id": call.id})
}

func idOf(id int64) json.RawMessage { return strconv.AppendInt(nil, id, 10) }

// take removes the call with this id from the calls waiting for a reply. The
// one who gets it finishes it.
func (c *Conn) take(id int64) *Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	call := c.calls[id]
	delete(c.calls, id)
	return call
}

func (c *Conn) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Conn) send(m message) error {
	m.Version = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.mu.Lock()
	err = c.err
	if err == nil && !c.closing {
		c.out = append(c.out, b)
	}
	c.mu.Unlock()
	c.signal()
	return err
}

// write writes the queued messages until the connection is closed or fails.
func (c *Conn) write() {
	defer c.w.Close()
	for range c.wake {
		c.mu.Lock()
		out, end := c.out, c.closing || c.err != nil
		c.out = nil
		c.mu.Unlock()
		for _, b := range out {
			if _, err := fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n%s", len(b), b); err != nil {
				c.fail(ErrClosed)
				return
			}
		}
		if end {
			return
		}
	}
}

// fail ends the connection, and every call still waiting for a reply.
func (c *Conn) fail(err error) {
	c.mu.Lock()
	if c.err == nil {
		c.err = err
	}
	calls := c.calls
	c.calls = map[int64]*Call{}
	c.mu.Unlock()
	for _, call := range calls {
		call.err = err
		close(call.done)
	}
	c.signal()
}

func (c *Conn) read(r *bufio.Reader) {
	defer close(c.done)
	for {
		m, err := readMessage(r)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				err = ErrClosed
			}
			c.fail(err)
			// Keep the server from blocking on a full pipe until it ends.
			_, _ = io.Copy(io.Discard, r)
			return
		}
		switch {
		case m.Method != "" && len(m.ID) > 0:
			c.answer(m)
		case m.Method != "":
			// A notification: nothing here has a use for one.
		default:
			id, err := strconv.ParseInt(string(m.ID), 10, 64)
			if err != nil {
				continue
			}
			if call := c.take(id); call != nil {
				if m.Error != nil {
					call.err = m.Error
				}
				call.result = m.Result
				close(call.done)
			}
		}
	}
}

// answer replies to a request from the server, which may wait for the reply
// before it does anything else.
func (c *Conn) answer(m message) {
	reply := message{ID: m.ID, Result: json.RawMessage("null")}
	switch m.Method {
	case "workspace/configuration":
		// No settings: null for each item asked for.
		var p struct {
			Items []json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(m.Params, &p)
		reply.Result, _ = json.Marshal(make([]any, len(p.Items)))
	case "client/registerCapability", "client/unregisterCapability",
		"window/workDoneProgress/create", "window/showMessageRequest",
		"workspace/workspaceFolders":
	default:
		reply.Result = nil
		reply.Error = &Error{Code: methodNotFound, Message: m.Method + ": not supported"}
	}
	_ = c.send(reply)
}

func readMessage(r *bufio.Reader) (m message, err error) {
	size := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return m, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if name, val, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "Content-Length") {
			if size, err = strconv.Atoi(strings.TrimSpace(val)); err != nil {
				return m, fmt.Errorf("bad header %q", line)
			}
		}
	}
	if size < 0 || size > maxMessage {
		return m, errors.New("message without a usable Content-Length")
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

// FileURI returns the URI of the file with this absolute path.
func FileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// FilePath returns the path of a file URI.
func FilePath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" || u.Path == "" {
		return "", fmt.Errorf("%s: not a file", uri)
	}
	return u.Path, nil
}

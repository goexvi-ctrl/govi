package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// server is the far end of a Conn.
type server struct {
	t *testing.T
	r *bufio.Reader
	w io.WriteCloser
}

func newPair(t *testing.T) (*Conn, *server) {
	fromServer, serverOut := io.Pipe()
	serverIn, toServer := io.Pipe()
	c := NewConn(fromServer, toServer)
	s := &server{t, bufio.NewReader(serverIn), serverOut}
	t.Cleanup(func() { serverOut.Close(); serverIn.Close() })
	return c, s
}

func (s *server) recv() message {
	s.t.Helper()
	m, err := readMessage(s.r)
	if err != nil {
		s.t.Fatal(err)
	}
	return m
}

func (s *server) send(body string) {
	fmt.Fprintf(s.w, "Content-Type: x\r\ncontent-length: %d\r\n\r\n%s", len(body), body)
}

func finished(t *testing.T, call *Call) {
	t.Helper()
	select {
	case <-call.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("call did not finish")
	}
}

func TestCalls(t *testing.T) {
	c, s := newPair(t)
	one := c.Call("one", map[string]int{"x": 1})
	two := c.Call("two", nil)
	three := c.Call("three", nil)
	m1, m2, m3 := s.recv(), s.recv(), s.recv()
	if m1.Method != "one" || string(m1.Params) != `{"x":1}` || m1.Version != "2.0" {
		t.Errorf("first request: %+v", m1)
	}
	// Out of order, with a notification and an unknown reply between.
	s.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":{"code":5,"message":"no such thing"}}`, m2.ID))
	s.send(`{"jsonrpc":"2.0","method":"window/logMessage","params":{}}`)
	s.send(`{"jsonrpc":"2.0","id":999,"result":1}`)
	s.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":null}`, m3.ID))
	s.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":["é"]}`, m1.ID))
	for _, call := range []*Call{one, two, three} {
		finished(t, call)
	}
	var got []string
	if err := one.Result(&got); err != nil || len(got) != 1 || got[0] != "é" {
		t.Errorf("one: %q, %v", got, err)
	}
	var e *Error
	if err := two.Result(&got); !errors.As(err, &e) || e.Code != 5 || e.Error() != "no such thing" {
		t.Errorf("two: %v", err)
	}
	got = nil
	if err := three.Result(&got); err != nil || got != nil {
		t.Errorf("three: %q, %v", got, err)
	}
}

func TestServerRequests(t *testing.T) {
	_, s := newPair(t)
	s.send(`{"jsonrpc":"2.0","id":"a","method":"workspace/configuration","params":{"items":[{},{}]}}`)
	if m := s.recv(); string(m.ID) != `"a"` || string(m.Result) != "[null,null]" {
		t.Errorf("configuration: %+v", m)
	}
	s.send(`{"jsonrpc":"2.0","id":2,"method":"client/registerCapability","params":{}}`)
	m := s.recv()
	if string(m.ID) != "2" || m.Error != nil {
		t.Errorf("registerCapability: %+v", m)
	}
	s.send(`{"jsonrpc":"2.0","id":3,"method":"workspace/applyEdit","params":{}}`)
	if m := s.recv(); m.Error == nil || m.Error.Code != methodNotFound {
		t.Errorf("applyEdit: %+v", m)
	}
}

func TestCancel(t *testing.T) {
	c, s := newPair(t)
	call := c.Call("slow", nil)
	id := s.recv().ID
	call.Cancel()
	call.Cancel()
	finished(t, call)
	if err := call.Result(nil); err == nil {
		t.Error("a canceled call has no error")
	}
	if m := s.recv(); m.Method != "$/cancelRequest" || string(m.Params) != fmt.Sprintf(`{"id":%s}`, id) {
		t.Errorf("cancel: %+v", m)
	}
	s.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":1}`, id)) // too late
	next := c.Call("next", nil)
	s.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":7}`, s.recv().ID))
	var n int
	if err := next.Result(&n); err != nil || n != 7 {
		t.Errorf("next: %d, %v", n, err)
	}
}

func TestServerGone(t *testing.T) {
	for name, last := range map[string]string{
		"end":        "",
		"cut short":  "Content-Length: 50\r\n\r\n{",
		"bad length": "Content-Length: x\r\n\r\n",
		"no length":  "\r\n",
		"too long":   "Content-Length: 99999999999\r\n\r\n",
		"not JSON":   "Content-Length: 3\r\n\r\nabc",
	} {
		c, s := newPair(t)
		call := c.Call("x", nil)
		s.recv()
		go func() {
			io.WriteString(s.w, last)
			s.w.Close()
		}()
		finished(t, call)
		if call.Result(nil) == nil || c.Err() == nil {
			t.Errorf("%s: no error", name)
		}
		after := c.Call("y", nil)
		finished(t, after)
		if after.Result(nil) == nil || c.Notify("z", nil) == nil {
			t.Errorf("%s: no error afterwards", name)
		}
	}
}

// Sending never blocks, even when the server does not read, and Close lets
// what was sent go out first.
func TestSendDoesNotBlock(t *testing.T) {
	c, s := newPair(t)
	big := strings.Repeat("x", 1<<20)
	for range 5 {
		if err := c.Notify("big", big); err != nil {
			t.Fatal(err)
		}
	}
	c.Close()
	for range 5 {
		var got string
		if json.Unmarshal(s.recv().Params, &got); len(got) != len(big) {
			t.Fatalf("%d bytes", len(got))
		}
	}
	if _, err := s.r.ReadByte(); err != io.EOF {
		t.Errorf("after Close: %v", err)
	}
}

func TestURI(t *testing.T) {
	for _, path := range []string{"/a/b.go", "/a b/é#%?.go", "/m/x@v1.0.0+inc/a.go"} {
		if got, err := FilePath(FileURI(path)); got != path || err != nil {
			t.Errorf("%q -> %q, %v", path, got, err)
		}
	}
	for _, uri := range []string{"http://x/a.go", "untitled:1", "%"} {
		if p, err := FilePath(uri); err == nil {
			t.Errorf("%q -> %q", uri, p)
		}
	}
}

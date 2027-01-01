package smshrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

// openHost is what TestOpen has in place of the app. The command is registered
// before all tests, as shells that an earlier one left behind may still be ending.
var openHost atomic.Pointer[OpenHost]

func TestMain(m *testing.M) {
	SetOpenHost(OpenHost{
		Start: func(request int64, items []shell.Opened, inShell bool) {
			openHost.Load().Start(request, items, inShell)
		},
		Cancel: func(request int64) { openHost.Load().Cancel(request) },
	})
	os.Exit(m.Run())
}

func TestOpen(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a b.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	asked := make(chan string, 10)
	cancelled := make(chan int64, 10)
	waiting := make(chan int64, 1)
	openHost.Store(&OpenHost{
		Start: func(request int64, items []shell.Opened, inShell bool) {
			if items[0].Link == "wait:" {
				waiting <- request
				return
			}
			var message []string
			for _, i := range items {
				if strings.HasPrefix(i.Link, "bad:") {
					message = append(message, i.Name+": no app")
				}
			}
			asked <- fmt.Sprintf("%v %v", inShell, items)
			go func() {
				AnswerOpen(request, strings.Join(message, "\n"))
				AnswerOpen(request, "too often")
			}()
		},
		Cancel: func(request int64) { cancelled <- request },
	})

	s := OpenSession(dir, 80, 24, time.Minute)
	defer s.Close()
	feed := func(line, want string) {
		t.Helper()
		s.Feed(line, time.Minute)
		if got := s.Output(); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
	wantAsked := func(want string) {
		t.Helper()
		select {
		case got := <-asked:
			if got != want {
				t.Errorf("asked %q, want %q", got, want)
			}
		default:
			t.Errorf("not asked, want %q", want)
		}
	}
	items := "[{a b.txt " + dir + "/a b.txt } {bad:x  bad:x}]"
	feed("open 'a b.txt' bad:x; echo $?", "open: bad:x: no app\n1\n")
	wantAsked("true " + items)
	feed("open 'a b.txt'; echo $?", "0\n")
	wantAsked("true [{a b.txt " + dir + "/a b.txt }]")

	// The app has to know that the main thread waits for a ":!".
	_, errOut, status, _ := New().Run("open 'a b.txt' bad:x", "", dir, 80, 24, never)
	if errOut != "open: bad:x: no app\n" || status != 1 {
		t.Errorf(":!: %q %d", errOut, status)
	}
	wantAsked("false " + items)

	// ^C takes the request back, and an answer that comes later does nothing.
	s.Feed("open wait:", 0)
	request := <-waiting
	s.Interrupt()
	select {
	case got := <-cancelled:
		if got != request {
			t.Errorf("cancelled %d, want %d", got, request)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("not cancelled")
	}
	AnswerOpen(request, "too late")
	for end := time.Now().Add(10 * time.Second); s.Running(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still waiting")
		}
	}
	s.Output()
	feed("echo $?", "130\n")
}

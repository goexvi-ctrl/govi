package smshrun

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

func TestFolders(t *testing.T) {
	home := t.TempDir()
	defer func(was, cloud string) { Home, ICloud = was, cloud }(Home, ICloud)
	Home, ICloud = home, "/lib/iCloud"
	var mu sync.Mutex
	var asked, cancelled []string
	var list []shell.Folder
	reply := func(request int64, name string) { // what the user does
		folder := shell.Folder{Name: "Work", Path: "/w", Link: home + "/Work"}
		if name == "cancel" {
			AnswerFolder(request, shell.Folder{}, shell.ErrNoFolder)
			return
		}
		mu.Lock()
		list = append(list, folder)
		mu.Unlock()
		AnswerFolder(request, folder, nil)
		AnswerFolder(request, folder, nil) // too often, which does nothing
	}
	waiting := make(chan struct{}, 1)
	SetFolderHost(FolderHost{
		Dir: home,
		Ask: func(request int64, name string) {
			mu.Lock()
			asked = append(asked, "<"+name+">")
			mu.Unlock()
			if name == "wait" {
				waiting <- struct{}{}
				return
			}
			go reply(request, name)
		},
		Cancel: func(request int64) {
			mu.Lock()
			defer mu.Unlock()
			cancelled = append(cancelled, "yes")
			go reply(request, "cancel") // too late
		},
		Release: func(name string) error {
			mu.Lock()
			defer mu.Unlock()
			if len(list) == 0 {
				return errors.New("none")
			}
			list = nil
			return nil
		},
		List: func() []shell.Folder {
			mu.Lock()
			defer mu.Unlock()
			return list
		},
	})
	defer shell.UnregisterBuiltin("addfolder")

	s := OpenSession(home, 80, 24, time.Minute)
	defer s.Close()
	feed := func(line, want string) {
		t.Helper()
		s.Feed(line, time.Minute)
		if got := s.Output(); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
	feed("addfolder; echo $? $ICLOUD $FOLDERS", "~/Work -> /w\n0 /lib/iCloud "+home+"\n")
	feed("addfolder cancel; echo $?", "addfolder: no folder was chosen\n1\n")
	if c := s.Complete("addfolder -r W", time.Minute); c.Insert != "ork " {
		t.Errorf("completes to %+v", c)
	}

	// :! can do all but show the dialog.
	out, errOut, status, _ := New().Run("HOME=/x; addfolder -l; addfolder x", "", home, 80, 24, never)
	if out != "$FOLDERS/Work -> /w\n" || !strings.Contains(errOut, "only :shell can add a folder") || status != 1 {
		t.Errorf(":!: %q %q %d", out, errOut, status)
	}
	feed("addfolder -r Work; addfolder -l", "")

	// ^C closes the dialog.
	s.Feed("addfolder wait", 0)
	<-waiting
	s.Interrupt()
	for end := time.Now().Add(10 * time.Second); s.Running(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still waiting for the user")
		}
	}
	feed("echo $?", "130\n")
	mu.Lock()
	defer mu.Unlock()
	if got := strings.Join(asked, " "); got != "<> <cancel> <wait>" || len(cancelled) != 1 {
		t.Errorf("asked %q, cancelled %q", got, cancelled)
	}
}

// The iPad app has copies of smsh's Swift files, as build.sh cannot use a package.
// Copy them again when smsh is updated.
func TestSwiftCopies(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/goexvi-ctrl/smsh").Output()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(strings.TrimSpace(string(dir)), "swift", "*.swift"))
	if err != nil || len(files) < 2 {
		t.Fatalf("%q, %v", files, err)
	}
	for _, file := range files {
		theirs, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		ours, err := os.ReadFile(filepath.Join("../ios", filepath.Base(file)))
		if err != nil {
			t.Error(err)
		} else if string(ours) != string(theirs) {
			t.Errorf("gui/ios/%s is not that of the smsh in go.mod", filepath.Base(file))
		}
	}
}

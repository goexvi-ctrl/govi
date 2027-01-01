package smshrun

import (
	"context"
	"errors"

	"github.com/goexvi-ctrl/smsh/shell"
)

// ICloud is the path of a link to iCloud Drive, which the shells get as
// $ICLOUD, or "". Set it before the first one is started.
var ICloud string

// FolderHost is the app's part of addfolder. Ask runs on the goroutine of a
// shell and must not wait for the user: the app calls AnswerFolder when the
// dialog has closed. The others are as in shell.Folders.
type FolderHost struct {
	Dir     string                           // the directory of the links, $FOLDERS
	Ask     func(request int64, name string) // open the dialog
	Cancel  func(request int64)              // close it, if it is still open
	Release func(name string) error
	List    func() []shell.Folder
}

// SetFolderHost gives all shells addfolder. Call it before the first is started.
func SetFolderHost(h FolderHost) {
	shell.RegisterFolders(folders{h})
}

// errOnlyInShell is for ":!addfolder". The main thread waits for a ":!" command,
// and could not show a dialog.
var errOnlyInShell = errors.New("only :shell can add a folder")

// sessionKey is in the context of a Session's shell.
type sessionKey struct{}

type folders struct{ host FolderHost }

type folderAnswer struct {
	folder shell.Folder
	err    error
}

var asks requests[folderAnswer]

func (f folders) Add(ctx context.Context, name string) (shell.Folder, error) {
	if ctx.Value(sessionKey{}) == nil {
		return shell.Folder{}, errOnlyInShell
	}
	a, err := asks.ask(ctx, func(request int64) { f.host.Ask(request, name) }, f.host.Cancel)
	if err != nil {
		return shell.Folder{}, err
	}
	return a.folder, a.err
}

func (f folders) Release(name string) error { return f.host.Release(name) }

func (f folders) List() []shell.Folder { return f.host.List() }

func (f folders) Dir() string { return f.host.Dir }

// AnswerFolder ends the request of an Ask, with the folder added or an error:
// shell.ErrNoFolder if the user chose none. It does nothing for a request that
// has been cancelled.
func AnswerFolder(request int64, folder shell.Folder, err error) {
	asks.answer(request, folderAnswer{folder, err})
}

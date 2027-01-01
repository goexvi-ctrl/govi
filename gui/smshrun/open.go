package smshrun

import (
	"context"
	"errors"

	"github.com/goexvi-ctrl/smsh/shell"
)

// OpenHost is the app's part of open. Start has the app show the items, and
// Cancel takes that back if nothing is on the screen yet. Both run on the
// goroutine of a shell and must not wait: the app calls AnswerOpen.
//
// inShell is set for :shell. Otherwise the command is one of ":!" and the like,
// for which the main thread waits, so the app has to answer before it has shown
// anything.
type OpenHost struct {
	Start  func(request int64, items []shell.Opened, inShell bool)
	Cancel func(request int64)
}

// SetOpenHost gives all shells open. Call it before the first is started.
func SetOpenHost(h OpenHost) { shell.RegisterOpener(opener{h}) }

type opener struct{ host OpenHost }

var opens requests[string]

func (o opener) Open(ctx context.Context, items []shell.Opened) error {
	inShell := ctx.Value(sessionKey{}) != nil
	message, err := opens.ask(ctx, func(request int64) {
		o.host.Start(request, items, inShell)
	}, o.host.Cancel)
	if err == nil && message != "" {
		err = errors.New(message)
	}
	return err
}

// AnswerOpen ends the request of a Start. message has a line for each item that
// cannot be shown, and is "" if there is none. It does nothing for a request
// that has been cancelled.
func AnswerOpen(request int64, message string) { opens.answer(request, message) }

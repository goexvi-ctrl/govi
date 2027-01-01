package smshrun

import (
	"context"
	"sync"
)

// requests are what shells have asked of the app and wait for. Each has a
// number, by which the app gives its answer, an A.
type requests[A any] struct {
	mu      sync.Mutex
	last    int64
	waiting map[int64]chan A
}

// ask has start make a request, and waits for the answer. Once ctx is done it
// calls cancel instead and returns the error of ctx. Neither may wait for the
// user: they run on the goroutine of the shell.
func (r *requests[A]) ask(ctx context.Context, start, cancel func(request int64)) (A, error) {
	c := make(chan A, 1)
	r.mu.Lock()
	r.last++
	request := r.last
	if r.waiting == nil {
		r.waiting = map[int64]chan A{}
	}
	r.waiting[request] = c
	r.mu.Unlock()

	start(request)
	select {
	case a := <-c:
		return a, nil
	case <-ctx.Done():
		r.mu.Lock()
		delete(r.waiting, request)
		r.mu.Unlock()
		cancel(request)
		var none A
		return none, ctx.Err()
	}
}

// answer ends a request. It does nothing for one that has been cancelled, or
// answered before.
func (r *requests[A]) answer(request int64, a A) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.waiting[request]; c != nil {
		c <- a
		delete(r.waiting, request)
	}
}

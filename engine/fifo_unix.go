//go:build unix

package engine

import (
	"io"
	"os"
	"sync/atomic"
	"syscall"
	"time"
)

// fifoPoll is how often a wait on a FIFO looks for an interrupt.
const fifoPoll = 10 * time.Millisecond

// fifo is one end of a FIFO (or another file that can make a read or a write
// wait), opened so that a ^C or a fatal signal ends a wait on it. nvi gets
// this from the signal itself, which stops its open(2) with EINTR.
type fifo struct {
	e    *Engine
	fd   int
	path string
}

// openFIFO opens path with flag, O_RDONLY or O_WRONLY, waiting for the other
// end as open(2) does. It returns errInterrupted when a ^C or a fatal signal
// comes first.
func (e *Engine) openFIFO(path string, flag int) (*fifo, error) {
	type result struct {
		fd  int
		err error
	}
	done := make(chan result, 1)
	var dropped atomic.Bool
	go func() {
		for {
			fd, err := syscall.Open(path, flag|syscall.O_CLOEXEC, 0)
			if err == syscall.EINTR && !dropped.Load() {
				continue
			}
			done <- result{fd, err}
			return
		}
	}()
	tick := time.NewTicker(fifoPoll)
	defer tick.Stop()
	for {
		select {
		case r := <-done:
			if r.err != nil {
				return nil, &os.PathError{Op: "open", Path: path, Err: r.err}
			}
			// The other end has been there: from here a wait is a
			// poll, not a blocked call.
			_ = syscall.SetNonblock(r.fd, true)
			return &fifo{e: e, fd: r.fd, path: path}, nil
		case <-tick.C:
			if !e.stopWaiting() {
				continue
			}
			dropped.Store(true)
			// End the open that still waits, by opening the other end
			// for a moment.
			go func() {
				for range 100 {
					other := syscall.O_WRONLY
					if flag == syscall.O_WRONLY {
						other = syscall.O_RDONLY
					}
					if fd, err := syscall.Open(path, other|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0); err == nil {
						defer syscall.Close(fd)
					}
					select {
					case r := <-done:
						if r.err == nil {
							syscall.Close(r.fd)
						}
						return
					case <-time.After(fifoPoll):
					}
				}
			}()
			return nil, errInterrupted
		}
	}
}

// retry runs op, a read or a write of the FIFO, until it does not have to
// wait, or returns errInterrupted.
func (f *fifo) retry(name string, op func() (int, error)) (int, error) {
	for {
		n, err := op()
		switch err {
		case nil:
			return n, nil
		case syscall.EINTR:
		case syscall.EAGAIN:
			time.Sleep(fifoPoll)
		default:
			return 0, &os.PathError{Op: name, Path: f.path, Err: err}
		}
		if f.e.stopWaiting() {
			return 0, errInterrupted
		}
	}
}

func (f *fifo) Read(p []byte) (int, error) {
	n, err := f.retry("read", func() (int, error) { return syscall.Read(f.fd, p) })
	if err == nil && n == 0 && len(p) > 0 {
		return 0, io.EOF
	}
	return n, err
}

func (f *fifo) Write(p []byte) (int, error) {
	total := 0
	for total < len(p) {
		// A write larger than the FIFO takes at once is cut short there.
		n, err := f.retry("write", func() (int, error) { return syscall.Write(f.fd, p[total:]) })
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func (f *fifo) Close() error { return syscall.Close(f.fd) }

// readFIFO reads all that the writers of the FIFO path give, as :r does.
func (e *Engine) readFIFO(path string) ([]byte, error) {
	f, err := e.openFIFO(path, syscall.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

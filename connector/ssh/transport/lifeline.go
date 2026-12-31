// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// stepSize is how much of a file one step reads or writes, so that a slow
// host is not taken for a silent one.
const stepSize = 32 << 10

// lifeline closes a connection whose host stops answering, or whose user
// cancels. Between steps the connection may stay open for as long as it likes.
type lifeline struct {
	close func()
	// step is how long the host has for one step, grace once cancelled.
	step, grace time.Duration

	mu    sync.Mutex
	timer *time.Timer
	// unfollow ends the watch over the context followed, the turn'th one.
	unfollow func() bool
	turn     int
	// outlast keeps the connection when that context ends.
	outlast bool
	// err is why the connection was closed.
	err error
	// cancelled is why the user's context ended.
	cancelled error
	// committed tells that the key file on the host is being replaced: from
	// then on a cancelled operation has to finish or put the old one back.
	committed bool
}

// follow makes the end of ctx the end of the connection, in place of the
// context followed before. With outlast it only ends a step that is stuck.
func (l *lifeline) follow(ctx context.Context, outlast bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.unfollow != nil {
		l.unfollow()
	}
	l.turn++
	turn := l.turn
	l.cancelled, l.outlast = ctx.Err(), outlast
	l.unfollow = context.AfterFunc(ctx, func() { l.cancel(ctx, turn) })
}

func (l *lifeline) cancel(ctx context.Context, turn int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if turn != l.turn {
		return // too late, another context is followed
	}
	l.cancelled = ctx.Err()
	if !l.committed && !l.outlast {
		l.end(l.cancelled)
	} else if l.timer != nil {
		l.timer.Reset(l.grace)
	}
}

// end closes the connection; l.mu is held.
func (l *lifeline) end(err error) {
	if l.err == nil {
		l.err = err
		l.close()
	}
}

// commit has cancelling wait from now on, see committed.
func (l *lifeline) commit() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.committed = true
}

// hurry gives the steps from now on no more than the grace.
func (l *lifeline) hurry() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.step = min(l.step, l.grace)
}

// do runs one step.
func (l *lifeline) do(op func() error) error {
	if l == nil {
		return op()
	}
	l.mu.Lock()
	if l.err != nil {
		defer l.mu.Unlock()
		return l.err
	}
	limit := l.step
	if l.cancelled != nil {
		limit = min(limit, l.grace)
	}
	l.timer = time.AfterFunc(limit, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.end(os.ErrDeadlineExceeded)
	})
	l.mu.Unlock()

	err := op()

	l.mu.Lock()
	defer l.mu.Unlock()
	l.timer.Stop()
	l.timer = nil
	if err != nil && l.err != nil {
		return fmt.Errorf("%w (%v)", l.err, err)
	}
	return err
}

// watch is do for a step with a result.
func watch[T any](l *lifeline, op func() (T, error)) (result T, err error) {
	err = l.do(func() (err error) {
		result, err = op()
		return err
	})
	return result, err
}

// watchedFile reads and writes a remote file in steps.
type watchedFile struct {
	file io.ReadWriteCloser
	link *lifeline
}

// *[watchedFile] implements [io.ReadWriteCloser]
var _ io.ReadWriteCloser = (*watchedFile)(nil)

// Read implements [io.Reader].
func (f *watchedFile) Read(p []byte) (int, error) {
	return watch(f.link, func() (int, error) { return f.file.Read(p[:min(len(p), stepSize)]) })
}

// Write implements [io.Writer].
func (f *watchedFile) Write(p []byte) (written int, err error) {
	for len(p) > 0 && err == nil {
		var n int
		n, err = watch(f.link, func() (int, error) { return f.file.Write(p[:min(len(p), stepSize)]) })
		written += n
		p = p[n:]
		if n == 0 && err == nil {
			err = io.ErrShortWrite
		}
	}
	return written, err
}

// Close implements [io.Closer].
func (f *watchedFile) Close() error { return f.link.do(f.file.Close) }

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"context"
	"fmt"
	"sync"

	gg "github.com/go-gui-org/go-gui/gui"
)

// work counts the background work still running; see [Wait].
var work sync.WaitGroup

// Load runs fn off the frame thread with the window's context and done
// with its result on the frame thread; done may be nil.
func Load[T any](w *gg.Window, fn func(context.Context) (T, error), done func(*gg.Window, T, error)) {
	work.Add(1)
	go func() {
		defer work.Done()
		v, err := call(w.Ctx(), fn)
		if done != nil {
			w.QueueCommand(func(w *gg.Window) { done(w, v, err); w.InvalidateLayout() })
		}
	}()
}

// call runs fn; a panic becomes an error, so it cannot take the window
// down with the client still open.
func call[T any](ctx context.Context, fn func(context.Context) (T, error)) (v T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	return fn(ctx)
}

// Go is [Load] for work without a result.
func Go(w *gg.Window, fn func(context.Context) error, done func(*gg.Window, error)) {
	Load(w, func(ctx context.Context) (struct{}, error) { return struct{}{}, fn(ctx) }, func(w *gg.Window, _ struct{}, err error) {
		if done != nil {
			done(w, err)
		}
	})
}

// Wait returns once all work started with [Load] or [Go] has returned. Call
// it after the window closed (which cancels its context) and before closing
// what the work uses.
func Wait() { work.Wait() }

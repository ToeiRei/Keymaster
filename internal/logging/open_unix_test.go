// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build unix

package logging

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestFIFOLogPathFailsInsteadOfBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keymaster.log")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		w, err := newDailyWriter(path, 0, time.Now, noReport)
		if err == nil {
			_ = w.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO log path was accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("opening a FIFO log path blocked")
	}
}

func TestFIFOSwappedInAfterStartIsNotOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		// openRegular's flags must not wait for a reader even when the
		// check before the open is bypassed by a race.
		f, err := openRegular(path, unix.O_WRONLY)
		if err == nil {
			_ = f.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO was opened")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("opening a FIFO blocked")
	}
}

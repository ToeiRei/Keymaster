// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build unix

package ipc

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestTheDirectoryIsPrivate(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	dir := filepath.Join(base, "keymaster")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if got, err := directory(); got != dir || err != nil {
		t.Fatalf("%q, %v", got, err)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 {
		t.Errorf("%v, %v", info.Mode(), err)
	}
	// a link may lead to a place of others
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if got, err := directory(); got == dir {
		t.Errorf("follows a link: %q, %v", got, err)
	}
	if _, err := private(dir); !errors.Is(err, ErrForeign) {
		t.Error(err)
	}
}

func TestACrashLeavesNothingInTheWay(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	dir, err := directory()
	if err != nil {
		t.Fatal(err)
	}
	dead, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "x.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	dead.SetUnlinkOnClose(false)
	if err := dead.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Dial(t.Context(), "x"); !errors.Is(err, ErrNotRunning) {
		t.Error(err)
	}
	l, err := Listen("x")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Error(err)
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ipc

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestThePipeIsForItsUserOnly(t *testing.T) {
	l, err := Listen("windows-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		if conn, err := l.Accept(); err == nil {
			defer func() { _ = conn.Close() }()
			_, _ = conn.Read(make([]byte, 1))
		}
	}()
	conn, err := Dial(t.Context(), "windows-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := checkOwner(conn, "S-1-5-18"); !errors.Is(err, ErrForeign) {
		t.Errorf("took the pipe for one of the system: %v", err)
	}
	user, err := userSID()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(conn.(interface{ Fd() uintptr }).Fd()), windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if s := sd.String(); strings.Count(s, "(") != 1 || !strings.Contains(s, user) {
		t.Errorf("open to %s", s)
	}
}

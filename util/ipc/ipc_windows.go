// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ipc

import (
	"context"
	"errors"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

var hungUp = []error{windows.ERROR_BROKEN_PIPE, windows.ERROR_NO_DATA, windows.ERROR_PIPE_NOT_CONNECTED}

// Listen listens at name until the listener closes or the process ends.
func Listen(name string) (net.Listener, error) {
	user, err := userSID()
	if err != nil {
		return nil, err
	}
	// owned by and open to this user only; an elevated process would else make
	// the administrators the owner
	l, err := winio.ListenPipe(pipePath(user, name), &winio.PipeConfig{SecurityDescriptor: "O:" + user + "D:P(A;;GA;;;" + user + ")"})
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_PIPE_BUSY) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, ErrInUse
	}
	return l, err
}

// Dial connects to the listener at name.
func Dial(ctx context.Context, name string) (net.Conn, error) {
	user, err := userSID()
	if err != nil {
		return nil, err
	}
	conn, err := winio.DialPipeContext(ctx, pipePath(user, name))
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, ErrNotRunning
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, ErrForeign
	}
	if err != nil {
		return nil, err
	}
	if err := checkOwner(conn, user); err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return conn, nil
}

func pipePath(user, name string) string { return `\\.\pipe\keymaster-` + user + "-" + name }

func userSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// checkOwner refuses a pipe of someone else: anybody can take a free name.
func checkOwner(conn net.Conn, user string) error {
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("the pipe has no handle")
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(pipe.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if owner.String() != user {
		return ErrForeign
	}
	return nil
}

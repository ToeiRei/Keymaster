// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build unix

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

var hungUp = []error{unix.ECONNRESET, unix.EPIPE}

// listener is a socket with the lock file that tells a live one from what a
// crash left behind.
type listener struct {
	net.Listener
	lock *os.File
	once sync.Once
	err  error
}

// Close removes the socket, then lets others listen.
func (l *listener) Close() error {
	l.once.Do(func() { l.err = errors.Join(l.Listener.Close(), l.lock.Close()) })
	return l.err
}

// Listen listens at name until the listener closes or the process ends.
func Listen(name string) (net.Listener, error) {
	dir, err := directory()
	if err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = ErrInUse
		}
		return nil, errors.Join(err, lock.Close())
	}
	path := filepath.Join(dir, name+".sock")
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.Join(err, lock.Close())
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return &listener{Listener: l, lock: lock}, nil
}

// Dial connects to the listener at name.
func Dial(ctx context.Context, name string) (net.Conn, error) {
	dir, err := directory()
	if err != nil {
		return nil, err
	}
	conn, err := new(net.Dialer).DialContext(ctx, "unix", filepath.Join(dir, name+".sock"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ECONNREFUSED) {
		return nil, ErrNotRunning
	}
	return conn, err
}

// directory is where the sockets are: a directory only this user can enter.
// All processes of a user should find the same, also those without a
// session, such as cron jobs.
func directory() (string, error) {
	uid := os.Getuid()
	var bases []string
	if dir := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(dir) {
		bases = append(bases, dir)
	}
	bases = append(bases, "/run/user/"+strconv.Itoa(uid))
	if dir, err := os.UserCacheDir(); err == nil {
		// a new home may have none yet; later it would move the socket
		if checkOwner(filepath.Dir(dir)) == nil {
			_ = os.Mkdir(dir, 0700)
		}
		bases = append(bases, dir)
	}
	for _, base := range bases {
		if checkOwner(base) != nil {
			continue
		}
		if dir, err := private(filepath.Join(base, "keymaster")); err == nil {
			return dir, nil
		}
	}
	return private(filepath.Join(os.TempDir(), "keymaster-"+strconv.Itoa(uid)))
}

// private makes dir for this user alone, or checks that it is.
func private(dir string) (string, error) {
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if err := checkOwner(dir); err != nil {
		return "", err
	}
	// the cache directory may have been made with other permissions
	if err := os.Chmod(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

// checkOwner checks that dir is a directory of this user, not a link.
func checkOwner(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || int(stat.Uid) != os.Getuid() {
		return fmt.Errorf("%s: %w", dir, ErrForeign)
	}
	return nil
}

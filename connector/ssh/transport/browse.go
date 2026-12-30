// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pkg/sftp"
)

// ErrTooLarge tells that a file was only read in part.
var ErrTooLarge = errors.New("file too large")

// resolver is an SFTP client that knows the absolute path of a file.
type resolver interface {
	RealPath(name string) (string, error)
}

// *[sftpRealAdapter] implements [resolver]
var _ resolver = (*sftpRealAdapter)(nil)

// RealPath implements [resolver].
func (r *sftpRealAdapter) RealPath(name string) (string, error) { return r.client.RealPath(name) }

// *[sftpClientAdapter] implements [resolver]
var _ resolver = (*sftpClientAdapter)(nil)

// RealPath implements [resolver].
func (a *sftpClientAdapter) RealPath(name string) (string, error) {
	if r, ok := a.client.(resolver); ok {
		return watch(a.link, func() (string, error) { return r.RealPath(name) })
	}
	return "", errors.ErrUnsupported
}

// ReadFile reads a regular file of the host, up to limit bytes; if there is
// more it also returns [ErrTooLarge].
func (d *Deployer) ReadFile(name string, limit int) ([]byte, error) {
	info, err := d.sftp.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	f, err := d.sftp.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err == nil && len(content) > limit {
		return content[:limit], ErrTooLarge
	}
	return content, err
}

// ReadDir returns the names in a directory of the host.
func (d *Deployer) ReadDir(name string) ([]string, error) {
	l, ok := d.sftp.(lister)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	entries, err := l.ReadDir(name)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// RealPath returns the absolute path of name on the host, "." for where a
// login starts.
func (d *Deployer) RealPath(name string) (string, error) {
	if r, ok := d.sftp.(resolver); ok {
		return r.RealPath(name)
	}
	return "", errors.ErrUnsupported
}

// Alive fails if the connection is gone; a host that refuses is there.
func (d *Deployer) Alive() error {
	_, err := d.RealPath(".")
	_, refused := errors.AsType[*sftp.StatusError](err)
	if refused || errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}

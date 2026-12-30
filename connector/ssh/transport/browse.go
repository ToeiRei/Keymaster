// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// ErrTooLarge tells that a file was only read in part.
var ErrTooLarge = errors.New("file too large")

// listTimeout limits listing a directory, which a host could go on with.
const listTimeout = 5 * time.Second

// browser is an SFTP client that can look around on the host.
type browser interface {
	ReadDir(ctx context.Context, path string) ([]os.FileInfo, error)
	RealPath(path string) (string, error)
}

// *[sftpRealAdapter] implements [browser]
var _ browser = (*sftpRealAdapter)(nil)

// ReadDir implements [browser].
func (r *sftpRealAdapter) ReadDir(ctx context.Context, path string) ([]os.FileInfo, error) {
	return r.client.ReadDirContext(ctx, path)
}

// RealPath implements [browser].
func (r *sftpRealAdapter) RealPath(path string) (string, error) { return r.client.RealPath(path) }

func (d *Deployer) browser() (browser, *lifeline, error) {
	if a, ok := d.sftp.(*sftpClientAdapter); ok {
		if b, ok := a.client.(browser); ok {
			return b, a.link, nil
		}
	}
	return nil, nil, errors.ErrUnsupported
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
	b, link, err := d.browser()
	if err != nil {
		return nil, err
	}
	entries, err := watch(link, func() ([]os.FileInfo, error) {
		ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
		defer cancel()
		return b.ReadDir(ctx, name)
	})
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
	b, link, err := d.browser()
	if err != nil {
		return "", err
	}
	return watch(link, func() (string, error) { return b.RealPath(name) })
}

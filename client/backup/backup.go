// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package backup writes and reads Zstandard-compressed snapshots of a client
// and copies one database into another.
package backup

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/toeirei/keymaster/v2/client"
)

// FileName is the backup file for name, ".zst" appended if missing; an
// empty name gives a dated default.
func FileName(name string, now time.Time) string {
	if name == "" {
		return fmt.Sprintf("keymaster-backup-%s.json.zst", now.Format("2006-01-02"))
	}
	if strings.HasSuffix(name, ".zst") {
		return name
	}
	return name + ".zst"
}

// Audit is the audit part of ExportOptions: none unless on, then the entries
// of the last days (0: all) and at most most of the newest (0: all).
func Audit(on bool, days, most int, now time.Time) client.ExportOptions {
	if !on {
		return client.ExportOptions{}
	}
	var since time.Time
	if days > 0 {
		since = now.AddDate(0, 0, -days)
	}
	return client.ExportOptions{true, since, most}
}

// Write writes a compressed snapshot of c to w.
func Write(ctx context.Context, c client.Client, w io.Writer, opts client.ExportOptions) error {
	zw, err := zstd.NewWriter(w)
	if err != nil {
		return err
	}
	if err := c.ExportData(ctx, zw, opts); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

// Read restores a compressed snapshot from r into c, replacing its data, see
// [client.Client.ImportData].
func Read(ctx context.Context, c client.Client, r io.Reader) error {
	zr, err := Open(r)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	return c.ImportData(ctx, zr)
}

// Open returns the snapshot in the backup r, uncompressed.
func Open(r io.Reader) (io.ReadCloser, error) {
	zr, err := zstd.NewReader(r)
	if err != nil {
		return nil, err
	}
	return zr.IOReadCloser(), nil
}

// Copy exports src and restores it into dst: dst's keys, accounts, tags and
// rules are replaced, and its audit log if opts include it.
func Copy(ctx context.Context, src, dst client.Client, opts client.ExportOptions) error {
	var buf bytes.Buffer
	if err := src.ExportData(ctx, &buf, opts); err != nil {
		return fmt.Errorf("could not export the current database: %w", err)
	}
	if err := dst.ImportData(ctx, &buf); err != nil {
		return fmt.Errorf("could not import into the target database: %w", err)
	}
	return nil
}

// Save writes a backup to the file path, replacing it, readable by the
// owner only: it holds the system keys. Nothing is written if the backup
// fails.
func Save(ctx context.Context, c client.Client, path string, opts client.ExportOptions) error {
	var buf bytes.Buffer
	if err := Write(ctx, c, &buf, opts); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

// Load restores the backup in the file path, see [Read].
func Load(ctx context.Context, c client.Client, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return Read(ctx, c, f)
}

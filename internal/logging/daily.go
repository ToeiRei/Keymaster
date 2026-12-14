// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const archiveMarker = "Keymaster operational log archive v1"

// dailyWriter appends to a log file that starts afresh every day: earlier
// days are gzipped next to it and purged after the retention. Processes
// sharing the file coordinate through a lock file.
type dailyWriter struct {
	mu          sync.Mutex
	path        string
	lock        *os.File
	retention   int
	lastCleanup string
	now         func() time.Time
	// report shows a problem of a kind once; nil marks the kind as working.
	report func(kind string, err error)
}

// *[dailyWriter] implements [io.WriteCloser]
var _ io.WriteCloser = (*dailyWriter)(nil)

// newDailyWriter opens the log at path, rotating and purging as due. report
// shows the problems of rotating and purging, which never stop logging.
func newDailyWriter(path string, retention int, now func() time.Time, report func(kind string, err error)) (*dailyWriter, error) {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, notRegular(path, info.Mode())
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect log path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	lock, err := openRegular(path+".lock", os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, fmt.Errorf("open log lock: %w", err)
	}
	w := &dailyWriter{path: path, lock: lock, retention: retention, now: now, report: report}
	err = w.withLock(func() error {
		w.maintain()
		f, err := openRegular(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY)
		if err != nil {
			return err
		}
		return f.Close()
	})
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return w, nil
}

// withLock runs fn holding the lock file that coordinates the processes
// sharing the log.
func (w *dailyWriter) withLock(fn func() error) error {
	if err := lockFile(w.lock); err != nil {
		return fmt.Errorf("lock log file: %w", err)
	}
	unlocked := false
	defer func() {
		if !unlocked {
			// fn panicked
			_ = unlockFile(w.lock)
		}
	}()
	err := fn()
	unlocked = true
	if unlockErr := unlockFile(w.lock); unlockErr != nil {
		err = errors.Join(err, fmt.Errorf("unlock log file: %w", unlockErr))
	}
	return err
}

// Write appends p to the active log after rotating and purging as due. It
// opens and closes the file per record, so another process's rotation is
// seen at once; at Keymaster's volume of records that costs nothing.
func (w *dailyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var n int
	err := w.withLock(func() error {
		w.maintain()
		f, openErr := openRegular(w.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY)
		if openErr != nil {
			return openErr
		}
		var writeErr error
		n, writeErr = f.Write(p)
		return errors.Join(writeErr, f.Close())
	})
	return n, err
}

// Close releases the lock file.
func (w *dailyWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lock.Close()
}

// maintain rotates the active log if it is from an earlier day and purges
// expired archives once a day, reporting problems instead of returning them.
func (w *dailyWriter) maintain() {
	now := w.now()
	w.report("rotate log", w.rotate(now))
	today := now.Format(time.DateOnly)
	if w.retention > 0 && w.lastCleanup != today {
		err := w.purge(now)
		w.report("purge logs", err)
		if err == nil {
			w.lastCleanup = today
		}
	}
}

// archivePath is the archive of date, e.g. keymaster-2026-01-09.log.gz.
func (w *dailyWriter) archivePath(date string) string {
	ext := filepath.Ext(w.path)
	return strings.TrimSuffix(w.path, ext) + "-" + date + ext + ".gz"
}

// rotate archives the active log if it was last written before today.
func (w *dailyWriter) rotate(now time.Time) error {
	info, err := os.Lstat(w.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("active log is not a regular file: %s", w.path)
	}
	date := info.ModTime().In(now.Location()).Format(time.DateOnly)
	if info.Size() == 0 || date >= now.Format(time.DateOnly) {
		return nil
	}
	archive := w.archivePath(date)
	if _, err := os.Lstat(archive); err == nil {
		return finishExistingArchive(w.path, archive)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return compressArchive(w.path, archive)
}

// compressArchive publishes a complete archive without overwriting an existing file.
func compressArchive(active, archive string) error {
	src, err := os.Open(active)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(archive), ".keymaster-log-*.tmp")
	if err != nil {
		return errors.Join(err, src.Close())
	}
	// the source is closed before publishing: Windows cannot remove an open file
	err = errors.Join(compressTo(tmp, src), src.Close())
	if err == nil {
		err = publishArchive(tmp.Name(), active, archive)
	}
	if removeErr := os.Remove(tmp.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		err = errors.Join(err, removeErr)
	}
	return err
}

// compressTo writes src gzipped and marked as a Keymaster archive to tmp,
// syncs and closes it.
func compressTo(tmp *os.File, src io.Reader) error {
	gz := gzip.NewWriter(tmp)
	gz.Comment = archiveMarker
	_, copyErr := io.Copy(gz, src)
	return errors.Join(copyErr, gz.Close(), tmp.Sync(), tmp.Close())
}

// linkFile is os.Link; tests replace it to act as a file system without
// hard links.
var linkFile = os.Link

// publishArchive puts the finished tmp in place as archive, never over an
// existing file, and removes the active log. A hard link publishes it
// atomically; where the file system has none (FAT, some network shares) it
// is renamed instead, which is safe as long as no archive exists: the log
// lock keeps other Keymaster processes out meanwhile.
func publishArchive(tmp, active, archive string) error {
	err := linkFile(tmp, archive)
	if errors.Is(err, os.ErrExist) {
		return finishExistingArchive(active, archive)
	}
	if err != nil {
		if _, statErr := os.Lstat(archive); !errors.Is(statErr, os.ErrNotExist) {
			return err
		}
		if renameErr := os.Rename(tmp, archive); renameErr != nil {
			return errors.Join(err, renameErr)
		}
	}
	return os.Remove(active)
}

// finishExistingArchive recovers when a complete archive was published before a crash.
func finishExistingArchive(active, archive string) error {
	info, err := os.Lstat(archive)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("archive already exists: %s", archive)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("archive already exists: %s", archive)
	}
	defer func() { _ = gz.Close() }()
	if gz.Comment != archiveMarker {
		return fmt.Errorf("archive already exists: %s", archive)
	}
	archivedHash := sha256.New()
	if _, err := io.Copy(archivedHash, gz); err != nil {
		return fmt.Errorf("read existing archive: %w", err)
	}
	src, err := os.Open(active)
	if err != nil {
		return err
	}
	activeHash := sha256.New()
	_, copyErr := io.Copy(activeHash, src)
	if err := errors.Join(copyErr, src.Close()); err != nil {
		return err
	}
	if !bytes.Equal(archivedHash.Sum(nil), activeHash.Sum(nil)) {
		return fmt.Errorf("archive already exists with different content: %s", archive)
	}
	return os.Remove(active)
}

// purge removes Keymaster's archives older than the retention; files it did
// not write stay.
func (w *dailyWriter) purge(now time.Time) error {
	entries, err := os.ReadDir(filepath.Dir(w.path))
	if err != nil {
		return err
	}
	ext := filepath.Ext(w.path)
	prefix := strings.TrimSuffix(filepath.Base(w.path), ext) + "-"
	suffix := ext + ".gz"
	cutoff := now.AddDate(0, 0, -w.retention).Format(time.DateOnly)
	var result error
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		date := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
		if _, err := time.Parse(time.DateOnly, date); err != nil || date >= cutoff {
			continue
		}
		path := filepath.Join(filepath.Dir(w.path), name)
		owned, err := isOwnedArchive(path)
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		if owned {
			result = errors.Join(result, os.Remove(path))
		}
	}
	return result
}

// isOwnedArchive reports whether path is an archive Keymaster wrote.
func isOwnedArchive(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, f.Close()
	}
	owned := gz.Comment == archiveMarker
	return owned, errors.Join(gz.Close(), f.Close())
}

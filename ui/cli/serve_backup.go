// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/server"
)

const (
	defaultBackupEvery = 24 * time.Hour
	defaultBackupKeep  = 7
	// backupStamp is the time in the name of a file, in UTC.
	backupStamp = "20060102T150405Z"
)

// scheduledBackup are the names of files the schedule made, and may delete.
var scheduledBackup = regexp.MustCompile(`^keymaster-auto-(\d{8}T\d{6}Z)\.json\.zst$`)

// backupFolder is where the server puts backups, by itself and before a
// restore. A nil one is none.
type backupFolder struct {
	dir   string
	every time.Duration
	keep  int

	mu         sync.Mutex
	last, next time.Time
	failed     bool
}

// newBackupFolder checks the settings; nil if there are to be no backups.
func newBackupFolder(s config.ConfigBackup) (*backupFolder, error) {
	if s.Dir == "" {
		return nil, nil
	}
	b := &backupFolder{dir: s.Dir, every: defaultBackupEvery, keep: cmp.Or(s.Keep, defaultBackupKeep)}
	if s.Every != "" {
		var err error
		if b.every, err = time.ParseDuration(s.Every); err != nil || b.every < time.Minute {
			return nil, fmt.Errorf("server.backup.every is %q: use a time such as 24h, at least 1m", s.Every)
		}
	}
	if b.keep < 1 {
		return nil, errors.New("server.backup.keep: keep at least 1")
	}
	return b, nil
}

// scheduled lists the files the schedule made, oldest first.
func (b *backupFolder) scheduled() ([]string, error) {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && scheduledBackup.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

// save writes a backup of s that appears in the folder only when it is
// complete, readable by the owner only: it holds the system keys.
func (b *backupFolder) save(ctx context.Context, s api.Service, prefix string, audit bool) (name string, err error) {
	var content bytes.Buffer
	if err := backup.Write(ctx, s, &content, api.ExportOptions{Audit: audit}); err != nil {
		return "", err
	}
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return "", err
	}
	// CreateTemp makes files for the owner only
	f, err := os.CreateTemp(b.dir, ".keymaster-*.tmp")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	_, err = content.WriteTo(f)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", err
	}
	name = prefix + time.Now().UTC().Format(backupStamp) + ".json.zst"
	return name, os.Rename(f.Name(), filepath.Join(b.dir, name))
}

// run makes the backup that is due and deletes the oldest beyond keep.
func (b *backupFolder) run(ctx context.Context, s api.Service) error {
	made, err := b.save(ctx, s, "keymaster-auto-", false)
	if err != nil {
		return err
	}
	names, err := b.scheduled()
	if err != nil {
		return err
	}
	// files from the future go first: the clock was ahead when they were made
	if i := slices.Index(names, made); i >= 0 {
		names = slices.Concat(names[i+1:], names[:i])
	}
	for _, name := range names[:max(0, len(names)-(b.keep-1))] {
		err = errors.Join(err, os.Remove(filepath.Join(b.dir, name)))
	}
	return err
}

// start makes backups of s until stop is called, which waits for a running
// one. After a restart it goes on where it was.
func (b *backupFolder) start(s api.Service) (stop func()) {
	if b == nil {
		return func() {}
	}
	b.mu.Lock()
	now := time.Now()
	b.next = now
	if names, err := b.scheduled(); err == nil && len(names) > 0 {
		at, _ := time.Parse(backupStamp, scheduledBackup.FindStringSubmatch(names[len(names)-1])[1])
		b.last, b.next = at, at.Add(b.every)
		if b.next.Before(now) || at.After(now) {
			b.next = now
		}
	}
	b.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			b.mu.Lock()
			wait := time.Until(b.next)
			b.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			err := b.run(ctx, s)
			if ctx.Err() != nil {
				return
			}
			b.mu.Lock()
			now := time.Now()
			b.failed = err != nil
			if err != nil {
				b.next = now.Add(min(b.every, time.Hour))
				slog.Error("scheduled backup failed", "error_category", errcat.Of(err))
			} else {
				b.last, b.next = now, now.Add(b.every)
				slog.Info("scheduled backup made")
			}
			b.mu.Unlock()
		}
	}()
	return func() { cancel(); <-ended }
}

func (b *backupFolder) schedule() server.BackupSchedule {
	b.mu.Lock()
	defer b.mu.Unlock()
	return server.BackupSchedule{Folder: b.dir, Last: b.last, Next: b.next, Failed: b.failed}
}

// adminBackups are the backups of the admin UI.
func (f *front) adminBackups() server.Backups {
	b := server.Backups{Write: backup.Write, Read: backup.Read, Inspect: func(r io.Reader) (api.BackupInfo, error) {
		snapshot, err := backup.Open(r)
		if err != nil {
			return api.BackupInfo{}, err
		}
		defer func() { _ = snapshot.Close() }()
		return core.InspectBackup(snapshot)
	}}
	if f.backups != nil {
		b.Schedule = f.backups.schedule
		b.Save = func(ctx context.Context, s api.Service, audit bool) (string, error) {
			return f.backups.save(ctx, s, "keymaster-before-restore-", audit)
		}
	}
	return b
}

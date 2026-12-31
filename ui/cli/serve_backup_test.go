// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
)

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return list
}

func TestScheduledBackupsKeepTheLastAndNothingElseIsDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	others := []string{"keymaster-before-restore-19990101T000000Z.json.zst", "keymaster-auto-mine.json.zst", "keymaster-backup-1999-01-01.json.zst"}
	for _, name := range others {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		var broken atomic.Bool
		c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{ExportData: func(_ context.Context, w io.Writer, _ client.ExportOptions) error {
			if broken.Load() {
				return errors.New("no")
			}
			_, err := w.Write([]byte("{}"))
			return err
		}}))
		b, err := newBackupFolder(config.ConfigBackup{Dir: dir, Every: "6h", Keep: 2})
		if err != nil {
			t.Fatal(err)
		}
		stop := b.start(c)
		time.Sleep(13 * time.Hour)
		synctest.Wait()
		stop()
		want := []string{"keymaster-auto-20000101T060000Z.json.zst", "keymaster-auto-20000101T120000Z.json.zst"}
		if made, err := b.scheduled(); err != nil || !slices.Equal(made, want) {
			t.Errorf("made %v, %v", made, err)
		}
		if all := names(t, dir); len(all) != len(others)+2 {
			t.Errorf("the folder has %v", all)
		}

		// a restart does not make another one before it is due
		b, _ = newBackupFolder(config.ConfigBackup{Dir: dir, Every: "6h", Keep: 2})
		stop = b.start(c)
		defer func() { stop() }()
		time.Sleep(4 * time.Hour)
		synctest.Wait()
		if made, _ := b.scheduled(); !slices.Equal(made, want) {
			t.Errorf("after a restart: %v", made)
		}
		broken.Store(true)
		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if s := b.schedule(); !s.Failed || len(names(t, dir)) != len(others)+2 {
			t.Errorf("after a failure: %+v, %v", s, names(t, dir))
		}
		broken.Store(false)
		time.Sleep(time.Hour)
		synctest.Wait()
		if s := b.schedule(); s.Failed || time.Since(s.Last) > time.Minute {
			t.Errorf("after the next try: %+v", s)
		}
	})
}

func TestBackupsOfAClockThatWasAheadGoFirst(t *testing.T) {
	dir := t.TempDir()
	for _, day := range []string{"01", "02", "03"} {
		if err := os.WriteFile(filepath.Join(dir, "keymaster-auto-299901"+day+"T000000Z.json.zst"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := newBackupFolder(config.ConfigBackup{Dir: dir, Keep: 3})
	if err != nil {
		t.Fatal(err)
	}
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{ExportData: func(context.Context, io.Writer, client.ExportOptions) error { return nil }}))
	synctest.Test(t, func(t *testing.T) {
		for _, want := range [][]string{
			{"20000101", "29990102", "29990103"},
			{"20000101", "20000102", "29990103"},
			{"20000101", "20000102", "20000103"},
			{"20000102", "20000103", "20000104"},
		} {
			if err := b.run(t.Context(), c); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, name := range names(t, dir) {
				got = append(got, name[len("keymaster-auto-"):][:8])
			}
			if !slices.Equal(got, want) {
				t.Errorf("the folder has %v, want %v", got, want)
			}
			time.Sleep(24 * time.Hour)
		}
	})
}

func TestAScheduledBackupCanBeRestored(t *testing.T) {
	c, err := core.OpenMemory("test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(context.Background()) }()
	b, err := newBackupFolder(config.ConfigBackup{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreatePublicKey(t.Context(), "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl", "alice", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := b.run(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	made, _ := b.scheduled()
	file := filepath.Join(b.dir, made[0])
	raw, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	info, err := (&front{}).adminBackups().Inspect(raw)
	_ = raw.Close()
	if err != nil || info.PublicKeys != 1 || info.Audit {
		t.Errorf("it has %+v, %v", info, err)
	}
	if err := backup.Load(t.Context(), c, file); err != nil {
		t.Error(err)
	}

	// before a restore that replaces the audit log, it is saved as well
	backups := (&front{backups: b}).adminBackups()
	for _, audit := range []bool{false, true} {
		name, err := backups.Save(t.Context(), c, audit)
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(b.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info, err := backups.Inspect(bytes.NewReader(content)); err != nil || info.Audit != audit {
			t.Errorf("audit %v: it has %+v, %v", audit, info, err)
		}
	}
}

func TestBackupSettingsAreChecked(t *testing.T) {
	for _, s := range []config.ConfigBackup{{Dir: "x", Every: "daily"}, {Dir: "x", Every: "1s"}, {Dir: "x", Keep: -1}} {
		if _, err := newBackupFolder(s); err == nil {
			t.Errorf("%+v is taken", s)
		}
	}
	if b, err := newBackupFolder(config.ConfigBackup{}); b != nil || err != nil {
		t.Errorf("without a folder: %v, %v", b, err)
	}
}

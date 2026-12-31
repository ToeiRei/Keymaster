// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package database

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// fake exports a fixed snapshot and records what was imported; block
// holds exports until their context ends.
type fake struct {
	imported string
	block    bool
}

func (f *fake) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:   func(context.Context) ([]client.Account, error) { return make([]client.Account, 3), nil },
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) { return make([]client.PublicKey, 2), nil },
		ListRules:      func(context.Context, bool) ([]client.Rule, error) { return nil, nil },
		ListTags:       func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListAuditLogs: func(context.Context, client.AuditLogId, int) ([]client.AuditLog, error) {
			return make([]client.AuditLog, 7), nil
		},
		ExportData: func(ctx context.Context, w io.Writer, _ client.ExportOptions) error {
			if f.block {
				<-ctx.Done()
				return ctx.Err()
			}
			_, err := io.WriteString(w, "snapshot")
			return err
		},
		ImportData: func(_ context.Context, r io.Reader) error {
			b, err := io.ReadAll(r)
			f.imported = string(b)
			return err
		},
	}))
}

func TestBackupThenRestore(t *testing.T) {
	f := &fake{}
	p := New(f.client(), nil)
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	if kittest.Shown(w, TypeID) {
		t.Fatal("migration offered without a migrate function")
	}
	path := filepath.Join(t.TempDir(), "b")
	kittest.Type(t, w, PathID, path)
	kittest.Click(t, w, StartID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Backup written") })
	if _, err := os.Stat(path + ".zst"); err != nil {
		t.Fatal(err)
	}

	// a second backup asks before overwriting
	w.DialogDismiss()
	w.TestRender(nil)
	kittest.Click(t, w, StartID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Backup written") })

	w.DialogDismiss()
	w.TestRender(nil)
	kittest.Click(t, w, ActionID+"_"+ActionRestore)
	w.TestRender(nil)
	if p.action != ActionRestore || !strings.Contains(kittest.Texts(w), "replaces your data") {
		t.Fatalf("no warning before restoring:\n%s", kittest.Texts(w))
	}
	p.path = path + ".zst"
	w.TestRender(nil)
	kittest.Click(t, w, StartID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.YesID) })
	if f.imported != "" {
		t.Fatal("restored without asking")
	}
	kittest.Click(t, w, kit.YesID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Restore completed.") })
	if f.imported != "snapshot" {
		t.Fatalf("imported %q", f.imported)
	}
}

func TestBackupCancels(t *testing.T) {
	f := &fake{block: true}
	p := New(f.client(), nil)
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	p.path = filepath.Join(t.TempDir(), "b")
	kittest.Click(t, w, StartID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.BusyCancelID) })
	kittest.Click(t, w, kit.BusyCancelID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "cancelled") })
	if _, err := os.Stat(p.path + ".zst"); err == nil {
		t.Fatal("a cancelled backup left a file")
	}
}

func TestMigrateCopiesTheAuditLog(t *testing.T) {
	var got []string
	var audit bool
	cl := (&fake{}).client()
	migrate := func(_ context.Context, source client.Client, dbType, dsn string, opts client.ExportOptions) error {
		if source != cl {
			t.Error("copies another database than that of the page")
		}
		got, audit = []string{dbType, dsn}, opts.Audit
		return nil
	}
	p := New(cl, migrate)
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	p.action = ActionMigrate
	p.changed(ActionMigrate)
	w.TestRender(nil)
	kittest.Click(t, w, StartID)
	if !strings.Contains(kittest.Texts(w), "Enter the DSN") {
		t.Fatal("no DSN accepted")
	}
	w.DialogDismiss()
	w.TestRender(nil)
	kittest.Type(t, w, DSNID, "postgres://x/db")
	kittest.Click(t, w, StartID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) })
	if !strings.Contains(kittest.Texts(w), "audit log") {
		t.Fatal("the confirmation does not mention the audit log")
	}
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Migration completed") })
	if len(got) != 2 || got[0] != "postgres" || got[1] != "postgres://x/db" || !audit {
		t.Fatalf("migrated to %v, audit %v", got, audit)
	}
}

func TestRelativePathsStartAtHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got, want := inHome("b.zst"), filepath.Join(home, "b.zst"); got != want {
		t.Fatalf("inHome = %q, want %q", got, want)
	}
	abs := filepath.Join(t.TempDir(), "b.zst")
	if got := inHome(abs); got != abs {
		t.Fatalf("absolute path changed to %q", got)
	}
}

func TestCountsTheDatabase(t *testing.T) {
	p := New((&fake{}).client(), nil)
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return p.counts != nil })
	if c := *p.counts; c.err != nil || c.accounts != 3 || c.keys != 2 || c.audit != 7 || c.more {
		t.Fatalf("counted %+v", c)
	}
	if s := kittest.Texts(w); !strings.Contains(s, "In this database") || !strings.Contains(s, "7") {
		t.Fatalf("counts not shown:\n%s", s)
	}
}

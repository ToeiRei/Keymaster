// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package database

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake keeps what was exported, imported and migrated.
type fake struct {
	exported client.ExportOptions
	imported string
	migrated []string
	opts     client.ExportOptions
}

func (f *fake) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ExportData: func(_ context.Context, w io.Writer, opts client.ExportOptions) error {
			f.exported = opts
			_, err := io.WriteString(w, `{"version":3}`)
			return err
		},
		ImportData: func(_ context.Context, r io.Reader) error {
			data, err := io.ReadAll(r)
			f.imported = string(data)
			return err
		},
	}))
}

func (f *fake) migrate(_ context.Context, _ client.Client, dbType, dsn string, opts client.ExportOptions) error {
	f.migrated, f.opts = []string{dbType, dsn}, opts
	return nil
}

func start(t *testing.T, f *fake) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	h := kittest.New(t, layout.NewRouter(New(f.client(), f.migrate)))
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
	h.Settle()
	return h
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

// await waits for the message at the end of a run, before which its results must
// not be read.
func await(h *kittest.Harness, text string) {
	h.T.Helper()
	h.Await(func() bool { return strings.Contains(screen(h), text) })
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}

func TestBackupWritesCompressedFile(t *testing.T) {
	f := &fake{}
	h := start(t, f)
	path := filepath.Join(t.TempDir(), "b.json")
	h.Press("tab") // path
	h.Type(path)
	h.Press("tab") // include the audit log
	h.Press("space")
	h.Press("tab")
	h.Type("30") // days
	h.Press("ctrl+s")
	await(h, "Backup written to")
	if !f.exported.Audit || f.exported.AuditSince.IsZero() || f.exported.AuditMax != 0 {
		t.Fatalf("export options %+v", f.exported)
	}
	data, err := os.ReadFile(path + ".zst")
	if err != nil {
		t.Fatal(err)
	}
	var f2 fake
	if err := backup.Read(context.Background(), f2.client(), bytes.NewReader(data)); err != nil || f2.imported != `{"version":3}` {
		t.Fatalf("backup does not read back: %q %v", f2.imported, err)
	}

	h.Press("enter") // close the message
	h.Press("ctrl+s")
	if s := screen(h); !strings.Contains(s, "exists. Overwrite it?") {
		t.Fatalf("an existing file should be asked about:\n%s", s)
	}
}

func TestRestoreAsksFirst(t *testing.T) {
	f := &fake{}
	path := filepath.Join(t.TempDir(), "b.json.zst")
	var buf bytes.Buffer
	if err := backup.Write(context.Background(), (&fake{}).client(), &buf, client.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	h := start(t, f)
	h.Press("right") // restore
	h.Press("tab")
	h.Type(path)
	if s := screen(h); strings.Contains(s, "Include the audit log") {
		t.Fatalf("restore has no audit options:\n%s", s)
	}
	h.Press("ctrl+s")
	if s := screen(h); !strings.Contains(s, "Wipe all keys, accounts, tags and rules") {
		t.Fatalf("a restore should ask:\n%s", s)
	}
	h.Press("esc") // cancel
	h.Settle()
	if f.imported != "" {
		t.Fatalf("a cancelled restore imported %q", f.imported)
	}
	h.Press("ctrl+s")
	h.Press("right")
	h.Press("enter")
	await(h, "Restore completed")
	if f.imported != `{"version":3}` {
		t.Fatalf("imported %q", f.imported)
	}
}

func TestMigrateNeedsDSN(t *testing.T) {
	f := &fake{}
	h := start(t, f)
	press(h, "right", 2) // migrate
	if s := screen(h); !strings.Contains(s, "Target DSN") || strings.Contains(s, "Backup file") {
		t.Fatalf("migrate shows target fields only:\n%s", s)
	}
	h.Press("ctrl+s")
	if s := screen(h); !strings.Contains(s, "Enter the DSN") {
		t.Fatalf("missing DSN not reported:\n%s", s)
	}
	h.Press("enter")
	press(h, "tab", 2) // type, dsn
	h.Type("host=db user=km")
	h.Press("ctrl+s")
	h.Press("right")
	h.Press("enter") // migrate
	await(h, "Migration completed")
	if len(f.migrated) != 2 || f.migrated[0] != "postgres" || f.migrated[1] != "host=db user=km" || !f.opts.Audit {
		t.Fatalf("migrated %v opts %+v", f.migrated, f.opts)
	}
}

func TestEscIsLeftToTheMenu(t *testing.T) {
	h := start(t, &fake{})
	press(h, "right", 2) // migrate
	press(h, "tab", 2)   // type, dsn
	h.Type("host=db")
	h.Press("esc")
	if s := screen(h); strings.Contains(s, "Discard") || !strings.Contains(s, "host=db") {
		t.Fatalf("esc should neither ask nor reset; the menu takes it:\n%s", s)
	}
}

func TestFinishedRunIsNoUnsavedChange(t *testing.T) {
	f := &fake{}
	i18n.SetLang("en")
	page := New(f.client(), f.migrate)
	h := kittest.New(t, layout.NewRouter(page))
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
	h.Settle()
	h.Press("tab")
	h.Type(filepath.Join(t.TempDir(), "b"))
	h.Press("ctrl+s")
	await(h, "Backup written to")
	if page.Unsaved() {
		t.Fatal("a finished backup should not count as unsaved")
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{
		"~/b.zst": filepath.Join(home, "b.zst"),
		"~":       home,
		"~x/b":    "~x/b",
		"b.zst":   "b.zst",
	} {
		if got := expand(in); got != want {
			t.Errorf("expand(%q) = %q, want %q", in, got, want)
		}
	}
}

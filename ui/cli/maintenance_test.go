// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/client/mock"
)

func TestBackupFileName(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "keymaster-backup-2026-01-02.json.zst"},
		{[]string{"b.json"}, "b.json.zst"},
		{[]string{"b.json.zst"}, "b.json.zst"},
	} {
		if got := backupFileName(tc.args, now); got != tc.want {
			t.Errorf("backupFileName(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestBackupRoundTripCompressed(t *testing.T) {
	var imported string
	var importedFull bool
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ExportData: func(ctx context.Context, w io.Writer) error {
			_, err := w.Write([]byte(`{"version":1}`))
			return err
		},
		ImportData: func(ctx context.Context, r io.Reader, full bool) error {
			data, err := io.ReadAll(r)
			imported, importedFull = string(data), full
			return err
		},
	}))

	var buf bytes.Buffer
	if err := writeBackup(context.Background(), c, &buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte{0x28, 0xb5, 0x2f, 0xfd}) {
		t.Fatal("backup should start with the zstd magic number")
	}
	if err := readBackup(context.Background(), c, &buf, true); err != nil {
		t.Fatal(err)
	}
	if imported != `{"version":1}` || !importedFull {
		t.Fatalf("imported=%q full=%v", imported, importedFull)
	}
}

func TestRotateAccountKey(t *testing.T) {
	account := client.Account{Id: 7, Username: "root", Host: "a.example"}
	var rotated client.AccountId
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		RotateAccountKey: func(ctx context.Context, _ client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) error {
			rotated = id
			return nil
		},
	}))
	var out bytes.Buffer
	if err := rotateAccountKey(context.Background(), c, strings.NewReader(""), &out, account); err != nil {
		t.Fatal(err)
	}
	if rotated != 7 || !strings.Contains(out.String(), "key rotated") {
		t.Fatalf("rotated=%d out=%q", rotated, out.String())
	}

	failing := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		RotateAccountKey: func(context.Context, client.UserRequester, chan<- client.ProgressAccount, client.AccountId) error {
			return errors.New("boom")
		},
	}))
	if err := rotateAccountKey(context.Background(), failing, strings.NewReader(""), &out, account); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom, got %v", err)
	}
}

func TestMaintenanceCommands(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"rotate-key", "backup", "restore", "migrate", "db-maintain"} {
		c := findSubcommand(root, name)
		if c == nil || !isClientOnly(c) {
			t.Errorf("%s should exist and be client-only", name)
		}
	}
	if findSubcommand(root, "rotate-key").Flags().Lookup("all") == nil {
		t.Error("rotate-key needs --all")
	}
	if rc := findSubcommand(root, "restore"); rc.Flags().Lookup("full") == nil || rc.Flags().Lookup("yes") == nil {
		t.Error("restore needs --full and --yes")
	}
	if mc := findSubcommand(root, "migrate"); mc.Flags().Lookup("type") == nil || mc.Flags().Lookup("dsn") == nil {
		t.Error("migrate needs --type and --dsn")
	}
}

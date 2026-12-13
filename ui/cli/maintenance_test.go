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

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/client/mock"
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
		ExportData: func(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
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
	if err := backup.Write(context.Background(), c, &buf, client.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte{0x28, 0xb5, 0x2f, 0xfd}) {
		t.Fatal("backup should start with the zstd magic number")
	}
	if err := backup.Read(context.Background(), c, &buf, true); err != nil {
		t.Fatal(err)
	}
	if imported != `{"version":1}` || !importedFull {
		t.Fatalf("imported=%q full=%v", imported, importedFull)
	}
}

func TestRotateAccountKey(t *testing.T) {
	account := client.Account{Id: 7, Username: "root", Host: "a.example"}
	var rotated client.AccountId
	var rotatedType string
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		RotateAccountKey: func(ctx context.Context, _ client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
			rotated, rotatedType = id, keyType
			return nil
		},
	}))
	var out bytes.Buffer
	if err := rotateAccountKey(context.Background(), c, strings.NewReader(""), &out, account, "ecdsa-p384"); err != nil {
		t.Fatal(err)
	}
	if rotated != 7 || rotatedType != "ecdsa-p384" || !strings.Contains(out.String(), "key rotated") {
		t.Fatalf("rotated=%d type=%q out=%q", rotated, rotatedType, out.String())
	}

	failing := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		RotateAccountKey: func(context.Context, client.UserRequester, chan<- client.ProgressAccount, client.AccountId, string) error {
			return errors.New("boom")
		},
	}))
	if err := rotateAccountKey(context.Background(), failing, strings.NewReader(""), &out, account, ""); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom, got %v", err)
	}
}

func TestMaintenanceCommands(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"rotate-key", "backup", "restore", "migrate", "db-maintain"} {
		c := findSubcommand(root, name)
		if c == nil {
			t.Errorf("%s should exist", name)
		}
	}
	if findSubcommand(root, "rotate-key").Flags().Lookup("all") == nil {
		t.Error("rotate-key needs --all")
	}
	if findSubcommand(root, "rotate-key").Flags().Lookup("type") == nil {
		t.Error("rotate-key needs --type")
	}
	if rc := findSubcommand(root, "restore"); rc.Flags().Lookup("full") == nil || rc.Flags().Lookup("yes") == nil {
		t.Error("restore needs --full and --yes")
	}
	if mc := findSubcommand(root, "migrate"); mc.Flags().Lookup("type") == nil || mc.Flags().Lookup("dsn") == nil {
		t.Error("migrate needs --type and --dsn")
	}
}

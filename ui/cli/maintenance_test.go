// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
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
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ExportData: func(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
			_, err := w.Write([]byte(`{"version":1}`))
			return err
		},
		ImportData: func(ctx context.Context, r io.Reader) error {
			data, err := io.ReadAll(r)
			imported = string(data)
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
	if err := backup.Read(context.Background(), c, &buf); err != nil {
		t.Fatal(err)
	}
	if imported != `{"version":1}` {
		t.Fatalf("imported=%q", imported)
	}
}

func TestRestoreAsksAndACancelFails(t *testing.T) {
	r := newCLIRunner(t)
	r.ok(args("account create --username root --hostname web1 --connector mock --secret succeed=true"), "ID: 1")
	file := filepath.Join(t.TempDir(), "b.zst")
	r.ok([]string{"backup", file}, "Backup written")
	r.ok(args("account create --username root --hostname web2 --connector mock --secret succeed=true"), "ID: 2")

	r.in = strings.NewReader("no\n")
	if out, err := r.run("restore", file); err == nil || !strings.Contains(out, "audit log") {
		t.Fatalf("a cancelled restore should ask and fail: %v\n%s", err, out)
	}
	r.ok(args("account list"), "web2")

	r.in = strings.NewReader("yes\n")
	r.ok([]string{"restore", file}, "Restore completed.")
	if out := r.ok(args("account list"), "web1"); strings.Contains(out, "web2") {
		t.Fatalf("restore should replace the accounts:\n%s", out)
	}

	r.in = nil
	r.ok([]string{"restore", file, "--yes"}, "Restore completed.")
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

// The host test asks through the terminal and prints what it found.
func TestProbeAccount(t *testing.T) {
	account := client.Account{Id: 7, Username: "root", Host: "router.lan"}
	var asked string
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ProbeAccount: func(_ context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) ([]client.HostInfo, error) {
			if requester.RequestChoice(i18n.RawText("run?"), []fmt.Stringer{i18n.RawText("Run")}) != 0 {
				return nil, errors.New("cancelled")
			}
			asked = fmt.Sprint(id)
			progress <- client.ProgressAccount{Progress: 0.5, Status: i18n.RawText("testing ed25519 keys")}
			return []client.HostInfo{{Label: i18n.RawText("Key types refused"), Value: i18n.RawText("mldsa44-ed25519")}}, nil
		},
	}))
	var out bytes.Buffer
	if err := probeAccount(context.Background(), c, strings.NewReader("1\n"), &out, account); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if asked != "7" || !strings.Contains(out.String(), "testing ed25519 keys") || !strings.Contains(out.String(), "Key types refused:  mldsa44-ed25519") {
		t.Fatalf("asked %q, output:\n%s", asked, out.String())
	}
	out.Reset()
	if err := probeAccount(context.Background(), c, strings.NewReader(""), &out, account); err == nil {
		t.Fatalf("no answer must cancel the test:\n%s", out.String())
	}
}

func TestMaintenanceCommands(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"rotate-key", "probe", "backup", "restore", "migrate", "db-maintain"} {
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
	if findSubcommand(root, "restore").Flags().Lookup("yes") == nil {
		t.Error("restore needs --yes")
	}
	if mc := findSubcommand(root, "migrate"); mc.Flags().Lookup("type") == nil || mc.Flags().Lookup("dsn") == nil {
		t.Error("migrate needs --type and --dsn")
	}
}

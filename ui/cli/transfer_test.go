// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/urfave/cli/v3"
)

func TestExportTransferKey(t *testing.T) {
	account := client.Account{Id: 7, Username: "root", Host: "host.example"}
	for _, tc := range []struct {
		name string
		file bool
		fail bool
	}{
		{name: "stdout"},
		{name: "file", file: true},
		{name: "failed file", file: true, fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
				CreateAccountTransfer: func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error {
					if id != account.Id {
						t.Fatalf("unexpected account %d", id)
					}
					if ttl != 2*time.Hour {
						t.Fatalf("ttl = %v, want 2h", ttl)
					}
					if _, err := w.Write([]byte("secret-transfer-material")); err != nil {
						return err
					}
					if tc.fail {
						return errors.New("failed")
					}
					return nil
				},
			}))
			path := ""
			if tc.file {
				path = filepath.Join(t.TempDir(), "key")
			}
			var output, status bytes.Buffer
			err := exportTransferKey(context.Background(), c, strings.NewReader(""), &output, &status, account, 2*time.Hour, path)
			if (err != nil) != tc.fail {
				t.Fatalf("error = %v", err)
			}
			if strings.Contains(status.String(), "secret-transfer-material") {
				t.Fatal("status must not contain the key")
			}
			if tc.file && tc.fail {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("failed transfer left key file: %v", err)
				}
			} else if tc.file {
				data, err := os.ReadFile(path)
				if err != nil || string(data) != "secret-transfer-material" || output.Len() != 0 {
					t.Fatalf("file output invalid: %v", err)
				}
			} else if output.String() != "secret-transfer-material" {
				t.Fatalf("stdout = %q", output.String())
			}
		})
	}
}

func TestTransferCommandUsesClient(t *testing.T) {
	create := findSubcommand(newTestApp(t), "transfer", "create")
	if create == nil {
		t.Fatal("transfer create must be registered")
	}
	i := slices.IndexFunc(create.Flags, func(f cli.Flag) bool { return f.Names()[0] == "ttl" })
	if i < 0 || create.Flags[i].(*cli.DurationFlag).Value != client.DefaultTransferTTL {
		t.Fatalf("--ttl must default to %v", client.DefaultTransferTTL)
	}
}

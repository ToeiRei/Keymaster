// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package backup

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

func TestSaveAndLoad(t *testing.T) {
	ctx := context.Background()
	var restored string
	cl := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ExportData: func(_ context.Context, w io.Writer, _ client.ExportOptions) error {
			_, err := io.WriteString(w, `{"snapshot":1}`)
			return err
		},
		ImportData: func(_ context.Context, r io.Reader) error {
			b, err := io.ReadAll(r)
			restored = string(b)
			return err
		},
	}))
	path := filepath.Join(t.TempDir(), "b.json.zst")
	if err := Save(ctx, cl, path, client.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := Load(ctx, cl, path); err != nil {
		t.Fatal(err)
	}
	if restored != `{"snapshot":1}` {
		t.Fatalf("restored %q", restored)
	}
	if err := Load(ctx, cl, filepath.Join(t.TempDir(), "missing.zst")); err == nil {
		t.Fatal("loaded a missing file")
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package keyfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	if err := Write(path, []byte("secret")); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("other")); err == nil {
		t.Fatal("overwrote an existing file")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "secret" {
		t.Fatalf("file holds %q, %v", got, err)
	}
}

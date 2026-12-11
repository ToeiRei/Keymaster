// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
)

func TestTransferKeyCopyShortcut(t *testing.T) {
	original := writeTransferClipboard
	t.Cleanup(func() { writeTransferClipboard = original })
	var copied string
	writeTransferClipboard = func(text string) error {
		copied = text
		return nil
	}
	f := newTransferKeyForm(client.Account{Username: "root", Host: "example"}, []byte("private key"), nil)
	f.Init()
	f.Focus(nil)
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if copied != "private key" {
		t.Fatal("c must copy the private key")
	}
}

func TestSaveTransferKeyDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transfer.key")
	if err := saveTransferKey(path, []byte("private key")); err != nil {
		t.Fatal(err)
	}
	if err := saveTransferKey(path, []byte("replacement")); err == nil {
		t.Fatal("expected an error for an existing file")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "private key" {
		t.Fatalf("existing key changed: %v", err)
	}
}

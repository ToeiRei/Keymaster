package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfiguredPasskeyOrigin(t *testing.T) {
	const address = "https://keys.example.org:8443"
	origin, err := parseWebOrigin(address)
	if err != nil {
		t.Fatal(err)
	}
	store, err := openPasskeyStore(testPasswordStore(t), origin)
	if err != nil {
		t.Fatal(err)
	}
	if store.origin != address || store.rp.Config.RPID != "keys.example.org" ||
		len(store.rp.Config.RPOrigins) != 1 || store.rp.Config.RPOrigins[0] != address {
		t.Fatal("WebAuthn relying party does not match the configured browser origin")
	}
	for _, invalid := range []string{
		"", "http://keys.example.org", "https://user@keys.example.org",
		"https://keys.example.org/login", "https://keys.example.org?",
		"https://keys.example.org:443", "https://keys.example.org:65536",
	} {
		if _, err := parseWebOrigin(invalid); err == nil {
			t.Errorf("accepted invalid origin %q", invalid)
		}
	}
}

func TestConfiguredInventoryPreservesCustomPaths(t *testing.T) {
	inventoryPath := filepath.Join(t.TempDir(), "approved.json")
	const inventoryJSON = `[["nasuser","nas.example.org","/var/services/homes/nasuser/.ssh/authorized_keys"],["ops","host.example.org",null]]`
	if err := os.WriteFile(inventoryPath, []byte(inventoryJSON), 0600); err != nil {
		t.Fatal(err)
	}
	approved, err := loadInventory(inventoryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved) != 2 || approved[target{"nasuser", "nas.example.org"}] != "/var/services/homes/nasuser/.ssh/authorized_keys" ||
		approved[target{"ops", "host.example.org"}] != "" {
		t.Fatalf("unexpected approved accounts: %v", approved)
	}
}

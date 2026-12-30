// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

func TestSecretPopupNeverShowsCredentials(t *testing.T) {
	fields := []client.SecretField{{Key: "private_key", Multiline: true, Sensitive: true}, {Key: "key_line", Value: "sftp"}}
	current := connectorData{"ssh", map[string]string{"private_key": "STORED", "key_line": "plain"}, storedSecret{}}
	got := secretValues(fields, "ssh", current)
	if got["private_key"] != "" || got["key_line"] != "plain" {
		t.Fatalf("popup starts with %v", got)
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

// Releases of the same software count together; only the top ones are kept,
// and accounts whose server is not known are counted apart.
func TestCountServers(t *testing.T) {
	ids := func(n int) []client.AccountId { return make([]client.AccountId, n) }
	servers := []client.Server{
		{"OpenSSH", "10.0p2", false, ids(3)},
		{"Dropbear", "2025.89", true, ids(2)},
		{"OpenSSH", "9.2p1", false, ids(2)},
		{"TinySSH", "", true, ids(1)},
		{"wolfSSH", "1.4.12", true, ids(1)},
		{"", "", false, ids(4)},
	}
	top, unknown := countServers(servers, 3)
	want := []ServerCount{{"OpenSSH", false, 5}, {"Dropbear", true, 2}, {"TinySSH", true, 1}}
	if fmt.Sprint(top) != fmt.Sprint(want) || unknown != 4 {
		t.Errorf("countServers() = %v, %d, want %v, 4", top, unknown, want)
	}
	if top, unknown := countServers(nil, 3); len(top) != 0 || unknown != 0 {
		t.Errorf("no accounts: %v, %d", top, unknown)
	}
}

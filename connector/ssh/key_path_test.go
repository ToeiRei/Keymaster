// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
)

func TestAccountConnectionConfig(t *testing.T) {
	for _, tc := range []struct {
		tags []string
		path string
		bad  bool
	}{
		{tags: []string{"os:linux"}},
		{tags: []string{"authorized_keys_path:/home/.ssh/authorized_keys"}, path: "/home/.ssh/authorized_keys"},
		{tags: []string{"authorized_keys_path:.ssh/authorized_keys2"}, path: ".ssh/authorized_keys2"},
		{tags: []string{"authorized_keys_path:../authorized_keys"}, bad: true},
		{tags: []string{"authorized_keys_path"}, bad: true},
		{tags: strings.Fields("authorized_keys_path:a authorized_keys_path:b"), bad: true},
	} {
		config, err := testAccountConnectionConfig(tc.tags)
		if tc.bad {
			if err == nil {
				t.Errorf("%v: accepted invalid override", tc.tags)
			}
		} else if err != nil || config.AuthorizedKeysPath != tc.path {
			t.Errorf("%v: config %v, error %v", tc.tags, config, err)
		}
	}
}

func testAccountConnectionConfig(tags []string) (*transport.ConnectionConfig, error) {
	config := transport.DefaultConnectionConfig()
	return config, configureKeyPath(config, tags)
}

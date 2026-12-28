// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
)

// accountConnectionConfig resolves the administrator-set SFTP path before dialing.
func accountConnectionConfig(tags []string) (*transport.ConnectionConfig, error) {
	config := transport.DefaultConnectionConfig()
	seen := false
	for _, tag := range tags {
		tag = strings.TrimLeftFunc(tag, unicode.IsSpace)
		name, value, found := strings.Cut(tag, ":")
		name = strings.TrimSpace(name)
		if name != "authorized_keys_path" {
			continue
		}
		if seen || !found {
			return nil, fmt.Errorf("duplicate or malformed authorized_keys_path tag")
		}
		seen = true
		if value == "" || value == "." || value == "/" || path.Clean(value) != value || strings.ContainsAny(value, "~\\:$") || strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return nil, fmt.Errorf("invalid authorized_keys_path")
		}
		for _, part := range strings.Split(value, "/") {
			if part == ".." || part == "." {
				return nil, fmt.Errorf("authorized_keys_path cannot traverse directories")
			}
		}
		config.AuthorizedKeysPath = value
	}
	return config, nil
}

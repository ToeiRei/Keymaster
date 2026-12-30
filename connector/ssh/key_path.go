// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"context"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
)

const defaultAuthorizedKeysPath = ".ssh/authorized_keys"

func canonicalKeyPath(value string) string {
	if value == defaultAuthorizedKeysPath {
		return ""
	}
	return value
}

func validateKeyPath(value string) error {
	if value == "" {
		return nil
	}
	if value == "." || value == "/" || path.Clean(value) != value ||
		strings.HasPrefix(value, "~") || strings.Contains(value, "\\") ||
		strings.IndexFunc(value, unicode.IsControl) >= 0 ||
		slices.Contains(strings.Split(value, "/"), "..") {
		return i18n.NewError("errors.connector.authorized_keys_path")
	}
	return nil
}

func legacyKeyPath(tags []string) (string, error) {
	value := ""
	seen := false
	for _, tag := range tags {
		name, candidate, found := strings.Cut(strings.TrimLeftFunc(tag, unicode.IsSpace), ":")
		if strings.TrimSpace(name) != "authorized_keys_path" {
			continue
		}
		if seen || !found || candidate == "" {
			return "", i18n.NewError("errors.connector.authorized_keys_path")
		}
		if err := validateKeyPath(candidate); err != nil {
			return "", err
		}
		value, seen = candidate, true
	}
	return value, nil
}

// configureKeyPath keeps the old tag as a compatibility input until an
// operator adopts the same path in the connector field.
func configureKeyPath(config *transport.ConnectionConfig, data connector.DeployData) error {
	settings, err := secretOf(data)
	if err != nil {
		return err
	}
	previous, err := cacheOf(data)
	if err != nil {
		return err
	}
	legacy, err := legacyKeyPath(data.AccountTags)
	if err != nil {
		return err
	}
	if err := validateKeyPath(settings.AuthorizedKeysPath); err != nil {
		return err
	}
	selected := canonicalKeyPath(settings.AuthorizedKeysPath)
	if settings.AuthorizedKeysPath == "" {
		selected = canonicalKeyPath(legacy)
	} else if legacy != "" && canonicalKeyPath(legacy) != selected {
		return i18n.NewError("errors.connector.authorized_keys_path_conflict")
	}
	switch {
	case previous.ManagedKeysPath != nil && *previous.ManagedKeysPath != selected:
		return i18n.NewError("errors.connector.authorized_keys_path_change")
	case previous.ManagedKeysPath == nil && previous.AuthorizedKeysHash != "" && selected != canonicalKeyPath(legacy):
		return i18n.NewError("errors.connector.authorized_keys_path_change")
	}
	config.AuthorizedKeysPath = selected
	return nil
}

// A cache from a tag-based installation did not record its path separately.
// Confirm that the selected file is the one the older connector cached before
// doing anything that writes to it. Verification may adopt the path first
// if the file matches the newly rendered managed content.
func (c *Connector) checkLegacyKeyFile(previous *cache, selected, content string) error {
	if selected != "" && previous.ManagedKeysPath == nil && previous.AuthorizedKeysHash != "" &&
		c.hashAuthorizedKeys(content) != previous.AuthorizedKeysHash {
		return i18n.NewError("errors.connector.authorized_keys_path_unconfirmed")
	}
	return nil
}

// saveConfirmedKeyPath records a legacy path after checkLegacyKeyFile has
// confirmed it and before an upload can invalidate the old file hash.
func saveConfirmedKeyPath(ctx context.Context, save func(context.Context, connector.Cache) error, previous *cache, selected string) (*cache, error) {
	if save == nil || selected == "" || previous.ManagedKeysPath != nil || previous.AuthorizedKeysHash == "" {
		return previous, nil
	}
	confirmed := *previous
	confirmed.ManagedKeysPath = &selected
	if err := save(ctx, &confirmed); err != nil {
		return nil, err
	}
	return &confirmed, nil
}

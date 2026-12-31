// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package api

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// AccountData is what AddAccount and EditAccount store about an account.
type AccountData struct {
	Username, Host string
	Port           int
	Description    string
	Connector      string
	// Secret is keyed by [SecretField.Key].
	Secret map[string]string
	Tags   []string
	// ClearSecret names the [SecretField.Sensitive] fields EditAccount
	// empties; one merely empty in Secret keeps its stored value.
	ClearSecret []string
}

// NewPublicKey is a key for AddPublicKey: the algorithm and data of an
// authorized_keys line and what Keymaster keeps about it.
type NewPublicKey struct {
	Algorithm, Data, Comment, Description string
	ExpiresAt                             time.Time
	Tags                                  []string
	// AllAccounts adds a rule giving the key to all accounts.
	AllAccounts bool
}

// SecretValues are the values of secret fields by key; never nil.
func SecretValues(fields []SecretField) map[string]string {
	values := make(map[string]string, len(fields))
	for _, f := range fields {
		values[f.Key] = f.Value
	}
	return values
}

// KeepSecret is edited with the stored value of each sensitive field left
// empty; edited stays as it is.
func KeepSecret(fields []SecretField, stored, edited map[string]string) map[string]string {
	secret := maps.Clone(edited)
	if secret == nil {
		secret = map[string]string{}
	}
	for _, f := range fields {
		if f.Sensitive && secret[f.Key] == "" && stored[f.Key] != "" {
			secret[f.Key] = stored[f.Key]
		}
	}
	return secret
}

// CheckTagChange refuses a tag that is to be added and removed at once.
func CheckTagChange(add, remove []string) error {
	add, err := NormalizeTags(add)
	if err != nil {
		return err
	}
	if remove, err = NormalizeTags(remove); err != nil {
		return err
	}
	if both := slices.DeleteFunc(add, func(tag string) bool { return !slices.Contains(remove, tag) }); len(both) > 0 {
		return i18n.NewError("tags.change.both", strings.Join(both, ", "))
	}
	return nil
}

// ChangeTags returns have with add added and remove removed, normalized and
// sorted.
func ChangeTags(have, add, remove []string) ([]string, error) {
	tags, err := NormalizeTags(append(slices.Clone(have), add...))
	if err != nil {
		return nil, err
	}
	if remove, err = NormalizeTags(remove); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(tags, func(tag string) bool { return slices.Contains(remove, tag) }), nil
}

// FindTag returns the tag called name; an unknown one has no metadata.
func FindTag(tags []Tag, name string) Tag {
	if i := slices.IndexFunc(tags, func(t Tag) bool { return t.Name == name }); i >= 0 {
		return tags[i]
	}
	return Tag{Name: name}
}

// EditedTag is merged, what a rename made of the tag old, with the color and
// description edited changes; what edited leaves as old had it stays.
func EditedTag(old, merged, edited Tag) Tag {
	if edited.Color != old.Color {
		merged.Color = edited.Color
	}
	if description := strings.TrimSpace(edited.Description); description != old.Description {
		merged.Description = description
	}
	return merged
}

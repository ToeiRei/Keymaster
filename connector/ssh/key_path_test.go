// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
)

func TestConfigureAuthorizedKeysPath(t *testing.T) {
	const legacy = "/home/.ssh/authorized_keys"
	const alternate = "/home/Ops/.ssh/authorized_keys2"
	long := "/var/services/homes/" + strings.Repeat("Ops", 24) + "/.ssh/authorized_keys"
	for _, tc := range []struct {
		name   string
		field  string
		tags   []string
		before *cache
		want   string
		bad    bool
	}{
		{name: "standard file"},
		{name: "Synology legacy tag", tags: []string{"authorized_keys_path:" + legacy}, want: legacy},
		{name: "case and length preserved", field: long, want: long},
		{name: "same legacy path adopted", field: legacy, tags: []string{"authorized_keys_path:" + legacy}, before: &cache{AuthorizedKeysHash: "old"}, want: legacy},
		{name: "field remains after retiring tag", field: legacy, before: &cache{ManagedKeysPath: pathPointer(legacy)}, want: legacy},
		{name: "changed path refused", field: alternate, before: &cache{ManagedKeysPath: pathPointer(legacy)}, bad: true},
		{name: "removed custom path refused", before: &cache{ManagedKeysPath: pathPointer(legacy)}, bad: true},
		{name: "default already deployed", field: alternate, before: &cache{AuthorizedKeysHash: "old"}, bad: true},
		{name: "pinned default cannot redirect through tag", tags: []string{"authorized_keys_path:" + legacy}, before: &cache{ManagedKeysPath: new(string)}, bad: true},
		{name: "explicit default conflicts with alternate tag", field: defaultAuthorizedKeysPath, tags: []string{"authorized_keys_path:" + legacy}, bad: true},
		{name: "explicit alternate conflicts with default tag", field: alternate, tags: []string{"authorized_keys_path:" + defaultAuthorizedKeysPath}, bad: true},
		{name: "conflicting legacy tag", field: alternate, tags: []string{"authorized_keys_path:" + legacy}, bad: true},
		{name: "multiple legacy tags", tags: []string{"authorized_keys_path:" + legacy, "authorized_keys_path:" + legacy}, bad: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := transport.DefaultConnectionConfig()
			data := connector.DeployData{Secret: &secret{AuthorizedKeysPath: tc.field}, AccountTags: tc.tags}
			if tc.before != nil {
				data.Cache = tc.before
			}
			err := configureKeyPath(config, data)
			if (err != nil) != tc.bad || config.AuthorizedKeysPath != tc.want {
				t.Fatalf("path = %q, error = %v; want %q, invalid = %v", config.AuthorizedKeysPath, err, tc.want, tc.bad)
			}
		})
	}
}

func pathPointer(value string) *string { return &value }

func TestValidateAuthorizedKeysPath(t *testing.T) {
	for _, value := range []string{"/", ".", "~/.ssh/authorized_keys", "../authorized_keys", "/home/a/../b", "a\nb", "C:\\authorized_keys"} {
		if err := validateKeyPath(value); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
}

func TestLegacyAuthorizedKeysPathRequiresKnownFile(t *testing.T) {
	c := &Connector{}
	const original = "previously deployed keys"
	before := &cache{AuthorizedKeysHash: c.hashAuthorizedKeys(original)}
	if err := c.checkLegacyKeyFile(before, "/home/.ssh/authorized_keys", original); err != nil {
		t.Fatal(err)
	}
	if err := c.checkLegacyKeyFile(before, "/home/.ssh/authorized_keys", "another file"); err == nil {
		t.Fatal("allowed a write to an unconfirmed legacy file")
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"fmt"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// LinkChangeKind says what a LinkChange does to its link.
type LinkChangeKind int

const (
	LinkCreate LinkChangeKind = iota + 1
	LinkUpdate
	LinkDelete
)

// LinkChange is one step of [Client.ChangeLinks]: it creates the link of an
// account and a public key, sets its expiry or deletes it. ExpiresAt is
// ignored on delete; the zero time never expires.
type LinkChange struct {
	Kind        LinkChangeKind
	AccountId   AccountId
	PublicKeyId PublicKeyId
	ExpiresAt   time.Time
}

// CheckLinkChanges rejects what ChangeLinks cannot apply in one go: an
// unknown kind or a pair that occurs more than once.
func CheckLinkChanges(changes []LinkChange) error {
	seen := make(map[[2]int]bool, len(changes))
	for _, ch := range changes {
		if ch.Kind < LinkCreate || ch.Kind > LinkDelete {
			return fmt.Errorf("unknown link change kind %d", ch.Kind)
		}
		pair := [2]int{int(ch.AccountId), int(ch.PublicKeyId)}
		if seen[pair] {
			return i18n.NewError("errors.client.link_change_duplicate", ch.AccountId, ch.PublicKeyId)
		}
		seen[pair] = true
	}
	return nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"context"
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

// LinkPair names a link: the account and the public key it joins.
type LinkPair struct {
	AccountId   AccountId
	PublicKeyId PublicKeyId
}

// LinkChange is one step of [Client.ChangeLinks]: it creates the link of an
// account and a public key, sets its expiry or deletes it. ExpiresAt is
// ignored on delete; the zero time never expires.
type LinkChange struct {
	Kind        LinkChangeKind
	AccountId   AccountId
	PublicKeyId PublicKeyId
	ExpiresAt   time.Time
}

// Pair is the link the change applies to.
func (ch LinkChange) Pair() LinkPair { return LinkPair{ch.AccountId, ch.PublicKeyId} }

// CheckLinkChanges rejects what ChangeLinks cannot apply in one go: a pair
// that occurs more than once. An unknown kind is a programming error and
// panics.
func CheckLinkChanges(changes []LinkChange) error {
	seen := make(map[LinkPair]bool, len(changes))
	for _, ch := range changes {
		if ch.Kind < LinkCreate || ch.Kind > LinkDelete {
			panic(fmt.Sprintf("unknown link change kind %d", ch.Kind))
		}
		if seen[ch.Pair()] {
			return i18n.NewError("errors.client.link_change_duplicate", ch.AccountId, ch.PublicKeyId)
		}
		seen[ch.Pair()] = true
	}
	return nil
}

// ApplyLinkChanges runs the changes one by one through CreateLink, UpdateLink
// and DeleteLink of cl and stops at the first error.
func ApplyLinkChanges(ctx context.Context, cl Client, changes []LinkChange) error {
	for _, ch := range changes {
		var err error
		switch ch.Kind {
		case LinkCreate:
			_, err = cl.CreateLink(ctx, ch.AccountId, ch.PublicKeyId, ch.ExpiresAt)
		case LinkUpdate:
			_, err = cl.UpdateLink(ctx, ch.AccountId, ch.PublicKeyId, ch.ExpiresAt)
		case LinkDelete:
			err = cl.DeleteLink(ctx, ch.AccountId, ch.PublicKeyId)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"time"
)

// NewPublicKey is a key for [AddPublicKey]: the algorithm and data of an
// authorized_keys line and what Keymaster keeps about it.
type NewPublicKey struct {
	Algorithm, Data, Comment, Description string
	ExpiresAt                             time.Time
	Tags                                  []string
	// AllAccounts adds a rule giving the key to all accounts.
	AllAccounts bool
}

// AddPublicKey stores k with its tags and, if asked, the rule for all
// accounts, in one transaction: all of it or nothing.
func AddPublicKey(ctx context.Context, cl Client, k NewPublicKey) (PublicKey, error) {
	var pk PublicKey
	err := cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		var err error
		if pk, err = cl.CreatePublicKey(ctx, k.Algorithm+" "+k.Data, k.Comment, k.Description, k.ExpiresAt); err != nil {
			return err
		}
		if len(k.Tags) > 0 {
			if err := cl.SetPublicKeyTags(ctx, pk.Id, k.Tags); err != nil {
				return err
			}
			pk.Tags = k.Tags
		}
		if k.AllAccounts {
			_, err := cl.CreateRule(ctx, Rule{PublicKeyId: pk.Id})
			return err
		}
		return nil
	})
	return pk, err
}

// EditPublicKey changes what Keymaster keeps about key id, its tags
// included, in one transaction.
func EditPublicKey(ctx context.Context, cl Client, id PublicKeyId, comment, description string, expiresAt time.Time, tags []string) (PublicKey, error) {
	var pk PublicKey
	err := cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		var err error
		if pk, err = cl.UpdatePublicKey(ctx, id, comment, description, expiresAt); err != nil {
			return err
		}
		if err := cl.SetPublicKeyTags(ctx, id, tags); err != nil {
			return err
		}
		pk.Tags = tags
		return nil
	})
	return pk, err
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"time"

	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// ExpiresSoon is how close an expiry must be to count as soon.
const ExpiresSoon = 30 * 24 * time.Hour

// Expiry is how soon a key expires, most urgent first.
type Expiry int

const (
	ExpiryPast Expiry = iota
	ExpirySoon
	ExpiryLater
	ExpiryNever
)

// KeyExpiry tells how soon k expires as of now, see [Expired].
func KeyExpiry(k PublicKey, now time.Time) Expiry {
	switch {
	case k.ExpiresAt.IsZero():
		return ExpiryNever
	case Expired(k.ExpiresAt, now):
		return ExpiryPast
	case k.ExpiresAt.Sub(now) <= ExpiresSoon:
		return ExpirySoon
	}
	return ExpiryLater
}

// WeakKey tells whether k uses an algorithm or size that should be replaced.
func WeakKey(k PublicKey) bool { return sshkey.Weak(k.Algorithm, k.Data) }

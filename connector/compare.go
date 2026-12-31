// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file defines the optional interface for connectors that can tell which
// keys a target holds.

package connector

import (
	"context"
	"time"
)

// Comparer is implemented by connectors that can tell what a target holds,
// not only whether it matches. Compare is Verify with that detail: it changes
// nothing on the target, and a target without any keys yet holds none.
type Comparer interface {
	Compare(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) (comparison Comparison, newCache Cache, err error)
}

// Comparison is what a target holds and what a deploy would write. The keys
// and texts are data from the target and not sanitized.
type Comparison struct {
	// InSync is what Verify reports.
	InSync bool
	// Held and Wanted are the keys now and after a deploy, in file order.
	Held, Wanted []TargetKey
	// HeldFile and WantedFile are the files they come from; empty if the
	// target has none.
	HeldFile, WantedFile string
}

// TargetKey is a key a target lets in.
type TargetKey struct {
	Algorithm string
	Data      string
	Comment   string
	// Options restrict the key, without an expiry that ExpiresAt has exactly;
	// empty if they do not.
	Options string
	// ExpiresAt is when the target stops accepting it, or the earliest that
	// may be; zero never.
	ExpiresAt time.Time
	// System is set for the key Keymaster logs in with.
	System bool
	// Marked is set for any other key in a line as only Keymaster writes them.
	// Anyone who can write to the target can imitate that.
	Marked bool
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import (
	"context"
	"fmt"
)

// HostProber is implemented by connectors that can test what a target
// accepts, for a user who does not trust what the target reports. A test may
// cost failed logins on the target, so it runs only after userRequester
// confirms and fails without one. Whatever it changes on the target is put
// back before it returns; a failed restore is an error. The returned cache
// replaces the account's, records the result (see [HostDescriber]) and keeps
// the account's dirty state.
type HostProber interface {
	ProbeHost(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) (newCache Cache, err error)
}

// HostDescriber is implemented by caches that record what a target reported
// about itself the last time Keymaster logged in. Everything it returns is
// sanitized and safe to show as plain text.
type HostDescriber interface {
	// UnusualServer names the target's server software, such as
	// "dropbear_2025.89", if it is known and not the kind the connector is
	// mainly built for (OpenSSH for SSH); empty otherwise. Lists flag such
	// targets.
	UnusualServer() string
	// HostInfo describes the target for a details view, nil if nothing is
	// known. secret is the account's, nil if it is unreadable; it lets the
	// connector point out settings that do not fit the target.
	HostInfo(secret Secret) []HostInfo
}

// HostInfo is one fact about a target.
type HostInfo struct {
	Label fmt.Stringer
	Value fmt.Stringer
}

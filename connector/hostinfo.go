// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import "fmt"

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

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import (
	"context"
	"fmt"
)

// HostProber tests what a target accepts, only after userRequester confirms;
// it restores the target and returns the cache with the result.
type HostProber interface {
	ProbeHost(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) (newCache Cache, err error)
}

// HostDescriber is implemented by caches that record what a target reported
// at the last login; all of it is sanitized.
type HostDescriber interface {
	// UnusualServer names non-standard server software, empty otherwise.
	UnusualServer() string
	// Server names the software and version ("OpenSSH", "10.0p2"), empty if unknown.
	Server() (name, version string)
	// HostInfo describes the target, nil if unknown; secret (may be nil)
	// allows hints about the account's settings.
	HostInfo(secret Secret) []HostInfo
}

// ProbingSession is [HostProber] for an onboarding session; Complete uses the result.
type ProbingSession interface {
	Probe(ctx context.Context, userRequester UserRequester, progress chan<- Progress) ([]HostInfo, error)
}

// OnboardingAdvisor is implemented by onboarding sessions that tell a UI
// more before Complete.
type OnboardingAdvisor interface {
	// Doubtful indexes ExistingKeys a UI should not keep by default.
	Doubtful() []int
	// NewKey describes the key Complete would write now.
	NewKey() []HostInfo
}

// HostInfo is one fact about a target.
type HostInfo struct {
	Label fmt.Stringer
	Value fmt.Stringer
}

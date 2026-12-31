// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import (
	"context"
	"fmt"
	"time"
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
	// SeenAt is when the last login happened, zero if unknown.
	SeenAt() time.Time
	// Findings lists what a user should look at; secret may be nil.
	Findings(secret Secret) []Finding
}

// Movable is implemented by caches that keep something when their account
// moves to another target; of others nothing is kept.
type Movable interface {
	// Moved is the cache for the new target; sameServer tells that only the
	// user changed.
	Moved(sameServer bool) Cache
}

// KeyCompared is implemented by secrets that tell whether another one of
// their connector holds the same key.
type KeyCompared interface {
	SameKey(other Secret) bool
}

// KeyTyped is implemented by secrets that tell the type of their key.
type KeyTyped interface {
	// KeyType names the key type ("ed25519", "rsa"), empty if unknown.
	KeyType() string
}

// Finding is something about a target a user should look at.
type Finding struct {
	// Code is one of the Finding* constants.
	Code string
	// Detail adds a sanitized value, such as the server software.
	Detail string
}

// Codes of the findings connectors report.
const (
	// FindingUnusualServer: the target runs software the connector is not
	// mainly built for; support is best effort.
	FindingUnusualServer = "unusual_server"
	// FindingUntested: an unusual server that the host test never checked.
	FindingUntested = "untested"
	// FindingNothingWorks: the host test found no key line that works.
	FindingNothingWorks = "nothing_works"
	// FindingWeakKeyLine: the system key is not confined to file transfer.
	FindingWeakKeyLine = "weak_key_line"
	// FindingKeysNotRead: the server does not read the file Keymaster writes.
	FindingKeysNotRead = "keys_not_read"
	// FindingOtherKeys: the server also takes keys from the files in Detail.
	FindingOtherKeys = "other_keys"
	// FindingPossibleKeys: it may take keys from the files in Detail.
	FindingPossibleKeys = "possible_keys"
	// FindingForeignLogin: the last login did not use the system key.
	FindingForeignLogin = "foreign_login"
)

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

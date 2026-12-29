// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import (
	"context"
	"fmt"
	"time"
)

type Connector interface {
	SecretFields() []SecretField
	// ParseSecret parses a stored secret and validates what it can. Connectors
	// whose secret needs credential material reject an empty raw; SecretFields is
	// the blank template a UI renders for a new account.
	ParseSecret(raw string) (Secret, error)
	// ParseSecretFromValues builds a secret from values keyed by SecretField.Key.
	// Missing keys are treated as empty; unknown keys are ignored.
	ParseSecretFromValues(values map[string]string) (Secret, error)
	// ParseCache parses a stored cache and validates what it can. An empty raw
	// yields a zero cache.
	ParseCache(raw string) (Cache, error)

	// Deploy writes the records and system key, then proves the system key
	// logs in, restoring the old file if not. No cache on error.
	Deploy(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) (newCache Cache, err error)
	Verify(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) (ok bool, newCache Cache, err error)
	VerifyOffline(ctx context.Context, deployData DeployData) (bool, error)

	// Decommission removes Keymaster's own presence (its header and system key)
	// from the target and leaves every other key in place. It is idempotent: a
	// target that no longer carries Keymaster's key is not an error. Only
	// deployData.Secret and deployData.Cache are used.
	Decommission(ctx context.Context, deployData DeployData, connectionData ConnectionData, userRequester UserRequester, progress chan<- Progress) error

	// RotateKey replaces the key Keymaster uses to reach the target. It logs in
	// with deployData.Secret, installs a fresh key next to deployData.Records,
	// and checks that the new key can log in; if that fails the previous
	// content is restored and the old secret stays valid. On success both keys
	// can log in until the next Deploy with the new secret, so the old secret
	// stays usable if storing the new one fails. It returns the secret and
	// cache to store in place of the old ones; the cache leaves the account
	// dirty.
	//
	// keyType names the type of the fresh key; empty keeps the type of the old
	// one, or uses the connector's default if it cannot generate that type.
	RotateKey(ctx context.Context, deployData DeployData, connectionData ConnectionData, keyType string, userRequester UserRequester, progress chan<- Progress) (newSecret Secret, newCache Cache, err error)

	// BeginOnboarding takes over a host that is not managed yet: it establishes
	// trust in the host, logs in with the temporary credentials and reads what
	// is already authorized there. known are the caches of other accounts on
	// the same target; what they already trust about the target must be
	// checked rather than asked as a first contact. Nothing on the host is
	// changed until OnboardingSession.Complete. The credentials are wiped
	// before it returns.
	BeginOnboarding(ctx context.Context, connectionData ConnectionData, known []Cache, credentials *BootstrapCredentials, userRequester UserRequester, progress chan<- Progress) (OnboardingSession, error)

	// NewBootstrapKey generates a throwaway key for taking over a host by hand:
	// the user adds authorizedKey to the host and then onboards with privateKey
	// as BootstrapCredentials.PrivateKey. Onboarding replaces the throwaway key
	// with a fresh one, so it does not stay on the host.
	NewBootstrapKey() (privateKey []byte, authorizedKey string, err error)
}

// TransferPreparer is implemented by connectors that can grant temporary
// access for transferring an account without replacing its existing key. The
// target must stop accepting the temporary key at expiresAt on its own.
type TransferPreparer interface {
	PrepareTransfer(ctx context.Context, deployData DeployData, connectionData ConnectionData, expiresAt time.Time, userRequester UserRequester, progress chan<- Progress) (TransferPreparation, error)
}

// TransferPreparation owns the connection used to install a temporary key.
// The caller must either commit it or abort it before discarding it.
type TransferPreparation interface {
	// PrivateKey returns the temporary credential. The caller must protect it.
	PrivateKey() []byte
	// Commit leaves the temporary key installed and closes the connection.
	Commit()
	// Abort restores the original authorized keys and closes the connection.
	Abort() error
}

// BootstrapCredentials are the temporary, memory-only logins used to take over
// a host. They are tried in order: agent, private key, password. They are never
// persisted, and a connector wipes them (see Zero) as soon as it has used them.
type BootstrapCredentials struct {
	UseAgent bool
	// Agent is the SSH agent for UseAgent; nil is the one of this process.
	Agent      Agent
	PrivateKey []byte
	Passphrase []byte
	Password   []byte
}

// Zero overwrites all secret material in place and drops the slices.
func (b *BootstrapCredentials) Zero() {
	if b == nil {
		return
	}
	for _, s := range [][]byte{b.PrivateKey, b.Passphrase, b.Password} {
		clear(s)
	}
	b.PrivateKey, b.Passphrase, b.Password = nil, nil, nil
}

// Agent is an SSH agent somewhere else, limited to what a login needs. Keys
// and signatures are in SSH wire format.
type Agent interface {
	Keys() ([][]byte, error)
	// Sign signs data with the private key of key; algorithm chooses among
	// those of an RSA key.
	Sign(key, data []byte, algorithm string) ([]byte, error)
}

type agentKey struct{}

// WithAgent makes a the SSH agent for logins with ctx, in place of the one of
// this process.
func WithAgent(ctx context.Context, a Agent) context.Context {
	return context.WithValue(ctx, agentKey{}, a)
}

// AgentOf is the agent of [WithAgent], or nil.
func AgentOf(ctx context.Context) Agent {
	a, _ := ctx.Value(agentKey{}).(Agent)
	return a
}

// OnboardingSession is an open takeover of one host. It keeps the connection
// alive between inspecting the host and completing the onboarding, so the user
// is asked for credentials only once.
type OnboardingSession interface {
	// ExistingKeys are the keys already authorized on the host that Keymaster
	// does not manage, deduplicated.
	ExistingKeys() []DeployRecord
	// Skipped are remote lines that cannot be represented as a DeployRecord
	// (e.g. keys with restricting options). Complete drops them, so a UI has to
	// warn before going on.
	Skipped() []string
	// Complete generates a fresh key for the account, writes the managed file
	// containing records and the new system key, and checks that the new key
	// can log in. If that check fails the original file is restored. It returns
	// the secret and cache to store for the new account. The session is closed
	// afterwards.
	Complete(ctx context.Context, records []DeployRecord, systemKeySerial int, progress chan<- Progress) (Secret, Cache, error)
	// Close drops the connection. It is idempotent.
	Close()
}

type ConnectionData struct {
	User string
	Host string
	Port int
}

type DeployData struct {
	AccountTags     []string
	Records         []DeployRecord
	Secret          Secret
	Cache           Cache
	SystemKeySerial int

	// SaveRotationCache persists confirmed target metadata before rotation
	// changes the target. It leaves the current secret and serial intact.
	SaveRotationCache func(context.Context, Cache) error
}

type DeployRecord struct {
	Algorithm string
	Data      string
	Comment   string
	IsGlobal  bool
	ExpiresAt time.Time
}

type Progress struct {
	Progress float64
	Status   fmt.Stringer
}

type UserRequester interface {
	RequestText(promt fmt.Stringer) string
	// RequestChoice asks the user to pick one of choices, which should be short
	// labels; the details belong in question. It returns the chosen index, or
	// -1 if the user aborted.
	RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"context"
	"slices"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// NeverDeployed stands in [Call.Known] for the empty cache of an account
// never deployed.
const NeverDeployed = "(never deployed)"

// BootstrapPrivateKey and BootstrapAuthorizedKey are the throwaway key pair
// NewBootstrapKey hands out.
const (
	BootstrapPrivateKey    = "stub-bootstrap-private-key"
	BootstrapAuthorizedKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHN0dWJib290c3RyYXBrZXlzdHViYm9vdHN0cmFw keymaster-bootstrap"
)

func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	return []byte(BootstrapPrivateKey), BootstrapAuthorizedKey, nil
}

// credentialOf names what credentials log in with, or "" for nothing.
func credentialOf(credentials *connector.BootstrapCredentials) string {
	switch {
	case credentials == nil:
		return ""
	case credentials.UseAgent:
		return "agent"
	case len(credentials.PrivateKey) > 0:
		return "key"
	case len(credentials.Password) > 0:
		return "password"
	}
	return ""
}

// BeginOnboarding routes by the world of ctx, see [WithWorld]: onboarding
// carries no secret yet. It finds what [Target.Authorizes] and
// [Target.Unrepresentable] put on the target.
func (c *Connector) BeginOnboarding(ctx context.Context, conn connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, requester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	// wiping credentials is the client's job, which scenarios check
	credential := credentialOf(credentials)
	w := worldOf(ctx)
	if w == nil {
		return nil, ErrUnknownWorld
	}
	t := w.Target(TargetName(conn.User, conn.Host, conn.Port))

	knownTargets := make([]string, len(known))
	for i, k := range known {
		knownTargets[i] = NeverDeployed
		if parsed, ok := k.(*cache); ok && parsed.Target != "" {
			knownTargets[i] = parsed.Target
		}
	}

	var session *onboardingSession
	err := t.do(ctx, Call{Op: OpBeginOnboarding, Known: knownTargets, Credential: credential}, requester, progress, func() error {
		if credential == "" {
			return i18n.NewError("errors.connector.no_bootstrap_credentials")
		}
		w.sessions++
		session = &onboardingSession{t, slices.Clone(t.authorized), slices.Clone(t.unrepresentable), false}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

type onboardingSession struct {
	target   *Target
	existing []connector.DeployRecord
	skipped  []string
	// closed is guarded by the world's lock
	closed bool
}

// *[onboardingSession] implements [connector.OnboardingSession]
var _ connector.OnboardingSession = (*onboardingSession)(nil)

func (s *onboardingSession) ExistingKeys() []connector.DeployRecord { return slices.Clone(s.existing) }

func (s *onboardingSession) Skipped() []string { return slices.Clone(s.skipped) }

func (s *onboardingSession) Close() {
	s.target.locked(func() {
		if !s.closed {
			s.closed = true
			s.target.world.sessions--
		}
	})
}

func (s *onboardingSession) Complete(ctx context.Context, records []connector.DeployRecord, serial int, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	defer s.Close()
	t := s.target
	var made *secret
	var written *cache
	err := t.do(ctx, Call{Op: OpComplete, Records: slices.Clone(records), Serial: serial}, nil, progress, func() error {
		if s.closed {
			return i18n.NewError("errors.connector.onboarding_closed")
		}
		t.authorized, t.serial, t.systemKeys = slices.Clone(records), serial, map[int]bool{0: true}
		made = &secret{t.world.id, t.name, 0}
		written = &cache{t.name, t.content(0)}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return made, written, nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package mock

import (
	"context"
	"fmt"
	"sync"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// BeginOnboarding simulates taking over a host. It succeeds when any
// credential is given and the host reports two existing keys plus one it
// cannot represent, so callers can exercise the selection flow.
func (c *Connector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	defer credentials.Zero()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	if credentials == nil || (!credentials.UseAgent && len(credentials.PrivateKey) == 0 && len(credentials.Password) == 0) {
		return nil, i18n.NewError("errors.connector.no_bootstrap_credentials")
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.reading_keys")}
	return &onboardingSession{
		connector: c,
		records: []connector.DeployRecord{
			{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAImockexisting1", Comment: "alice@mock"},
			{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAImockexisting2", Comment: "bob@mock"},
		},
		skipped: []string{`command="backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAImockrestricted backup@mock`},
	}, nil
}

// NewBootstrapKey returns a fixed throwaway key, so tests are deterministic.
func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	return []byte("mock-bootstrap-private-key"), "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAImockbootstrap keymaster-bootstrap", nil
}

type onboardingSession struct {
	mu        sync.Mutex
	connector *Connector
	records   []connector.DeployRecord
	skipped   []string
	closed    bool
	probed    bool
}

// *[onboardingSession] implements [connector.OnboardingAdvisor]
var _ connector.OnboardingAdvisor = (*onboardingSession)(nil)

// Doubtful marks the second existing key, so callers can exercise the
// default selection.
func (s *onboardingSession) Doubtful() []int { return []int{1} }

// NewKey reports a default key, a tested one after Probe.
func (s *onboardingSession) NewKey() []connector.HostInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newKeyLocked()
}

func (s *onboardingSession) newKeyLocked() []connector.HostInfo {
	if s.probed {
		return []connector.HostInfo{{i18n.RawText("mock key"), i18n.RawText("tested")}}
	}
	return []connector.HostInfo{{i18n.RawText("mock key"), i18n.RawText("default")}}
}

// implements [connector.OnboardingSession]
var _ connector.OnboardingSession = (*onboardingSession)(nil)

// *[onboardingSession] implements [connector.ProbingSession]
var _ connector.ProbingSession = (*onboardingSession)(nil)

// Probe simulates a host test: it refuses without someone to ask, asks once
// and reports one fact.
func (s *onboardingSession) Probe(ctx context.Context, userRequester connector.UserRequester, progress chan<- connector.Progress) ([]connector.HostInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, i18n.NewError("errors.connector.onboarding_closed")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if userRequester == nil {
		return nil, i18n.NewError("errors.connector.probe_unattended")
	}
	if userRequester.RequestChoice(i18n.Text("connector.ssh.probe.question", "mock", 1), []fmt.Stringer{i18n.Text("connector.ssh.probe.run")}) != 0 {
		return nil, i18n.NewError("errors.connector.probe_cancelled")
	}
	s.probed = true
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return []connector.HostInfo{{i18n.RawText("mock"), i18n.RawText("tested")}}, nil
}

func (s *onboardingSession) ExistingKeys() []connector.DeployRecord {
	return append([]connector.DeployRecord(nil), s.records...)
}

func (s *onboardingSession) Skipped() []string { return append([]string(nil), s.skipped...) }

func (s *onboardingSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
}

func (s *onboardingSession) Complete(ctx context.Context, records []connector.DeployRecord, systemKeySerial int, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() { s.closed = true }()
	if s.closed {
		return nil, nil, i18n.NewError("errors.connector.onboarding_closed")
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	progress <- connector.Progress{Progress: 0.5, Status: i18n.Text("connector.status.uploading_keys")}
	newSecret := &secret{Succeed: true}
	newCache := &cache{s.connector.hash(connector.DeployData{Records: records, Secret: newSecret, SystemKeySerial: systemKeySerial})}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return newSecret, newCache, nil
}

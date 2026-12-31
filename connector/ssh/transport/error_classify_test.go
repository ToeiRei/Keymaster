// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Test that when sshDial fails with a timeout-like error while using the agent,
// newDeployerInternal returns an error that has been classified as a timeout.
func TestNewDeployer_AgentConnectionTimeoutClassified(t *testing.T) {
	origDial := sshDial
	origAgent := sshAgentGetter
	defer func() { sshDial = origDial; sshAgentGetter = origAgent }()

	// Provide a non-nil agent so code attempts agent path
	sshAgentGetter = func() agent.Agent { return agent.NewKeyring() }

	// Simulate a dial error that indicates a timeout
	sshDial = func(_ context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
		return nil, fmt.Errorf("i/o timeout")
	}

	_, err := NewDeployerWithConfig("example.com", "user", security.FromString(""), nil, testConfig())
	if err == nil {
		t.Fatalf("expected error but got nil")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected classified timeout error, got: %v", err)
	}
}

// Test that when sshDial fails with an authentication-like error while using the agent,
// newDeployerInternal returns an error that has been classified as authentication failure.
func TestNewDeployer_AgentAuthClassified(t *testing.T) {
	origDial := sshDial
	origAgent := sshAgentGetter
	defer func() { sshDial = origDial; sshAgentGetter = origAgent }()

	sshAgentGetter = func() agent.Agent { return agent.NewKeyring() }

	sshDial = func(_ context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
		return nil, fmt.Errorf("permission denied")
	}

	_, err := NewDeployerWithConfig("example.com", "user", security.FromString(""), nil, testConfig())
	if err == nil {
		t.Fatalf("expected error but got nil")
	}
	if !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("expected classified authentication error, got: %v", err)
	}
}

// A refused login is recognised under a translated wrapper too.
func TestIsAuthenticationError_LooksThroughWrappers(t *testing.T) {
	i18n.SetLang("de")
	t.Cleanup(func() { i18n.SetLang("en") })
	refused := errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey]")
	wrapped := ClassifyConnectionError("host.example:22", refused)
	if !IsAuthenticationError(wrapped) || !IsAuthenticationError(fmt.Errorf("deploy: %w", wrapped)) || !IsAuthenticationError(errors.Join(errors.New("other"), wrapped)) {
		t.Fatalf("not recognised: %v", wrapped)
	}
	if IsAuthenticationError(ClassifyConnectionError("host.example:22", errors.New("dial tcp: connection refused"))) {
		t.Fatal("a refused connection is not a refused login")
	}
}

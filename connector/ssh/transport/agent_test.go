// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/toeirei/keymaster/v2/util/security"
	"github.com/toeirei/keymaster/v2/util/sshagent"
)

func TestNewDeployer_NoAgentAvailable(t *testing.T) {
	orig := sshAgentGetter
	defer func() { sshAgentGetter = orig }()

	// Simulate no ssh agent present
	sshAgentGetter = func() agent.Agent { return nil }

	_, err := NewDeployerWithConfig("example.com", "user", security.FromString(""), nil, testConfig())
	if err == nil || !strings.Contains(err.Error(), "no authentication method available") {
		t.Fatalf("expected no authentication method error, got: %v", err)
	}
}

func TestNewDeployerBorrowsAnAgent(t *testing.T) {
	origDial, origAgent := sshDial, sshAgentGetter
	defer func() { sshDial, sshAgentGetter = origDial, origAgent }()
	sshAgentGetter = func() agent.Agent { t.Error("asked the agent of this process"); return nil }
	refused := errors.New("refused")
	logins := 0
	sshDial = func(context.Context, string, string, *ssh.ClientConfig) (sshClientIface, error) {
		logins++
		return nil, refused
	}

	config := testConfig()
	keyring := agent.NewKeyring()
	config.Agent = sshagent.Lend(keyring)
	if _, err := NewDeployerWithConfig("example.com", "user", nil, nil, config); err == nil || !strings.Contains(err.Error(), "no authentication method") {
		t.Errorf("an empty agent: %v", err)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := keyring.Add(agent.AddedKey{PrivateKey: &key}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDeployerWithConfig("example.com", "user", nil, nil, config); !errors.Is(err, refused) || logins != 1 {
		t.Errorf("%d logins, %v", logins, err)
	}
}

func TestNewDeployer_EncryptedPrivateKeyRequiresPassphrase(t *testing.T) {
	// Generate an encrypted private key (PEM) via internal helper
	_, priv, err := generateEd25519Key("test", "passphrase")
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	_, err = NewDeployerWithConfig("example.com", "user", security.FromString(priv), nil, testConfig())
	if err != ErrPassphraseRequired {
		t.Fatalf("expected ErrPassphraseRequired, got: %v", err)
	}
}

// waitingAgent waits for its user, for ever: with its list of keys or when
// signing.
type waitingAgent struct {
	sshagent.Borrowed
	list    bool
	reached chan struct{}
	quiet   chan struct{}
}

func (a *waitingAgent) Keys() ([][]byte, error) {
	if a.list {
		close(a.reached)
		<-a.quiet
	}
	return a.Borrowed.Keys()
}

func (a *waitingAgent) Sign([]byte, []byte, string) ([]byte, error) {
	close(a.reached)
	<-a.quiet
	return nil, errors.New("declined")
}

func TestAWaitingAgentCanBeCancelled(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: &key}); err != nil {
		t.Fatal(err)
	}
	for _, list := range []bool{true, false} {
		h := newSilentHost(t, "")
		a := &waitingAgent{sshagent.Lend(keyring), list, make(chan struct{}), make(chan struct{})}
		defer close(a.quiet)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		config := testConfig()
		config.HostKeyCallback = ssh.InsecureIgnoreHostKey() //nolint:gosec // a server of this test
		config.Context, config.Agent = ctx, a
		ended := make(chan error, 1)
		go func() {
			_, err := NewDeployerWithConfig(h.addr, "root", nil, nil, config)
			ended <- err
		}()
		<-a.reached
		cancel()
		select {
		case err := <-ended:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("list %v: %v", list, err)
			}
		case <-time.After(awaitGrace + 5*time.Second):
			t.Fatalf("list %v: still waiting for the agent", list)
		}
		if slots, ok := loginSlots.Load(h.addr); ok && len(slots.(chan struct{})) != 0 {
			t.Errorf("list %v: keeps its login slot", list)
		}
	}
}

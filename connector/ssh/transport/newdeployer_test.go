// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/toeirei/keymaster/v2/util/security"
)

func TestNewDeployer_PrivateKeyFailsAgentSucceeds(t *testing.T) {
	// Save and restore package-level hooks
	origDial := sshDial
	origNewSftp := newSftpClient
	origAgent := sshAgentGetter
	defer func() { sshDial = origDial; newSftpClient = origNewSftp; sshAgentGetter = origAgent }()

	// 1) Prepare a system private key that would be used but cause a dial failure
	_, privPEM, err := generateEd25519Key("test", "")
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	// 2) Prepare an in-memory agent and add an ed25519 private key to it
	keyring := agent.NewKeyring()
	_, priv, _ := ed25519.GenerateKey(nil)
	if err := keyring.Add(agent.AddedKey{PrivateKey: priv, Comment: "test"}); err != nil {
		t.Fatalf("failed to add key to agent: %v", err)
	}

	// 3) Make sshDial fail on first call (system key), succeed on second (agent)
	call := 0
	sshDial = func(_ context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
		call++
		if call == 1 {
			return nil, fmt.Errorf("simulated system key dial failure")
		}
		return &ssh.Client{}, nil
	}

	// 4) Override newSftpClient to return a mock implementation (accept nil client)
	newSftpClient = func(c sshClientIface) (sftpRaw, error) { return &mockSftp{}, nil }

	// 5) Make agent available via sshAgentGetter
	sshAgentGetter = func() agent.Agent { return keyring }

	// 6) Call NewDeployerWithConfig; system key will fail, agent should succeed
	d, err := NewDeployerWithConfig("example.com", "user", security.FromString(privPEM), nil, testConfig())
	if err != nil {
		t.Fatalf("expected success via agent fallback, got error: %v", err)
	}
	if d == nil {
		t.Fatalf("expected non-nil Deployer")
		return
	}
	// avoid Close calling into zero-valued ssh.Client in tests
	d.client = nil
	d.Close()
}

// TestNewDeployer_ConfigHostKeyCallbackWins verifies the caller's host key
// callback is the one the connection verifies with.
func TestNewDeployer_ConfigHostKeyCallbackWins(t *testing.T) {
	origDial := sshDial
	origNewSftp := newSftpClient
	defer func() { sshDial = origDial; newSftpClient = origNewSftp }()

	pubStr, privPEM, err := generateEd25519Key("test", "")
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pubStr))
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}

	called := false
	config := DefaultConnectionConfig()
	config.HostKeyCallback = func(string, net.Addr, ssh.PublicKey) error {
		called = true
		return nil
	}

	sshDial = func(_ context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
		if cfg.HostKeyCallback == nil {
			t.Fatal("expected a host key callback on the client config")
		}
		if err := cfg.HostKeyCallback("example.com:22", &net.TCPAddr{}, pk); err != nil {
			t.Fatalf("host key callback returned error: %v", err)
		}
		return &ssh.Client{}, nil
	}
	newSftpClient = func(c sshClientIface) (sftpRaw, error) { return &mockSftp{}, nil }

	d, err := NewDeployerWithConfig("example.com", "user", security.FromString(privPEM), nil, config)
	if err != nil {
		t.Fatalf("NewDeployerWithConfig: %v", err)
	}
	d.client = nil
	d.Close()

	if !called {
		t.Fatal("expected the config-supplied host key callback to be used")
	}
}

// versionedClient is a connection that knows what the server called itself.
type versionedClient struct{ version string }

func (c *versionedClient) Close() error { return nil }

func (c *versionedClient) ServerVersion() []byte { return []byte(c.version) }

// TestDeployer_ReportsServerVersionAndAuthKeyType verifies a deployer hands on
// the server's identification string, and names the key type only when the
// private key is what logged in.
func TestDeployer_ReportsServerVersionAndAuthKeyType(t *testing.T) {
	origDial := sshDial
	origNewSftp := newSftpClient
	origAgent := sshAgentGetter
	defer func() { sshDial = origDial; newSftpClient = origNewSftp; sshAgentGetter = origAgent }()

	_, privPEM, err := generateEd25519Key("test", "")
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	const version = "SSH-2.0-OpenSSH_9.6"
	keyRejected := false
	sshDial = func(_ context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
		if keyRejected {
			keyRejected = false
			return nil, fmt.Errorf("simulated system key dial failure")
		}
		return &versionedClient{version}, nil
	}
	newSftpClient = func(c sshClientIface) (sftpRaw, error) { return &mockSftp{}, nil }
	sshAgentGetter = func() agent.Agent { return agent.NewKeyring() }

	d, err := NewDeployerWithConfig("example.com", "user", security.FromString(privPEM), nil, testConfig())
	if err != nil {
		t.Fatalf("NewDeployerWithConfig: %v", err)
	}
	if d.ServerVersion() != version || d.AuthKeyType() != ssh.KeyAlgoED25519 {
		t.Fatalf("key login: version %q, key type %q", d.ServerVersion(), d.AuthKeyType())
	}
	d.Close()

	// After a fallback to the agent the accepted key is not known.
	keyRejected = true
	d, err = NewDeployerWithConfig("example.com", "user", security.FromString(privPEM), nil, testConfig())
	if err != nil {
		t.Fatalf("NewDeployerWithConfig with agent fallback: %v", err)
	}
	if d.ServerVersion() != version || d.AuthKeyType() != "" {
		t.Fatalf("agent login: version %q, key type %q", d.ServerVersion(), d.AuthKeyType())
	}
	d.Close()

	d, err = NewDeployerWithAuth("example.com", "user", []ssh.AuthMethod{ssh.Password("x")}, testConfig())
	if err != nil {
		t.Fatalf("NewDeployerWithAuth: %v", err)
	}
	if d.ServerVersion() != version || d.AuthKeyType() != "" {
		t.Fatalf("caller's auth methods: version %q, key type %q", d.ServerVersion(), d.AuthKeyType())
	}
	d.Close()

	// A connection that cannot tell reports nothing.
	if got := (&Deployer{}).ServerVersion(); got != "" {
		t.Fatalf("no connection: version %q", got)
	}
}

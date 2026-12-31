// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// mockSftp is a minimal sftpRaw implementation used in tests.
type mockSftp struct{}

func (m *mockSftp) Create(path string) (io.ReadWriteCloser, error) {
	return nil, fmt.Errorf("not implemented")
}
func (m *mockSftp) Stat(p string) (os.FileInfo, error)        { return nil, fmt.Errorf("not implemented") }
func (m *mockSftp) Mkdir(path string) error                   { return nil }
func (m *mockSftp) Chmod(path string, mode os.FileMode) error { return nil }
func (m *mockSftp) Remove(path string) error                  { return nil }
func (m *mockSftp) Rename(oldpath, newpath string) error      { return nil }
func (m *mockSftp) Open(path string) (io.ReadWriteCloser, error) {
	return nil, fmt.Errorf("not implemented")
}
func (m *mockSftp) Close() error { return nil }

// testConfig is the default config with a host key callback that accepts any key.
func testConfig() *ConnectionConfig {
	config := DefaultConnectionConfig()
	config.HostKeyCallback = func(string, net.Addr, ssh.PublicKey) error { return nil }
	return config
}

// generateEd25519Key returns an authorized_keys line and a PEM private key,
// encrypted when passphrase is set.
func generateEd25519Key(comment, passphrase string) (string, string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(priv, comment)
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, comment, []byte(passphrase))
	}
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))), string(pem.EncodeToMemory(block)), nil
}

func TestNewDeployer_RequiresHostKeyCallback(t *testing.T) {
	_, err := NewDeployerWithConfig("example.com", "user", security.FromString(""), nil, DefaultConnectionConfig())
	if err == nil || !strings.Contains(err.Error(), "host key verification") {
		t.Fatalf("expected missing host key callback error, got: %v", err)
	}
}

func TestNewDeployer_KeyFailureSurvivesMissingAgent(t *testing.T) {
	origDial, origAgent := sshDial, sshAgentGetter
	defer func() { sshDial, sshAgentGetter = origDial, origAgent }()

	_, priv, err := generateEd25519Key("test", "")
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	sshAgentGetter = func() agent.Agent { return nil }
	sshDial = func(context.Context, string, string, *ssh.ClientConfig) (sshClientIface, error) {
		return nil, fmt.Errorf("connection refused")
	}

	_, err = NewDeployerWithConfig("example.com", "user", security.FromString(priv), nil, testConfig())
	if err == nil || !strings.Contains(err.Error(), "connection refused") || !strings.Contains(err.Error(), "no authentication method") {
		t.Fatalf("expected the key's dial error and the missing agent, got: %v", err)
	}
}

func (m *mockSftp) Lstat(p string) (os.FileInfo, error) { return m.Stat(p) }

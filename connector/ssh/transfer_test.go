// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

type transferDeployer struct {
	content string
	closed  bool
}

func (d *transferDeployer) GetAuthorizedKeys() ([]byte, error) {
	return []byte(d.content), nil
}

func (d *transferDeployer) DeployAuthorizedKeys(content string) error {
	d.content = content
	return nil
}

func (d *transferDeployer) ServerVersion() string { return "" }

func (d *transferDeployer) AuthKeyType() string { return "" }

func (d *transferDeployer) Close() { d.closed = true }

func prepareTransferFixture(t *testing.T, verifyErr error) (*transferDeployer, connector.TransferPreparation, error) {
	t.Helper()
	data, _ := rotationFixture(t)
	remote := &transferDeployer{content: "# existing\nssh-ed25519 old source"}
	oldNewDeployer, oldAuth := newDeployer, newAuthDeployer
	t.Cleanup(func() { newDeployer, newAuthDeployer = oldNewDeployer, oldAuth })
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return remote, nil
	}
	newAuthDeployer = func(string, string, []ssh.AuthMethod, *transport.ConnectionConfig) (deployerClient, error) {
		if verifyErr != nil {
			return nil, verifyErr
		}
		return &transferDeployer{content: remote.content}, nil
	}
	progress := make(chan connector.Progress, 16)
	session, err := (&Connector{}).PrepareTransfer(context.Background(), data, connector.ConnectionData{
		User: "root", Host: "host.example", Port: 22,
	}, transferExpiry, nil, progress)
	return remote, session, err
}

var transferExpiry = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

func TestPrepareTransferCommit(t *testing.T) {
	remote, session, err := prepareTransferFixture(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	key := session.PrivateKey()
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if !strings.HasPrefix(remote.content, "# existing\nssh-ed25519 old source\n") ||
		!strings.Contains(remote.content, `expiry-time="20300102030405Z",`+sshInternalKeyOptions+" "+publicKey+" keymaster-transfer\n") {
		t.Fatalf("unexpected authorized_keys: %q", remote.content)
	}
	session.Commit()
	if !remote.closed || len(session.PrivateKey()) != 0 {
		t.Fatal("commit must close the connection and discard its copy of the key")
	}
}

func TestPrepareTransferAbort(t *testing.T) {
	remote, session, err := prepareTransferFixture(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Abort(); err != nil {
		t.Fatal(err)
	}
	if remote.content != "# existing\nssh-ed25519 old source" || !remote.closed {
		t.Fatalf("abort did not restore original file: %q", remote.content)
	}
}

func TestPrepareTransferVerificationFailure(t *testing.T) {
	remote, _, err := prepareTransferFixture(t, errors.New("login failed"))
	if err == nil || remote.content != "# existing\nssh-ed25519 old source" || !remote.closed {
		t.Fatalf("failed verification must restore original file: content=%q err=%v", remote.content, err)
	}
}

func TestPrepareTransferAbortPreservesConcurrentChanges(t *testing.T) {
	remote, session, err := prepareTransferFixture(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	remote.content += "another key\n"
	if err := session.Abort(); err != nil {
		t.Fatal(err)
	}
	if remote.content != "# existing\nssh-ed25519 old source\nanother key\n" || !remote.closed {
		t.Fatalf("abort must remove only the transfer key and keep concurrent changes: %q", remote.content)
	}
}

func TestPrepareTransferAbortWithoutTransferKey(t *testing.T) {
	remote, session, err := prepareTransferFixture(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	remote.content = "replaced by someone else\n"
	if err := session.Abort(); err != nil {
		t.Fatal(err)
	}
	if remote.content != "replaced by someone else\n" || !remote.closed {
		t.Fatalf("abort must not touch a file without the transfer key: %q", remote.content)
	}
}

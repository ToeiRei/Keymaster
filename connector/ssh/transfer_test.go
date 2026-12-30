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

func TestLegacyPathTransferKeepsPathAfterCommit(t *testing.T) {
	const path = "/home/.ssh/authorized_keys"
	for _, scenario := range []string{"commit", "cache save fails", "file mismatch"} {
		t.Run(scenario, func(t *testing.T) {
			data, publicKey := rotationFixture(t)
			data.AccountTags = []string{"authorized_keys_path:" + path}
			c := &Connector{}
			original := c.makeAuthorizedKeysAtPath(path, data.SystemKeySerial, hardening{}, publicKey, data.Records)
			legacy := data.Cache.(*cache)
			legacy.AuthorizedKeysHash = c.hashAuthorizedKeys(original)
			remoteFile := original
			if scenario == "file mismatch" {
				remoteFile += "unrecognized content\n"
			}
			host := stubRotation(t, remoteFile, nil)
			saveErr := errors.New("cache unavailable")
			var saved connector.Cache
			saves := 0
			data.SaveConfirmedCache = func(_ context.Context, confirmed connector.Cache) error {
				saves++
				if host.writes != 0 {
					t.Fatal("path must be saved before uploading the transfer key")
				}
				if scenario == "cache save fails" {
					return saveErr
				}
				saved = confirmed
				return nil
			}
			target := connector.ConnectionData{User: "root", Host: "host.example", Port: 22}
			session, err := c.PrepareTransfer(t.Context(), data, target, transferExpiry, nil, make(chan connector.Progress, 16))
			if scenario != "commit" {
				if err == nil || session != nil || host.writes != 0 || !host.closed {
					t.Fatalf("transfer = %v, writes = %d; want refusal before upload and connection closed", err, host.writes)
				}
				if scenario == "cache save fails" && (!errors.Is(err, saveErr) || saves != 1) ||
					scenario == "file mismatch" && saves != 0 {
					t.Fatalf("unexpected transfer error %v or save count %d", err, saves)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			session.Commit()
			confirmed, ok := saved.(*cache)
			if saves != 1 || !ok || confirmed.ManagedKeysPath == nil || *confirmed.ManagedKeysPath != path ||
				confirmed.AuthorizedKeysHash != legacy.AuthorizedKeysHash || legacy.ManagedKeysPath != nil {
				t.Fatalf("expected a copy of the old cache with its confirmed path, got %+v", saved)
			}
			if !strings.Contains(host.deployed, " keymaster-transfer\n") {
				t.Fatal("commit must leave the temporary key installed")
			}
			host.remote = []byte(host.deployed)
			host.authKeyType = ssh.KeyAlgoED25519
			data.Cache = confirmed
			if _, err := c.Deploy(t.Context(), data, target, nil, make(chan connector.Progress, 16)); err != nil {
				t.Fatalf("redeploy after reactivation: %v", err)
			}
			if host.deployed != original || saves != 1 {
				t.Fatal("redeploy must restore the managed file without re-saving the confirmed path")
			}
		})
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// stubRotation wires a fake old-key connection and a verifier connection. The
// verifier reads what the old connection wrote unless verifyErr is set.
func stubRotation(t *testing.T, original string, verifyErr error) *fakeSSHDeployer {
	t.Helper()
	old := &fakeSSHDeployer{remote: []byte(original)}

	oldNewDeployer, oldAuth := newDeployer, newAuthDeployer
	t.Cleanup(func() { newDeployer, newAuthDeployer = oldNewDeployer, oldAuth })
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return old, nil
	}
	newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, config *transport.ConnectionConfig) (deployerClient, error) {
		if verifyErr != nil {
			return nil, verifyErr
		}
		return &fakeSSHDeployer{remote: []byte(old.deployed)}, nil
	}
	return old
}

func rotationFixture(t *testing.T) (connector.DeployData, string) {
	t.Helper()
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _, err := publicKeyFromPrivateKey(privateKey, "")
	if err != nil {
		t.Fatal(err)
	}
	hostKey := testHostKey(t)
	stubHostKeyProbe(t, hostKey, nil)
	return connector.DeployData{
		Records:         []connector.DeployRecord{{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIexample", Comment: "alice"}},
		Secret:          &secret{PrivateKey: privateKey, PublicKey: publicKey},
		Cache:           &cache{KnownHost: marshalKnownHost(hostKey)},
		SystemKeySerial: 3,
	}, publicKey
}

func rotate(data connector.DeployData) (connector.Secret, connector.Cache, error) {
	progress := make(chan connector.Progress, 32)
	return (&Connector{}).RotateKey(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, progress)
}

func TestRotateKey(t *testing.T) {
	data, oldPublic := rotationFixture(t)
	original := "# original\n"
	old := stubRotation(t, original, nil)

	newSecret, newCache, err := rotate(data)
	if err != nil {
		t.Fatalf("RotateKey: %v", err)
	}

	s := newSecret.(*secret)
	if s.PublicKey == "" || s.PublicKey == oldPublic || s.PrivateKey == data.Secret.(*secret).PrivateKey {
		t.Fatalf("expected a fresh key pair, got %+v", s)
	}
	if !strings.Contains(old.deployed, s.PublicKey) || !strings.Contains(old.deployed, "alice") {
		t.Fatalf("deployed file must carry the new key and the records:\n%s", old.deployed)
	}
	if !strings.Contains(old.deployed, oldPublic+" "+sshRetiringKeyComment) {
		t.Fatalf("the old key must stay authorized until the new secret is stored:\n%s", old.deployed)
	}
	if !old.closed {
		t.Error("connection must be closed")
	}
	if got := newCache.(*cache); got.AuthorizedKeysHash != (&Connector{}).hashAuthorizedKeys(old.deployed) || got.KnownHost == "" {
		t.Fatalf("cache = %+v", got)
	}
}

func TestRotateKey_LeavesAccountDirtyUntilDeployed(t *testing.T) {
	data, _ := rotationFixture(t)
	stubRotation(t, "# original\n", nil)

	newSecret, newCache, err := rotate(data)
	if err != nil {
		t.Fatalf("RotateKey: %v", err)
	}
	data.Secret, data.Cache = newSecret, newCache
	clean, err := (&Connector{}).VerifyOffline(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if clean {
		t.Fatal("the account must be dirty while the old key is still on the target")
	}
}

func TestWithoutManagedBlock_DropsRetiringKey(t *testing.T) {
	c := &Connector{}
	content := c.withRetiringKey(c.makeAuthorizedKeys(1, "ssh-ed25519 NEW", nil), "ssh-ed25519 NEW", "ssh-ed25519 OLD")
	content += "ssh-ed25519 USER bob\n"

	remaining, removed := c.withoutManagedBlock(content, "ssh-ed25519 NEW")
	if !removed {
		t.Fatal("the system key must be removed")
	}
	if strings.Contains(remaining, "OLD") || !strings.Contains(remaining, "USER bob") {
		t.Fatalf("remaining = %q", remaining)
	}
}

func TestRotateKey_RestoresOriginalWhenNewKeyFails(t *testing.T) {
	data, _ := rotationFixture(t)
	original := "# original\n"
	old := stubRotation(t, original, errors.New("permission denied"))

	if _, _, err := rotate(data); err == nil {
		t.Fatal("expected RotateKey to fail")
	}
	if old.deployed != original {
		t.Fatalf("original file not restored, got %q", old.deployed)
	}
}

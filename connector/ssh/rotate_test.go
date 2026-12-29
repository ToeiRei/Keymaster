// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// stubRotation wires a fake old-key connection and a verifier connection. The
// verifier reads what the old connection wrote unless verifyErr is set. The
// target names every key type Keymaster generates among the algorithms it
// accepts unless a test stubs that after this.
func stubRotation(t *testing.T, original string, verifyErr error) *fakeSSHDeployer {
	t.Helper()
	old := &fakeSSHDeployer{remote: []byte(original)}
	accepted := make([]string, len(keyTypes))
	for i, keyType := range keyTypes {
		accepted[i] = keyType.algorithm
	}
	stubSigAlgs(t, accepted, nil)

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

func rotate(data connector.DeployData, keyType string) (connector.Secret, connector.Cache, error) {
	progress := make(chan connector.Progress, 32)
	return (&Connector{}).RotateKey(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, keyType, nil, progress)
}

func TestRotateKey(t *testing.T) {
	data, oldPublic := rotationFixture(t)
	original := "# original\n"
	old := stubRotation(t, original, nil)

	newSecret, newCache, err := rotate(data, "")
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

func TestRotateKey_KeyType(t *testing.T) {
	rsaPEM, err := os.ReadFile("../../testdata/ssh_host_rsa_key")
	if err != nil {
		t.Fatal(err)
	}
	generate := func(name string) *secret {
		t.Helper()
		keyType, err := rotatedKeyType(name, "")
		if err != nil {
			t.Fatal(err)
		}
		privatePEM, publicLine, _, err := newKeyPair(keyType)
		if err != nil {
			t.Fatal(err)
		}
		return &secret{PrivateKey: string(privatePEM), PublicKey: publicLine}
	}
	rsaPublic, _, err := publicKeyFromPrivateKey(string(rsaPEM), "")
	if err != nil {
		t.Fatal(err)
	}
	old := map[string]*secret{
		"ed25519":         generate("ed25519"),
		"ecdsa-p384":      generate("ecdsa-p384"),
		"ecdsa-p256":      generate("ecdsa-p256"),
		"mldsa44-ed25519": generate("mldsa44-ed25519"),
		"rsa":             {PrivateKey: string(rsaPEM), PublicKey: rsaPublic},
	}

	for _, tc := range []struct{ old, keyType, want string }{
		// without a choice the type stays
		{"ed25519", "", ssh.KeyAlgoED25519},
		{"ecdsa-p384", "", ssh.KeyAlgoECDSA384},
		{"mldsa44-ed25519", "", ssh.KeyAlgoMLDSA44Ed25519},
		{"rsa", "", ssh.KeyAlgoRSA},
		{"ecdsa-p256", "", ssh.KeyAlgoECDSA256},
		// a choice wins over the old type
		{"ed25519", "ecdsa-p384", ssh.KeyAlgoECDSA384},
		{"ed25519", "mldsa44-ed25519", ssh.KeyAlgoMLDSA44Ed25519},
		{"mldsa44-ed25519", "ed25519", ssh.KeyAlgoED25519},
		{"rsa", "ecdsa-p384", ssh.KeyAlgoECDSA384},
		{"ed25519", "rsa", ssh.KeyAlgoRSA},
		{"ed25519", "ecdsa-p256", ssh.KeyAlgoECDSA256},
	} {
		t.Run(tc.old+" to "+tc.keyType, func(t *testing.T) {
			data, _ := rotationFixture(t)
			data.Secret = old[tc.old]
			host := stubRotation(t, "# original\n", nil)

			newSecret, _, err := rotate(data, tc.keyType)
			if err != nil {
				t.Fatalf("RotateKey: %v", err)
			}
			s := newSecret.(*secret)
			if algorithm, _, _ := strings.Cut(s.PublicKey, " "); algorithm != tc.want {
				t.Fatalf("new key is %s, want %s", algorithm, tc.want)
			}
			if derived, _, err := publicKeyFromPrivateKey(s.PrivateKey, ""); err != nil || derived != s.PublicKey {
				t.Fatalf("stored private key does not match: %q, %v", derived, err)
			}
			if !strings.Contains(host.deployed, s.PublicKey) {
				t.Fatal("the new key is not on the host")
			}
		})
	}
}

func TestRotateKey_UnknownKeyType(t *testing.T) {
	data, _ := rotationFixture(t)
	host := stubRotation(t, "# original\n", nil)
	for _, keyType := range []string{"dsa", "ED25519", "ssh-ed25519", " "} {
		_, _, err := rotate(data, keyType)
		if err == nil || !strings.Contains(err.Error(), "ed25519, ecdsa-p384, ecdsa-p256, rsa, mldsa44-ed25519") {
			t.Fatalf("type %q: error = %v", keyType, err)
		}
	}
	if host.deployed != "" {
		t.Fatalf("the host must not be touched, got %q", host.deployed)
	}
}

func TestRotateKey_LeavesAccountDirtyUntilDeployed(t *testing.T) {
	data, _ := rotationFixture(t)
	stubRotation(t, "# original\n", nil)

	newSecret, newCache, err := rotate(data, "")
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
	old := strings.TrimSpace(testAuthorizedKeyLine(t, ""))
	content := c.withRetiringKey(c.makeAuthorizedKeys(1, hardening{}, "ssh-ed25519 NEW", nil), hardening{}, "ssh-ed25519 NEW", old)
	content += "ssh-ed25519 USER bob\n"

	remaining, removed := c.withoutManagedBlock(content, "ssh-ed25519 NEW")
	if !removed {
		t.Fatal("the system key must be removed")
	}
	if strings.Contains(remaining, old) || !strings.Contains(remaining, "USER bob") {
		t.Fatalf("remaining = %q", remaining)
	}
}

func TestRotateKey_RestoresOriginalWhenNewKeyFails(t *testing.T) {
	data, _ := rotationFixture(t)
	original := "# original\n"
	old := stubRotation(t, original, errors.New("permission denied"))

	if _, _, err := rotate(data, ""); err == nil {
		t.Fatal("expected RotateKey to fail")
	}
	if old.deployed != original {
		t.Fatalf("original file not restored, got %q", old.deployed)
	}
}

func TestLegacyPathRotationRollbackUsesRotatedFileCache(t *testing.T) {
	const keyPath = "/home/.ssh/authorized_keys"
	data, oldPublic := rotationFixture(t)
	data.AccountTags = []string{"authorized_keys_path:" + keyPath}
	c := &Connector{}
	original := c.makeAuthorizedKeysAtPath(keyPath, data.SystemKeySerial, hardening{}, oldPublic, data.Records)
	data.Cache.(*cache).AuthorizedKeysHash = c.hashAuthorizedKeys(original)
	target := stubRotation(t, original, nil)

	rotating := data
	rotating.SystemKeySerial++
	newSecret, rotatedCache, err := rotate(rotating, "")
	if err != nil {
		t.Fatal(err)
	}
	target.remote = []byte(target.deployed)
	target.authKeyType = "ssh-ed25519"
	connection := connector.ConnectionData{Host: "host.example", User: "root", Port: 22}
	deploy := func() (connector.Cache, error) {
		return c.Deploy(t.Context(), data, connection, nil, make(chan connector.Progress, 32))
	}
	if _, err := deploy(); err == nil || target.writes != 1 {
		t.Fatalf("stale cache should refuse to overwrite the rotated file: %v, writes = %d", err, target.writes)
	}

	data.Cache = rotatedCache
	restored, err := deploy()
	if err != nil {
		t.Fatalf("restore the original secret using the rotation cache: %v", err)
	}
	if strings.Contains(target.deployed, newSecret.(*secret).PublicKey) || target.deployed != original {
		t.Fatal("rollback did not restore the original key file")
	}
	got := restored.(*cache)
	if got.ManagedKeysPath == nil || *got.ManagedKeysPath != keyPath || got.AuthorizedKeysHash != c.hashAuthorizedKeys(original) {
		t.Fatal("rollback did not return the restored path and hash")
	}
}

func TestLegacyPathRotationCanRedeployAfterFailedRestore(t *testing.T) {
	const keyPath = "/home/.ssh/authorized_keys"
	for _, failSave := range []bool{false, true} {
		name := "failed restore"
		if failSave {
			name = "failed cache save"
		}
		t.Run(name, func(t *testing.T) {
			data, oldPublic := rotationFixture(t)
			data.AccountTags = []string{"authorized_keys_path:" + keyPath}
			c := &Connector{}
			original := c.makeAuthorizedKeysAtPath(keyPath, data.SystemKeySerial, hardening{}, oldPublic, data.Records)
			legacy := data.Cache.(*cache)
			legacy.AuthorizedKeysHash = c.hashAuthorizedKeys(original)
			host := stubRotation(t, original, errors.New("new key refused"))
			host.failWrite = 2
			saveErr := errors.New("cache unavailable")
			var saved connector.Cache
			rotating := data
			rotating.SystemKeySerial++
			rotating.SaveConfirmedCache = func(_ context.Context, confirmed connector.Cache) error {
				if host.writes != 0 {
					t.Fatal("path confirmation must be saved before writing to the host")
				}
				if failSave {
					return saveErr
				}
				saved = confirmed
				return nil
			}

			fresh, _, err := rotate(rotating, "")
			if failSave {
				if !errors.Is(err, saveErr) || host.writes != 0 {
					t.Fatalf("rotation = %v, writes = %d; want cache error and no writes", err, host.writes)
				}
				return
			}
			if err == nil || fresh != nil || host.writes != 2 {
				t.Fatalf("rotation = %v, writes = %d; want failure after restore attempt", err, host.writes)
			}
			if saved == nil || legacy.ManagedKeysPath != nil {
				t.Fatal("rotation must save a copy of the confirmed path")
			}
			confirmed := saved.(*cache)
			if confirmed.ManagedKeysPath == nil || *confirmed.ManagedKeysPath != keyPath ||
				confirmed.AuthorizedKeysHash != legacy.AuthorizedKeysHash {
				t.Fatal("saved cache must bind the confirmed path and retain the original hash")
			}

			host.remote = []byte(host.deployed)
			stubVerifier(t, host, nil)
			data.Cache = saved
			connection := connector.ConnectionData{Host: "host.example", User: "root", Port: 22}
			if _, err := c.Deploy(t.Context(), data, connection, nil, make(chan connector.Progress, 32)); err != nil {
				t.Fatalf("redeploy with the original key: %v", err)
			}
			if host.deployed != original {
				t.Fatal("redeploy must restore the original key file")
			}
		})
	}
}

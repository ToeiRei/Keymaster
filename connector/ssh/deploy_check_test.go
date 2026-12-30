// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// errRefused is a target refusing the key; errOffline is a target that is not
// there.
var (
	errRefused = errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey]")
	errOffline = &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
)

// TestDeploy_ProvesTheLogin covers #160: deploy proves the login or restores.
func TestDeploy_ProvesTheLogin(t *testing.T) {
	data, publicKey := rotationFixture(t)
	systemKeyType, _, _ := strings.Cut(publicKey, " ")
	line := hardening{}.line(publicKey, sshInternalKeyComment)
	const original = "ssh-ed25519 AAAAoriginal someone\n"

	for _, tc := range []struct {
		name string
		// what the target holds and how the deploy logged in
		remote      string
		readErr     error
		authKeyType string
		// how the login check goes
		verifyErr error
		failWrite int
		// what should happen
		logins   int
		restored bool
		errKey   string
	}{
		{name: "first deploy proves the new line", remote: original, authKeyType: systemKeyType, logins: 1},
		{name: "line already there and just used", remote: "# header\n" + line + "\n", authKeyType: systemKeyType, logins: 0},
		{name: "line there but logged in through the agent", remote: line + "\n", authKeyType: "", logins: 1},
		{name: "refused key restores, no retry", remote: original, authKeyType: systemKeyType, verifyErr: errRefused, logins: 1, restored: true, errKey: "errors.connector.deploy_verify"},
		{name: "network error is retried once, then restores", remote: original, authKeyType: systemKeyType, verifyErr: errOffline, logins: 2, restored: true, errKey: "errors.connector.deploy_verify"},
		{name: "missing file is restored as empty", readErr: fmt.Errorf("failed to open remote file: %w", fs.ErrNotExist), authKeyType: systemKeyType, verifyErr: errRefused, logins: 1, restored: true, errKey: "errors.connector.deploy_verify"},
		{name: "refused key and failed restore", remote: original, authKeyType: systemKeyType, verifyErr: errRefused, failWrite: 2, logins: 1, errKey: "errors.connector.deploy_restore"},
		{name: "host gone after the write", remote: original, authKeyType: systemKeyType, verifyErr: errOffline, failWrite: 2, logins: 2, errKey: "errors.connector.deploy_unconfirmed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deployer := &fakeSSHDeployer{remote: []byte(tc.remote), readErr: tc.readErr, authKeyType: tc.authKeyType, failWrite: tc.failWrite}
			logins := stubVerifier(t, deployer, tc.verifyErr)
			oldNewDeployer := newDeployer
			t.Cleanup(func() { newDeployer = oldNewDeployer })
			newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
				return deployer, nil
			}

			newCache, err := (&Connector{}).Deploy(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, make(chan connector.Progress, 32))

			if *logins != tc.logins {
				t.Errorf("logins = %d, want %d", *logins, tc.logins)
			}
			if tc.errKey == "" {
				if err != nil {
					t.Fatalf("Deploy: %v", err)
				}
				if !strings.Contains(deployer.deployed, line) {
					t.Fatalf("system key line not written:\n%s", deployer.deployed)
				}
				if got := newCache.(*cache).LastSeen; tc.logins > 0 && (got == nil || got.AuthKeyType != systemKeyType) {
					t.Errorf("a proven login must record the system key's type, got %+v", got)
				}
				return
			}
			if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != tc.errKey {
				t.Fatalf("err = %v, want %s", err, tc.errKey)
			}
			if newCache != nil {
				t.Error("a failed deploy must not return a cache, so the account stays dirty")
			}
			if tc.restored && (deployer.writes != 2 || deployer.deployed != tc.remote) {
				t.Errorf("previous file not restored: %d writes, file %q", deployer.writes, deployer.deployed)
			}
		})
	}
}

// A drifted file on the check is not the network: no retry, restore.
func TestDeploy_CheckSeesAnotherFile(t *testing.T) {
	data, _ := rotationFixture(t)
	deployer := &fakeSSHDeployer{remote: []byte("old\n"), authKeyType: "ssh-rsa"}
	logins := stubVerifier(t, deployer, nil)
	oldAuth := newAuthDeployer
	newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, config *transport.ConnectionConfig) (deployerClient, error) {
		_, _ = oldAuth(addr, user, auth, config)
		return &fakeSSHDeployer{remote: []byte("something else\n")}, nil
	}
	oldNewDeployer := newDeployer
	t.Cleanup(func() { newDeployer = oldNewDeployer })
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return deployer, nil
	}

	_, err := (&Connector{}).Deploy(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, make(chan connector.Progress, 32))
	if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != "errors.connector.deploy_verify" {
		t.Fatalf("err = %v, want deploy_verify", err)
	}
	if *logins != 1 || deployer.deployed != "old\n" {
		t.Fatalf("logins = %d, file %q", *logins, deployer.deployed)
	}
}

func TestDeployVerifiesCustomPath(t *testing.T) {
	data, _ := rotationFixture(t)
	const keyPath = "/var/services/homes/ops/.ssh/authorized_keys"
	data.AccountTags = []string{"authorized_keys_path:" + keyPath}
	deployer := &fakeSSHDeployer{remote: []byte("old\n")}
	logins := stubVerifier(t, deployer, nil)
	oldDeployer, verifier := newDeployer, newAuthDeployer
	t.Cleanup(func() { newDeployer = oldDeployer })
	newDeployer = func(_ string, _ string, _ security.Secret, _ []byte, cfg *transport.ConnectionConfig) (deployerClient, error) {
		if cfg.AuthorizedKeysPath != keyPath {
			t.Errorf("deploy path = %q, want %q", cfg.AuthorizedKeysPath, keyPath)
		}
		return deployer, nil
	}
	newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, cfg *transport.ConnectionConfig) (deployerClient, error) {
		if cfg.AuthorizedKeysPath != keyPath {
			t.Errorf("verification path = %q, want %q", cfg.AuthorizedKeysPath, keyPath)
		}
		return verifier(addr, user, auth, cfg)
	}
	c := &Connector{}
	cache, err := c.Deploy(t.Context(), data, connector.ConnectionData{User: "ops", Host: "nas.example.org", Port: 22}, nil, make(chan connector.Progress, 32))
	if err != nil || *logins != 1 || !strings.Contains(deployer.deployed, "# Keymaster SFTP path: "+keyPath) {
		t.Fatalf("deploy: %v, login checks %d, deployed content %q", err, *logins, deployer.deployed)
	}
	data.Cache = cache
	ok, err := c.VerifyOffline(t.Context(), data)
	if err != nil || !ok {
		t.Fatalf("custom path should match its recorded deployment: %v, %v", ok, err)
	}
	data.AccountTags = nil
	ok, err = c.VerifyOffline(t.Context(), data)
	if err == nil || ok {
		t.Fatalf("changing the configured path should stop management: %v, %v", ok, err)
	}
}

func TestFirstVerifyWithDriftAllowsConfiguringCustomPath(t *testing.T) {
	data, _ := rotationFixture(t)
	deployer := &fakeSSHDeployer{remote: []byte("unmanaged keys\n")}
	old := newDeployer
	t.Cleanup(func() { newDeployer = old })
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return deployer, nil
	}
	c := &Connector{}
	ok, observed, err := c.Verify(t.Context(), data, connector.ConnectionData{User: "ops", Host: "nas.example.org", Port: 22}, nil, make(chan connector.Progress, 32))
	if err != nil || ok {
		t.Fatalf("Verify = %v, %v; want drift without an error", ok, err)
	}
	data.Cache = observed
	data.Secret.(*secret).AuthorizedKeysPath = "/home/Ops/.ssh/authorized_keys"
	cfg := transport.DefaultConnectionConfig()
	if err := configureKeyPath(cfg, data); err != nil || cfg.AuthorizedKeysPath != "/home/Ops/.ssh/authorized_keys" {
		t.Fatalf("custom path after an unmanaged observation = %q, %v", cfg.AuthorizedKeysPath, err)
	}
}

func TestDecommissionRemovesCustomPathMarker(t *testing.T) {
	c := &Connector{}
	const systemKey = "ssh-ed25519 AAAAsystem"
	const localComment = "# Local recovery key"
	content := c.makeAuthorizedKeysAtPath("/home/Ops/.ssh/authorized_keys", 1, hardening{}, systemKey, nil)
	remaining, removed := c.withoutManagedBlock(localComment+"\n"+content, systemKey)
	if !removed || remaining != localComment+"\n" {
		t.Fatalf("decommission left %q, removed = %v", remaining, removed)
	}
}

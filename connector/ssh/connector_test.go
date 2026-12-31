// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

type fakeSSHDeployer struct {
	deployed string
	closed   bool
	remote   []byte
	// writes counts DeployAuthorizedKeys calls.
	writes int
	// serverVersion and authKeyType are what the connection reports.
	serverVersion string
	authKeyType   string
	// readErr fails GetAuthorizedKeys; failWrite makes that write (counted
	// from 1) fail with an error and leave deployed as it was.
	readErr   error
	failWrite int
}

func (f *fakeSSHDeployer) ServerVersion() string { return f.serverVersion }

func (f *fakeSSHDeployer) AuthKeyType() string { return f.authKeyType }

func (f *fakeSSHDeployer) DeployAuthorizedKeys(content string) error {
	f.writes++
	if f.writes == f.failWrite {
		return errors.New("connection lost")
	}
	f.deployed = content
	return nil
}

func (f *fakeSSHDeployer) GetAuthorizedKeys() ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return f.remote, nil
}

func (f *fakeSSHDeployer) Close() {
	f.closed = true
}

// stubVerifier answers the login check after a deploy: with err, or with a
// connection that reads what was deployed through deployer.
func stubVerifier(t *testing.T, deployer *fakeSSHDeployer, err error) *int {
	t.Helper()
	logins := 0
	oldAuth, oldDelay := newAuthDeployer, verifyRetryDelay
	t.Cleanup(func() { newAuthDeployer, verifyRetryDelay = oldAuth, oldDelay })
	verifyRetryDelay = 0
	newAuthDeployer = func(string, string, []ssh.AuthMethod, *transport.ConnectionConfig) (deployerClient, error) {
		logins++
		if err != nil {
			return nil, err
		}
		return &fakeSSHDeployer{remote: []byte(deployer.deployed)}, nil
	}
	return &logins
}

func TestDeployVerifyCancellationBeforeRemoteIO(t *testing.T) {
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
	for _, operation := range []string{"deploy", "verify"} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			deployer := &fakeSSHDeployer{}
			old := newDeployer
			newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
				cancel()
				return deployer, nil
			}
			t.Cleanup(func() { newDeployer = old })
			data := connector.DeployData{
				Secret: &secret{PrivateKey: privateKey, PublicKey: publicKey},
				Cache:  &cache{KnownHost: marshalKnownHost(hostKey)},
			}
			progress := make(chan connector.Progress, 10)
			if operation == "deploy" {
				_, err = (&Connector{}).Deploy(ctx, data, connector.ConnectionData{Host: "host.example", Port: 22}, nil, progress)
			} else {
				_, _, err = (&Connector{}).Verify(ctx, data, connector.ConnectionData{Host: "host.example", Port: 22}, nil, progress)
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			if !deployer.closed || deployer.deployed != "" {
				t.Fatalf("connection not closed or deploy ran after cancellation: %+v", deployer)
			}
			for len(progress) > 0 {
				if p := <-progress; p.Progress >= 0.6 {
					t.Fatalf("remote IO started after cancellation: %+v", p)
				}
			}
		})
	}
}

func TestConnectorDeploy_WritesRenderedAuthorizedKeysToRemote(t *testing.T) {
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}

	publicKey, _, err := publicKeyFromPrivateKey(privateKey, "")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}

	hostKey := testHostKey(t)
	stubHostKeyProbe(t, hostKey, nil)

	deployer := &fakeSSHDeployer{}
	stubVerifier(t, deployer, nil)
	oldNewDeployer := newDeployer
	defer func() { newDeployer = oldNewDeployer }()

	newDeployer = func(host, user string, privateKey security.Secret, passphrase []byte, config *transport.ConnectionConfig) (deployerClient, error) {
		if host != "host.example:22" {
			t.Fatalf("unexpected host: %q", host)
		}
		if user != "alice" {
			t.Fatalf("unexpected user: %q", user)
		}
		if len(privateKey) == 0 {
			t.Fatal("expected private key secret to be passed through")
		}
		if config == nil {
			t.Fatal("expected connection config to be provided")
		}
		// The resolved host key has to be pinned on the config: the transport
		// refuses to connect without a host key callback.
		if config.HostKeyCallback == nil {
			t.Error("expected the resolved host key to be pinned on the connection config")
		} else {
			if err := config.HostKeyCallback("host.example:22", nil, hostKey); err != nil {
				t.Errorf("pinned callback rejected the resolved host key: %v", err)
			}
			if err := config.HostKeyCallback("host.example:22", nil, testHostKey(t)); err == nil {
				t.Error("pinned callback accepted a host key other than the resolved one")
			}
		}
		return deployer, nil
	}

	c := &Connector{}
	progress := make(chan connector.Progress)

	var (
		newCache  connector.Cache
		deployErr error
	)
	go func() {
		defer close(progress)
		newCache, deployErr = c.Deploy(context.Background(), connector.DeployData{
			Records: []connector.DeployRecord{{
				Algorithm: "ssh-ed25519",
				Data:      "AAAAC3NzaC1lZDI1NTE5AAAAIexample",
				Comment:   "alice@example",
			}},
			Secret:          &secret{PrivateKey: privateKey, PublicKey: publicKey},
			Cache:           &cache{KnownHost: marshalKnownHost(hostKey)},
			SystemKeySerial: 7,
		}, connector.ConnectionData{User: "alice", Host: "host.example", Port: 22}, nil, progress)
	}()

	var sawDone bool
	for progressUpdate := range progress {
		if progressUpdate.Status.String() == i18n.T("connector.status.done") {
			sawDone = true
		}
	}
	if deployErr != nil {
		t.Fatalf("Deploy returned error: %v", deployErr)
	}
	if !sawDone {
		t.Fatal("expected final progress update after deploy")
	}
	if newCache == nil || newCache.(*cache).AuthorizedKeysHash == "" {
		t.Fatal("expected Deploy to return a non-empty authorized_keys hash")
	}
	if got := newCache.(*cache).KnownHost; got != marshalKnownHost(hostKey) {
		t.Fatalf("expected Deploy to carry the known host forward, got %q", got)
	}
	if deployer.closed == false {
		t.Fatal("expected deployer to be closed")
	}

	want := c.makeAuthorizedKeys(7, hardening{}, publicKey, []connector.DeployRecord{{
		Algorithm: "ssh-ed25519",
		Data:      "AAAAC3NzaC1lZDI1NTE5AAAAIexample",
		Comment:   "alice@example",
	}})
	if deployer.deployed != want {
		t.Fatalf("unexpected authorized_keys payload\n got: %q\nwant: %q", deployer.deployed, want)
	}
}

// TestConnectorHostKeyTrust covers what Deploy and Verify do with the user's
// answer to an untrusted host key: trusting writes the new key into the cache
// they return, allowing once leaves the cache as it was, and refusing stops the
// operation before it ever connects.
func TestConnectorHostKeyTrust(t *testing.T) {
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}
	publicKey, _, err := publicKeyFromPrivateKey(privateKey, "")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}
	hostKey := testHostKey(t)
	stale := marshalKnownHost(testHostKey(t))

	operations := map[string]func(*Connector, connector.DeployData, connector.UserRequester, chan<- connector.Progress) (connector.Cache, error){
		"deploy": func(c *Connector, deployData connector.DeployData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
			return c.Deploy(context.Background(), deployData, connector.ConnectionData{User: "alice", Host: "host.example", Port: 22}, requester, progress)
		},
		"verify": func(c *Connector, deployData connector.DeployData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
			_, newCache, err := c.Verify(context.Background(), deployData, connector.ConnectionData{User: "alice", Host: "host.example", Port: 22}, requester, progress)
			return newCache, err
		},
	}

	for operation, run := range operations {
		for _, tc := range []struct {
			name        string
			choice      int
			want        string
			wantErr     bool
			wantConnect bool
		}{
			{"trust", hostKeyTrust, marshalKnownHost(hostKey), false, true},
			{"allow once", hostKeyAllowOnce, stale, false, true},
			{"refuse", -1, "", true, false},
		} {
			t.Run(operation+" "+tc.name, func(t *testing.T) {
				stubHostKeyProbe(t, hostKey, nil)

				connected := false
				deployer := &fakeSSHDeployer{}
				stubVerifier(t, deployer, nil)
				oldNewDeployer := newDeployer
				defer func() { newDeployer = oldNewDeployer }()
				newDeployer = func(_, _ string, _ security.Secret, _ []byte, config *transport.ConnectionConfig) (deployerClient, error) {
					if err := config.HostKeyCallback("", nil, hostKey); err != nil {
						return nil, err
					}
					connected = true
					return deployer, nil
				}

				requester := &fakeUserRequester{choice: tc.choice}
				progress := make(chan connector.Progress)

				var (
					newCache connector.Cache
					opErr    error
					data     = connector.DeployData{Records: nil, Secret: &secret{PrivateKey: privateKey, PublicKey: publicKey}, Cache: &cache{AuthorizedKeysHash: "stalehash", KnownHost: stale}, SystemKeySerial: 7}
				)
				go func() {
					defer close(progress)
					newCache, opErr = run(&Connector{}, data, requester, progress)
				}()
				for range progress { //nolint:revive // drain the progress channel
				}

				if tc.wantErr {
					if opErr == nil {
						t.Fatalf("expected %s to abort on a refused host key", operation)
					}
				} else if opErr != nil {
					t.Fatalf("%s returned error: %v", operation, opErr)
				}
				if connected != tc.wantConnect {
					t.Fatalf("connected = %v, want %v", connected, tc.wantConnect)
				}
				if tc.wantErr {
					return
				}
				if got := newCache.(*cache).KnownHost; got != tc.want {
					t.Fatalf("known host = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestWithoutManagedBlock(t *testing.T) {
	const sysKey = "AAAAsystem"
	managed := "# Keymaster Managed Keys (Serial: 3)\n# Managed Key Fingerprint: x\n# Payload Hash: y\n# Verify: z\n" +
		sshInternalKeyOptions + " ssh-ed25519 " + sysKey + " do not remove\n"

	tests := []struct {
		name        string
		in          string
		want        string
		wantRemoved bool
	}{
		{"keeps user keys", managed + "ssh-ed25519 AAAAuser bob\n", "ssh-ed25519 AAAAuser bob\n", true},
		{"only managed block leaves empty file", managed, "", true},
		{"crlf", "ssh-ed25519 AAAAuser bob\r\n" + managed, "ssh-ed25519 AAAAuser bob\n", true},
		{"absent is a no-op", "ssh-ed25519 AAAAuser bob\n", "ssh-ed25519 AAAAuser bob\n", false},
	}
	c := &Connector{}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, removed := c.withoutManagedBlock(tc.in, "ssh-ed25519 "+sysKey)
			if got != tc.want || removed != tc.wantRemoved {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, removed, tc.want, tc.wantRemoved)
			}
		})
	}
}

func TestConnectorDecommission(t *testing.T) {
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

	run := func(remote string) *fakeSSHDeployer {
		deployer := &fakeSSHDeployer{remote: []byte(remote)}
		old := newDeployer
		t.Cleanup(func() { newDeployer = old })
		newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
			return deployer, nil
		}
		progress := make(chan connector.Progress, 16)
		err := (&Connector{}).Decommission(context.Background(), connector.DeployData{
			Secret: &secret{PrivateKey: privateKey, PublicKey: publicKey},
			Cache:  &cache{KnownHost: marshalKnownHost(hostKey)},
		}, connector.ConnectionData{User: "alice", Host: "host.example", Port: 22}, nil, progress)
		if err != nil {
			t.Fatalf("Decommission: %v", err)
		}
		if !deployer.closed {
			t.Error("connection not closed")
		}
		return deployer
	}

	remote := (&Connector{}).makeAuthorizedKeys(1, hardening{}, publicKey, []connector.DeployRecord{{Algorithm: "ssh-ed25519", Data: "AAAAuser", Comment: "bob"}})
	d := run(remote)
	if d.deployed == "" || strings.Contains(d.deployed, publicKey) || !strings.Contains(d.deployed, "AAAAuser") {
		t.Fatalf("unexpected remaining content: %q", d.deployed)
	}

	if d := run("ssh-ed25519 AAAAuser bob\n"); d.deployed != "" {
		t.Fatalf("expected no write when already decommissioned, got %q", d.deployed)
	}
}

func generateTestPrivateKeyPEM() (string, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	der := x509.MarshalPKCS1PrivateKey(privateKey)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
	return string(pem.EncodeToMemory(block)), nil
}

func generateEncryptedTestPrivateKeyPEM(passphrase string) (string, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(privateKey, "", []byte(passphrase))
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(block)), nil
}

func TestLegacyPathDeploySavesConfirmationBeforeUpload(t *testing.T) {
	const path = "/home/.ssh/authorized_keys"
	for _, scenario := range []string{"failed restore", "failed final cache save", "failed confirmation save"} {
		t.Run(scenario, func(t *testing.T) {
			data, publicKey := rotationFixture(t)
			data.AccountTags = []string{"authorized_keys_path:" + path}
			c := &Connector{}
			original := c.makeAuthorizedKeysAtPath(path, data.SystemKeySerial, hardening{}, publicKey, nil)
			legacy := data.Cache.(*cache)
			legacy.AuthorizedKeysHash = c.hashAuthorizedKeys(original)
			host := stubRotation(t, original, nil)
			if scenario == "failed restore" {
				host.failWrite = 2
				stubVerifier(t, host, errors.New("login refused"))
			}

			saveErr := errors.New("cache unavailable")
			var saved connector.Cache
			data.SaveConfirmedCache = func(_ context.Context, confirmed connector.Cache) error {
				if host.writes != 0 {
					t.Fatal("confirmation must be saved before the first upload")
				}
				if scenario == "failed confirmation save" {
					return saveErr
				}
				saved = confirmed
				return nil
			}
			connection := connector.ConnectionData{Host: "host.example", User: "root", Port: 22}
			deploy := func(data connector.DeployData) (connector.Cache, error) {
				return c.Deploy(t.Context(), data, connection, nil, make(chan connector.Progress, 32))
			}

			result, err := deploy(data)
			switch scenario {
			case "failed confirmation save":
				if !errors.Is(err, saveErr) || host.writes != 0 {
					t.Fatalf("deploy = %v, writes = %d; want cache error and no upload", err, host.writes)
				}
				return
			case "failed restore":
				if err == nil || result != nil || host.writes != 2 {
					t.Fatalf("deploy = %v, writes = %d; want failure after attempted restore", err, host.writes)
				}
			case "failed final cache save":
				// Discard the final cache to model a database write failure.
				if err != nil || result == nil || host.writes != 1 {
					t.Fatalf("deploy = %v, writes = %d; want successful upload", err, host.writes)
				}
			}

			confirmed, ok := saved.(*cache)
			if !ok || confirmed.ManagedKeysPath == nil || *confirmed.ManagedKeysPath != path ||
				confirmed.AuthorizedKeysHash != legacy.AuthorizedKeysHash || legacy.ManagedKeysPath != nil {
				t.Fatalf("expected a copy of the old cache with the confirmed path, got %+v", saved)
			}
			if host.deployed == original {
				t.Fatal("expected the updated file to remain on the host")
			}

			host.remote = []byte(host.deployed)
			stubVerifier(t, host, nil)
			data.Cache = saved
			data.Records = nil // The rules changed again before the retry.
			if _, err := deploy(data); err != nil {
				t.Fatalf("redeploy with saved path: %v", err)
			}
			if host.deployed != original {
				t.Fatal("retry did not deploy the current rules")
			}
		})
	}
}

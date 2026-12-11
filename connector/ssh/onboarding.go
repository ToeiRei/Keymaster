// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"sync"
	"unsafe"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// newAuthDeployer connects with an explicit set of auth methods. It is a seam
// so tests can run onboarding without a network.
var newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, config *transport.ConnectionConfig) (deployerClient, error) {
	return transport.NewDeployerWithAuth(addr, user, auth, config)
}

// bootstrapAuthMethods turns temporary credentials into auth methods in the
// order agent, private key, password. The password methods read the caller's
// byte slice in place instead of copying it into an immutable string, so
// wiping the slice after the handshake really erases it.
func bootstrapAuthMethods(creds *connector.BootstrapCredentials) ([]ssh.AuthMethod, error) {
	if creds == nil {
		return nil, i18n.NewError("errors.connector.no_bootstrap_credentials")
	}

	var methods []ssh.AuthMethod
	if creds.UseAgent {
		if agentAuth := transport.AgentAuthMethod(); agentAuth != nil {
			methods = append(methods, agentAuth)
		}
	}

	if len(creds.PrivateKey) > 0 {
		signer, err := ssh.ParsePrivateKey(creds.PrivateKey)
		if _, ok := err.(*ssh.PassphraseMissingError); ok {
			if len(creds.Passphrase) == 0 {
				return nil, i18n.NewError("errors.connector.passphrase_required")
			}
			signer, err = ssh.ParsePrivateKeyWithPassphrase(creds.PrivateKey, creds.Passphrase)
		}
		if err != nil {
			return nil, i18n.WrapError(err, "errors.connector.parse_private_key")
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}

	if len(creds.Password) > 0 {
		password := creds.Password
		view := func() string { return unsafe.String(unsafe.SliceData(password), len(password)) }
		methods = append(methods,
			ssh.PasswordCallback(func() (string, error) { return view(), nil }),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = view()
				}
				return answers, nil
			}),
		)
	}

	if len(methods) == 0 {
		return nil, i18n.NewError("errors.connector.no_bootstrap_credentials")
	}
	return methods, nil
}

// newKeyPair generates an unencrypted ed25519 key: the PEM private key, the
// public key in authorized_keys format without a trailing newline, and a signer
// for it.
func newKeyPair() (privatePEM []byte, publicLine string, signer ssh.Signer, err error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	sshPublicKey, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	signer, err = ssh.NewSignerFromKey(privateKey)
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	return pem.EncodeToMemory(block), strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(sshPublicKey)), "\n"), signer, nil
}

// NewBootstrapKey implements [connector.Connector]. The line carries the same
// restrictions as the system key, so a pasted bootstrap key can do nothing but
// SFTP until onboarding replaces it.
func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	privatePEM, publicLine, _, err := newKeyPair()
	if err != nil {
		return nil, "", err
	}
	return privatePEM, sshInternalKeyOptions + " " + publicLine + " keymaster-bootstrap", nil
}

// BeginOnboarding implements [connector.Connector].
func (c *Connector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	defer credentials.Zero()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	auth, err := bootstrapAuthMethods(credentials)
	if err != nil {
		return nil, err
	}

	config := transport.DefaultConnectionConfig()
	addr := canonicalSSHAddress(connectionData.Host, connectionData.Port)

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	hostKey, knownHost, err := resolveKnownHost(addr, knownHostOf(known), userRequester, config.ConnectionTimeout)
	if err != nil {
		return nil, err
	}
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	client, err := newAuthDeployer(addr, connectionData.User, auth, config)
	if err != nil {
		return nil, i18n.WrapError(err, "errors.connector.connect", connectionData.User, addr)
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.reading_keys")}
	remote, err := client.GetAuthorizedKeys()
	if err != nil {
		client.Close()
		return nil, i18n.WrapError(err, "errors.connector.read_keys")
	}

	records, skipped := parseExistingKeys(string(remote))
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return &onboardingSession{
		connector: c,
		client:    client,
		addr:      addr,
		user:      connectionData.User,
		hostKey:   hostKey,
		knownHost: knownHost,
		original:  string(remote),
		records:   records,
		skipped:   skipped,
	}, nil
}

// parseExistingKeys splits a remote authorized_keys into keys that can be
// carried over and lines that cannot. Comments, blank lines and Keymaster's
// own system key line are ignored. A key with options is skipped, not imported
// without them: dropping a restriction would silently widen its access.
func parseExistingKeys(content string) (records []connector.DeployRecord, skipped []string) {
	seen := map[string]bool{}
	for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, sshInternalKeyOptions) {
			continue
		}
		pub, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(trimmed))
		if err != nil || len(options) > 0 {
			skipped = append(skipped, trimmed)
			continue
		}
		record := connector.DeployRecord{
			Algorithm: pub.Type(),
			Data:      base64.StdEncoding.EncodeToString(pub.Marshal()),
			Comment:   comment,
		}
		if id := record.Algorithm + " " + record.Data; !seen[id] {
			seen[id] = true
			records = append(records, record)
		}
	}
	return records, skipped
}

type onboardingSession struct {
	mu        sync.Mutex
	connector *Connector
	client    deployerClient
	addr      string
	user      string
	hostKey   ssh.PublicKey
	knownHost string
	original  string
	records   []connector.DeployRecord
	skipped   []string
	closed    bool
}

// implements [connector.OnboardingSession]
var _ connector.OnboardingSession = (*onboardingSession)(nil)

func (s *onboardingSession) ExistingKeys() []connector.DeployRecord {
	return append([]connector.DeployRecord(nil), s.records...)
}

func (s *onboardingSession) Skipped() []string {
	return append([]string(nil), s.skipped...)
}

func (s *onboardingSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (s *onboardingSession) closeLocked() {
	if s.closed {
		return
	}
	s.closed = true
	s.client.Close()
}

func (s *onboardingSession) Complete(ctx context.Context, records []connector.DeployRecord, systemKeySerial int, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.closeLocked()
	if s.closed {
		return nil, nil, i18n.NewError("errors.connector.onboarding_closed")
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.generating_key")}
	privatePEM, publicLine, signer, err := newKeyPair()
	if err != nil {
		return nil, nil, err
	}
	newSecret := &secret{PrivateKey: string(privatePEM), PublicKey: publicLine}
	content := s.connector.makeAuthorizedKeys(systemKeySerial, newSecret.PublicKey, records)

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.uploading_keys")}
	if err := s.client.DeployAuthorizedKeys(content); err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.verifying_login")}
	if err := s.connector.verifyKeyLogin(s.addr, s.user, s.hostKey, signer, content); err != nil {
		progress <- connector.Progress{Progress: 0.8, Status: i18n.Text("connector.status.restoring_keys")}
		if restoreErr := s.client.DeployAuthorizedKeys(s.original); restoreErr != nil {
			return nil, nil, i18n.WrapError(restoreErr, "errors.connector.onboarding_restore", err)
		}
		return nil, nil, i18n.WrapError(err, "errors.connector.onboarding_verify")
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return newSecret, &cache{s.connector.hashAuthorizedKeys(content), s.knownHost}, nil
}

// verifyKeyLogin proves a new key works, on a second connection, before the
// connection holding the old credentials is let go. It also checks that the
// file on the host is what was written.
func (c *Connector) verifyKeyLogin(addr, user string, hostKey ssh.PublicKey, signer ssh.Signer, expected string) error {
	config := transport.DefaultConnectionConfig()
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)

	verifier, err := newAuthDeployer(addr, user, []ssh.AuthMethod{ssh.PublicKeys(signer)}, config)
	if err != nil {
		return err
	}
	defer verifier.Close()

	remote, err := verifier.GetAuthorizedKeys()
	if err != nil {
		return err
	}
	if c.hashAuthorizedKeys(string(remote)) != c.hashAuthorizedKeys(expected) {
		return i18n.NewError("errors.connector.drift")
	}
	return nil
}

// knownHostOf returns the first host key pinned by one of the caches, so a
// target already reached by another account is checked against it.
func knownHostOf(known []connector.Cache) string {
	for _, k := range known {
		if c, ok := k.(*cache); ok && strings.TrimSpace(c.KnownHost) != "" {
			return c.KnownHost
		}
	}
	return ""
}

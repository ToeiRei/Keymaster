// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/sshagent"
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
	switch {
	case creds.UseAgent && creds.Agent != nil:
		methods = append(methods, ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			return sshagent.Signers(creds.Agent)
		}))
	case creds.UseAgent:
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

// NewBootstrapKey implements [connector.Connector]. The line carries the same
// restrictions as the system key, so a pasted bootstrap key can do nothing but
// SFTP until onboarding replaces it.
func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	privatePEM, publicLine, _, err := newKeyPair(keyTypes[0])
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
	config.Context = ctx
	if credentials.UseAgent {
		config.LoginTimeout = transport.AgentLoginTimeout
	}
	addr, err := canonicalSSHAddress(connectionData.Host, connectionData.Port)
	if err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	client, hostKey, knownHost, err := connectKnownHost(ctx, addr, connectionData.User, knownHostOf(known), userRequester, config, func() (deployerClient, error) {
		progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
		return newAuthDeployer(addr, connectionData.User, auth, config)
	})
	if err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.reading_keys")}
	remote, err := client.GetAuthorizedKeys()
	if err != nil {
		client.Close()
		return nil, i18n.WrapError(err, "errors.connector.read_keys")
	}

	records, skipped := parseExistingKeys(string(remote))
	// A probe that fails says as little about the target as a missing list.
	algs, _ := sigAlgsProbe(ctx, addr, hostKey, config.ConnectionTimeout)
	sources := keySourcesOf(client, connectionData.User, "", "").sanitized()
	if sources != nil && sources.broken {
		// a file on a stuck mount is no reason not to onboard the host
		client.Close()
		if client, err = newAuthDeployer(addr, connectionData.User, auth, config); err != nil {
			return nil, i18n.WrapError(err, "errors.connector.connect", connectionData.User, addr)
		}
	}
	follow(context.Background(), client) // the session outlives this call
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
		algs:      algs,
		sources:   sources,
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
		// Keymaster's own lines are dropped; an ambiguous one goes to the review.
		ambiguous := err == nil && len(options) == 0 && comment == sshInternalKeyComment
		if isOwnLine(trimmed) && !ambiguous {
			continue
		}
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
	// algs is the server-sig-algs list, nil if the host sent none.
	algs []string
	// probe is what a host test found, nil without one.
	probe *probeResult
	// sources is where else the host takes keys from.
	sources *keySources
}

// implements [connector.OnboardingSession]
var _ connector.OnboardingSession = (*onboardingSession)(nil)

// *[onboardingSession] implements [connector.ProbingSession]
var _ connector.ProbingSession = (*onboardingSession)(nil)

// *[onboardingSession] implements [connector.OnboardingAdvisor]
var _ connector.OnboardingAdvisor = (*onboardingSession)(nil)

// Doubtful are plain keys commented "do not remove": maybe an old system key.
func (s *onboardingSession) Doubtful() []int {
	var doubtful []int
	for i, r := range s.records {
		if r.Comment == sshInternalKeyComment {
			doubtful = append(doubtful, i)
		}
	}
	return doubtful
}

// NewKey describes the key Complete would write now.
func (s *onboardingSession) NewKey() []connector.HostInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(s.newKeyLocked(), s.sources.hostInfo()...)
}

func (s *onboardingSession) newKeyLocked() []connector.HostInfo {
	info := func(key string, value fmt.Stringer) connector.HostInfo {
		return connector.HostInfo{i18n.Text("connector.ssh.newkey." + key), value}
	}
	if s.probe != nil && s.probe.Restriction == "" {
		return []connector.HostInfo{info("restriction", i18n.Text("connector.ssh.newkey.nothing_works"))}
	}
	line := s.newKeyLine()
	infos := []connector.HostInfo{
		info("type", i18n.RawText(s.newKeyType(s.algs).name)),
		info("restriction", i18n.RawText(line.describe())),
	}
	switch line.profile() {
	case profileRestricted:
		infos = append(infos, info("warning", i18n.Text("connector.ssh.newkey.warning_restricted")))
	case profilePlain:
		infos = append(infos, info("warning", i18n.Text("connector.ssh.newkey.warning_plain")))
	}
	return infos
}

// Probe is [Connector.ProbeHost] over the bootstrap connection.
func (s *onboardingSession) Probe(ctx context.Context, userRequester connector.UserRequester, progress chan<- connector.Progress) ([]connector.HostInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, i18n.NewError("errors.connector.onboarding_closed")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if userRequester == nil {
		return nil, i18n.NewError("errors.connector.probe_unattended")
	}
	outlast(ctx, s.client) // the onboarding goes on after a cancelled test
	defer follow(context.Background(), s.client)
	// A probe that fails says as little about the target as a missing list.
	algs, _ := sigAlgsProbe(ctx, s.addr, s.hostKey, transport.DefaultConnectionConfig().ConnectionTimeout)
	plan := planProbe(algs, s.client.AuthKeyType(), s.client.ServerVersion(), hardening{}, false)
	run := probeRun{
		c: s.connector, ctx: ctx, client: s.client, addr: s.addr, user: s.user,
		hostKey: s.hostKey, original: s.original, progress: progress, total: plan.logins(),
	}
	result, err := run.carryOut(plan, userRequester)
	if err != nil {
		return nil, err
	}
	s.probe, s.algs = result, algs
	last := seen(s.addr, s.client, s.client.AuthKeyType()).listing(algs)
	last.Probe = result
	return (&cache{LastSeen: last}).HostInfo(nil), nil
}

// newKeyType is the type of the account's key: the one Keymaster prefers among
// those a host test saw log in, else what the server's list allows.
func (s *onboardingSession) newKeyType(algs []string) keyType {
	if s.probe != nil {
		accepted := splitNames(s.probe.Accepted)
		for _, t := range keyTypes {
			if slices.Contains(accepted, t.name) {
				return t
			}
		}
	}
	return chooseKeyType(algs, s.client.AuthKeyType())
}

// newKeyLine is the tested line, else the family's, else the default.
func (s *onboardingSession) newKeyLine() hardening {
	if h, ok := s.probe.restriction(); ok {
		return h
	}
	if h, ok := hardeningFor(s.client.ServerVersion()); ok {
		return h
	}
	return hardening{}
}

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
	follow(ctx, s.client)
	if s.probe != nil && s.probe.Restriction == "" {
		// the test saw no key line work, so a guess would fail as well
		return nil, nil, i18n.NewError("errors.connector.probe_nothing_works", s.addr)
	}

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.generating_key")}
	newType := s.newKeyType(s.algs)
	privatePEM, publicLine, signer, err := newKeyPair(newType)
	if err != nil {
		return nil, nil, err
	}
	newSecret := &secret{PrivateKey: string(privatePEM), PublicKey: publicLine, Hardening: s.newKeyLine()}
	content := s.connector.makeAuthorizedKeys(systemKeySerial, newSecret.Hardening, newSecret.PublicKey, records)

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.uploading_keys")}
	if err := s.client.DeployAuthorizedKeys(content); err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.verifying_login")}
	if err := s.connector.verifyKeyLogin(ctx, s.addr, s.user, s.hostKey, signer, content, ""); err != nil {
		progress <- connector.Progress{Progress: 0.8, Status: i18n.Text("connector.status.restoring_keys")}
		if restoreErr := s.client.DeployAuthorizedKeys(s.original); restoreErr != nil {
			return nil, nil, i18n.WrapError(restoreErr, "errors.connector.onboarding_restore", err)
		}
		return nil, nil, i18n.WrapError(err, "errors.connector.onboarding_verify")
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	// The check above logged in with the new key, so the target accepts its type.
	last := seen(s.addr, s.client, newType.algorithm).listing(s.algs).taking(keySourcesOf(s.client, s.user, "", newSecret.PublicKey))
	last.Probe = s.probe
	return newSecret, &cache{AuthorizedKeysHash: s.connector.hashAuthorizedKeys(content), ManagedKeysPath: new(string), KnownHost: s.knownHost, LastSeen: last}, nil
}

// verifyKeyLogin proves a new key works, on a second connection, before the
// connection holding the old credentials is let go. It also checks that the
// file on the host is what was written.
func (c *Connector) verifyKeyLogin(ctx context.Context, addr, user string, hostKey ssh.PublicKey, signer ssh.Signer, expected, keyPath string) error {
	config := transport.DefaultConnectionConfig()
	config.Context = ctx
	config.AuthorizedKeysPath = keyPath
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

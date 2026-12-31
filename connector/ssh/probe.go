// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests which key types and restrictions a target accepts, with
// temporary keys.
package ssh

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// probePause is the pause before each test login, so a target that rate
// limits logins is not hammered; a seam for tests.
var probePause = time.Second

// probeConnect logs in with signer alone, never the agent; a seam for tests.
var probeConnect = func(ctx context.Context, addr, user string, hostKey ssh.PublicKey, signer ssh.Signer, keyPath string) (deployerClient, error) {
	config := transport.DefaultConnectionConfig()
	config.Context = ctx
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)
	config.AuthorizedKeysPath = keyPath
	return newAuthDeployer(addr, user, []ssh.AuthMethod{ssh.PublicKeys(signer)}, config)
}

// *[Connector] implements [connector.HostProber]
var _ connector.HostProber = (*Connector)(nil)

// probePlan is what a host test tries, worked out before anything is written.
type probePlan struct {
	// known is the type of the system key that just logged in, which needs no
	// test; nil if the login went through the agent.
	known *keyType
	// types are tested with one plain line each.
	types []keyType
	// notListed are left out by a server-sig-algs list that settles the
	// question, so they are not tried.
	notListed []keyType
	// restrictions are tried strongest first, until one works.
	restrictions []hardening
	// current is the account's own line if this login proved it works: the
	// test stops there.
	current *hardening
}

// logins is how many test logins the plan may take, each of which may fail.
func (p probePlan) logins() int { return len(p.types) + len(p.restrictions) }

// planProbe works out what to test; authKeyType is empty after an agent login.
func planProbe(algs []string, authKeyType, serverVersion string, current hardening, currentWorks bool) probePlan {
	var p probePlan
	if t, ok := keyTypeOf(authKeyType); ok {
		p.known = &t
	}
	for _, t := range keyTypes {
		if p.known != nil && t.algorithm == p.known.algorithm {
			continue
		}
		if settled, accepted := listsKeyType(algs, authKeyType, t.algorithm); settled && !accepted {
			p.notListed = append(p.notListed, t)
			continue
		}
		p.types = append(p.types, t)
	}
	if currentWorks {
		p.current = &current
	}
	if p.known == nil && len(p.types) == 0 {
		// no type to test restrictions with
		return p
	}
	for _, h := range restrictionCandidates(serverVersion) {
		if currentWorks && profileRank(h) >= profileRank(current) {
			break
		}
		p.restrictions = append(p.restrictions, h)
	}
	return p
}

// restrictionCandidates are the lines to try, strongest first. Non-standard
// servers are best effort: the user's call.
func restrictionCandidates(serverVersion string) []hardening {
	suggested, known := hardeningFor(serverVersion)
	if known && suggested.profile() == profilePlain {

		return []hardening{suggested}
	}
	paths := slices.Clone(sftpServerPaths)
	if known && suggested.profile() == profileSFTPServer {
		paths = slices.DeleteFunc(paths, func(p string) bool { return p == suggested.SFTPServerPath })
		paths = append([]string{suggested.SFTPServerPath}, paths...)
	}
	candidates := []hardening{{}}
	for _, path := range paths {
		candidates = append(candidates, hardening{profileSFTPServer, path})
	}
	return append(candidates, hardening{Profile: profileRestricted}, hardening{Profile: profilePlain})
}

// profileRank orders profiles, 0 the strongest.
func profileRank(h hardening) int { return slices.Index(hardeningProfiles, h.profile()) }

// ProbeHost implements [connector.HostProber]; its test keys exist only in memory.
func (c *Connector) ProbeHost(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if userRequester == nil {
		return nil, i18n.NewError("errors.connector.probe_unattended")
	}
	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return nil, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return nil, err
	}
	internalPublicKey, err := connectorSecret.publicKey()
	if err != nil {
		return nil, err
	}

	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return nil, err
	}
	addr, err := canonicalSSHAddress(connectionData.Host, connectionData.Port)
	if err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.05, Status: i18n.Text("connector.status.checking_host_key")}
	client, hostKey, knownHost, err := connectKnownHost(ctx, addr, connectionData.User, connectorCache.KnownHost, userRequester, config, func() (deployerClient, error) {
		progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.connecting")}
		return newDeployer(addr, connectionData.User, security.FromString(connectorSecret.PrivateKey), connectorSecret.passphraseBytes(), config)
	})
	if err != nil {
		return nil, err
	}
	defer client.Close()

	original, err := readOriginal(client)
	if err != nil {
		return nil, err
	}
	if err := c.checkLegacyKeyFile(connectorCache, config.AuthorizedKeysPath, original); err != nil {
		return nil, err
	}
	// A probe that fails says as little about the target as a missing list.
	algs, _ := sigAlgsProbe(ctx, addr, hostKey, config.ConnectionTimeout)
	authKeyType := client.AuthKeyType()
	currentWorks := !needsLoginCheck(authKeyType, original, connectorSecret.Hardening.line(internalPublicKey, sshInternalKeyComment))
	plan := planProbe(algs, authKeyType, client.ServerVersion(), connectorSecret.Hardening, currentWorks)

	run := probeRun{
		c: c, ctx: ctx, client: client, addr: addr, user: connectionData.User,
		hostKey: hostKey, original: original, progress: progress, total: plan.logins(),
		keyPath: config.AuthorizedKeysPath, cache: connectorCache, saveCache: deployData.SaveConfirmedCache,
	}
	result, err := run.carryOut(plan, userRequester)
	if err != nil {
		return nil, err
	}
	last := seen(addr, client, authKeyType).listing(algs)
	last.Probe = result
	last.taking(keySourcesOf(client, connectionData.User, config.AuthorizedKeysPath, loggedInWith(authKeyType, internalPublicKey)))
	return &cache{AuthorizedKeysHash: connectorCache.AuthorizedKeysHash, ManagedKeysPath: run.cache.ManagedKeysPath, KnownHost: knownHost, LastSeen: last}, nil
}

// carryOut asks if the plan needs logins, runs it and returns the result.
func (r *probeRun) carryOut(plan probePlan, userRequester connector.UserRequester) (*probeResult, error) {
	result := &probeResult{At: now().UTC().Truncate(time.Second)}
	if plan.logins() > 0 {
		if !confirmProbe(userRequester, r.addr, r.client.ServerVersion(), plan.logins()) {
			return nil, i18n.NewError("errors.connector.probe_cancelled")
		}
		if err := r.test(plan, result); err != nil {
			return nil, err
		}
	} else if plan.current != nil {
		result.restrictWith(*plan.current)
	}
	if plan.known != nil {
		result.Accepted = joinNames(append([]string{plan.known.name}, splitNames(result.Accepted)...))
	}
	result.NotListed = joinNames(keyTypeNames(plan.notListed))
	r.progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return result, nil
}

// confirmProbe asks before a test that may cost failed logins.
func confirmProbe(userRequester connector.UserRequester, addr, serverVersion string, logins int) bool {
	target := addr
	if version := cleanServerVersion(serverVersion); version != "" {
		target += " (" + version + ")"
	}
	question := i18n.Text("connector.ssh.probe.question", target, logins)
	return userRequester.RequestChoice(question, []fmt.Stringer{i18n.Text("connector.ssh.probe.run")}) == 0
}

// probeRun is one host test over the connection that holds the system key.
type probeRun struct {
	c              *Connector
	ctx            context.Context
	client         deployerClient
	addr           string
	user           string
	hostKey        ssh.PublicKey
	original       string
	progress       chan<- connector.Progress
	total          int
	done           int
	keyPath        string
	cache          *cache
	saveCache      func(context.Context, connector.Cache) error
	attemptedWrite bool
}

// probeKey is one temporary key and the line that authorizes it.
type probeKey struct {
	signer ssh.Signer
	line   string
}

// test runs the plan and records what it finds in result. The original file
// is put back whatever happens; a failed restore is the error that counts.
func (r *probeRun) test(plan probePlan, result *probeResult) error {
	err := r.try(plan, result)
	if r.attemptedWrite {
		if restoreErr := r.restore(); restoreErr != nil {
			return restoreErr
		}
	}
	return err
}

// try writes the test keys and logs in with them, see [probeRun.test].
func (r *probeRun) try(plan probePlan, result *probeResult) error {
	// Key types, each on a plain line: options some servers reject must not
	// decide whether a type is accepted.
	working := plan.known
	if len(plan.types) > 0 {
		keys, err := r.write(plan.types, func(int) hardening { return hardening{Profile: profilePlain} })
		if err != nil {
			return err
		}
		var accepted, refused []string
		for i, t := range plan.types {
			works, err := r.login(keys[i], i18n.Text("connector.status.testing_key_type", t.name))
			if err != nil {
				return err
			}
			if !works {
				refused = append(refused, t.name)
				continue
			}
			accepted = append(accepted, t.name)
			if working == nil {
				working = &plan.types[i]
			}
		}
		result.Accepted, result.Refused = joinNames(accepted), joinNames(refused)
	}

	// Restrictions, strongest first, with a type that logs in.
	if len(plan.restrictions) > 0 && working != nil {
		types := make([]keyType, len(plan.restrictions))
		for i := range types {
			types[i] = *working
		}
		keys, err := r.write(types, func(i int) hardening { return plan.restrictions[i] })
		if err != nil {
			return err
		}
		for i, h := range plan.restrictions {
			works, err := r.login(keys[i], i18n.Text("connector.status.testing_restriction", h.describe()))
			if err != nil {
				return err
			}
			if !works {
				continue
			}
			result.restrictWith(h)
			return nil
		}
	}
	if plan.current != nil {
		result.restrictWith(*plan.current)
	}
	return nil
}

// write generates a key of each type and writes the original file with their
// lines appended, the i-th restricted as keyLine(i) says.
func (r *probeRun) write(types []keyType, keyLine func(i int) hardening) ([]probeKey, error) {
	content := r.original
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	keys := make([]probeKey, len(types))
	for i, t := range types {
		_, publicLine, signer, err := newKeyPair(t)
		if err != nil {
			return nil, err
		}
		keys[i] = probeKey{signer, keyLine(i).line(publicLine, probeKeyComment)}
		content += keys[i].line + "\n"
	}
	r.progress <- connector.Progress{Progress: r.share(), Status: i18n.Text("connector.status.uploading_keys")}
	if !r.attemptedWrite {
		confirmed, err := saveConfirmedKeyPath(r.ctx, r.saveCache, r.cache, r.keyPath)
		if err != nil {
			return nil, err
		}
		r.cache = confirmed
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	before := r.attemptedWrite
	r.attemptedWrite = true
	if err := r.client.DeployAuthorizedKeys(content); err != nil {
		if errors.Is(err, context.Canceled) {
			r.attemptedWrite = before // cancelling only stops it before the file is replaced
		}
		return nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}
	return keys, nil
}

// login reports whether key logs in and reads the file over SFTP; it errors
// if the target stopped answering.
func (r *probeRun) login(key probeKey, status fmt.Stringer) (bool, error) {
	r.done++
	r.progress <- connector.Progress{Progress: r.share(), Status: status}
	select {
	case <-r.ctx.Done():
		return false, r.ctx.Err()
	case <-time.After(probePause):
	}
	tester, err := probeConnect(r.ctx, r.addr, r.user, r.hostKey, key.signer, r.keyPath)
	if err == nil {
		_, err = tester.GetAuthorizedKeys()
		tester.Close()
	}
	switch {
	case err == nil:
		return true, nil
	case r.ctx.Err() != nil:
		return false, r.ctx.Err()
	case transport.IsAuthenticationError(err) || probeAnswers(r.addr):
		return false, nil
	}
	return false, i18n.WrapError(err, "errors.connector.probe_unreachable", r.addr)
}

// probeAnswers tells whether the target still accepts connections and sends
// an SSH identification, without logging in. It is a seam for tests.
var probeAnswers = func(addr string) bool {
	timeout := transport.DefaultConnectionConfig().ConnectionTimeout
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	defer conn.Close() //nolint:errcheck // throwaway check connection
	_ = conn.SetDeadline(time.Now().Add(timeout))
	line, err := bufio.NewReader(io.LimitReader(conn, 256)).ReadString('\n')
	return err == nil && strings.HasPrefix(line, "SSH-")
}

// restore puts the original file back and checks that it is there.
func (r *probeRun) restore() error {
	r.progress <- connector.Progress{Progress: 0.95, Status: i18n.Text("connector.status.restoring_keys")}
	if err := r.client.DeployAuthorizedKeys(r.original); err != nil {
		return i18n.WrapError(err, "errors.connector.probe_restore")
	}
	remote, err := readOriginal(r.client)
	if err != nil {
		return i18n.WrapError(err, "errors.connector.probe_restore")
	}
	if r.c.hashAuthorizedKeys(remote) != r.c.hashAuthorizedKeys(r.original) {
		return i18n.WrapError(i18n.NewError("errors.connector.drift"), "errors.connector.probe_restore")
	}
	return nil
}

// share is the progress after the logins done so far.
func (r *probeRun) share() float64 { return 0.15 + 0.8*float64(r.done)/float64(max(r.total, 1)) }

func keyTypeNames(types []keyType) []string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = t.name
	}
	return names
}

// joinNames and splitNames store key type names as a comma separated list.
func joinNames(names []string) string { return strings.Join(names, ",") }

func splitNames(names string) []string {
	if names == "" {
		return nil
	}
	return strings.Split(names, ",")
}

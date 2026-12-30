// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// register Connector
func init() {
	connector.Register("ssh", &Connector{})
}

// sshInternalKeyOptions are the forced-command and restriction options prepended to the
// Keymaster system key line in authorized_keys. They confine the system key to
// SFTP-only access with no forwarding or PTY allocation.
const sshInternalKeyOptions = `command="internal-sftp",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty`
const sshInternalKeyComment = `do not remove`

// sshRetiringKeyComment marks the previous system key while a rotation is in
// progress; the next deploy drops it.
const sshRetiringKeyComment = `keymaster-rotating`

// globalKeyCommentPrefix is prepended to the comment of global keys in the
// deployed authorized_keys file so they can be identified as globally-assigned
// rather than account-specific.
const globalKeyCommentPrefix = "GLOBAL-KEY"

// expiryTimeLayout is the OpenSSH expiry-time timestamp layout. The trailing
// "Z" forces sshd to interpret the timestamp as UTC.
const expiryTimeLayout = "20060102150405"

type Connector struct{}

type deployerClient interface {
	DeployAuthorizedKeys(content string) error
	GetAuthorizedKeys() ([]byte, error)
	// ServerVersion is the identification string the target sent, unsanitized.
	ServerVersion() string
	// AuthKeyType is the type of the private key that logged in, or empty if
	// the login used another credential.
	AuthKeyType() string
	Close()
}

// connectionConfig is how to connect for a call with ctx.
func connectionConfig(ctx context.Context) *transport.ConnectionConfig {
	config := transport.DefaultConnectionConfig()
	config.Context = ctx
	if a := connector.AgentOf(ctx); a != nil {
		config.Agent = a
	}
	return config
}

// outlast is follow for a client that is needed after ctx.
func outlast(ctx context.Context, client deployerClient) {
	if o, ok := client.(interface{ Outlast(context.Context) }); ok {
		o.Outlast(ctx)
	}
}

// follow makes the end of ctx the end of the connection of client.
func follow(ctx context.Context, client deployerClient) {
	if f, ok := client.(interface{ Follow(context.Context) }); ok {
		f.Follow(ctx)
	}
}

var newDeployer = func(host, user string, privateKey security.Secret, passphrase []byte, config *transport.ConnectionConfig) (deployerClient, error) {
	return transport.NewDeployerWithConfig(host, user, privateKey, passphrase, config)
}

// *[Connector] implements [connector.Connector]
var _ connector.Connector = (*Connector)(nil)

func (c *Connector) Deploy(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return nil, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.rendering_keys")}
	internalPublicKey, err := connectorSecret.publicKey()
	if err != nil {
		return nil, err
	}

	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return nil, err
	}
	authorizedKeys := c.makeAuthorizedKeysAtPath(config.AuthorizedKeysPath, deployData.SystemKeySerial, connectorSecret.Hardening, internalPublicKey, deployData.Records)

	addr := canonicalSSHAddress(connectionData.Host, connectionData.Port)

	progress <- connector.Progress{Progress: 0.2, Status: i18n.Text("connector.status.checking_host_key")}
	client, hostKey, knownHost, err := connectKnownHost(ctx, addr, connectionData.User, connectorCache.KnownHost, userRequester, config, func() (deployerClient, error) {
		progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
		return newDeployer(addr, connectionData.User, security.FromString(connectorSecret.PrivateKey), connectorSecret.passphraseBytes(), config)
	})
	if err != nil {
		return nil, err
	}
	defer client.Close()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress <- connector.Progress{Progress: 0.4, Status: i18n.Text("connector.status.reading_keys")}
	original, err := readOriginal(client)
	if err != nil {
		return nil, err
	}

	if err := c.checkLegacyKeyFile(connectorCache, config.AuthorizedKeysPath, original); err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.uploading_keys")}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := saveConfirmedKeyPath(ctx, deployData.SaveConfirmedCache, connectorCache, config.AuthorizedKeysPath); err != nil {
		return nil, err
	}
	if err := client.DeployAuthorizedKeys(authorizedKeys); err != nil {
		return nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}

	authKeyType := client.AuthKeyType()
	if needsLoginCheck(authKeyType, original, connectorSecret.Hardening.line(internalPublicKey, sshInternalKeyComment)) {
		progress <- connector.Progress{Progress: 0.8, Status: i18n.Text("connector.status.verifying_login")}
		signer, err := connectorSecret.signer()
		if err == nil {
			err = c.verifyLoginRetrying(ctx, addr, connectionData.User, hostKey, signer, authorizedKeys, config.AuthorizedKeysPath)
		}
		if err != nil {
			progress <- connector.Progress{Progress: 0.9, Status: i18n.Text("connector.status.restoring_keys")}
			if restoreErr := client.DeployAuthorizedKeys(original); restoreErr != nil {
				if isNetworkError(err) {
					return nil, i18n.WrapError(restoreErr, "errors.connector.deploy_unconfirmed", err)
				}
				return nil, i18n.WrapError(restoreErr, "errors.connector.deploy_restore", err)
			}
			return nil, i18n.WrapError(err, "errors.connector.deploy_verify")
		}
		// The check logged in with the system key, so the target accepts its type.
		authKeyType = signer.PublicKey().Type()
	}

	sources := keySourcesOf(client, connectionData.User, config.AuthorizedKeysPath, loggedInWith(authKeyType, internalPublicKey))
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return &cache{AuthorizedKeysHash: c.hashAuthorizedKeys(authorizedKeys), ManagedKeysPath: &config.AuthorizedKeysPath, KnownHost: knownHost, LastSeen: seen(addr, client, authKeyType).taking(sources).remembering(connectorCache.LastSeen)}, nil
}

// loggedInWith is the system key, or nothing if it did not log in.
func loggedInWith(authKeyType, systemKey string) string {
	if authKeyType == "" {
		return ""
	}
	return systemKey
}

// readOriginal reads authorized_keys for a later restore; missing reads as empty.
func readOriginal(client deployerClient) (string, error) {
	original, err := client.GetAuthorizedKeys()
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", i18n.WrapError(err, "errors.connector.read_keys")
	}
	return string(original), nil
}

// needsLoginCheck is false only if the system key logged in (authKeyType set)
// and the target already had the line written.
func needsLoginCheck(authKeyType, original, systemKeyLine string) bool {
	if authKeyType == "" {
		return true
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(original, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == systemKeyLine {
			return false
		}
	}
	return true
}

// verifyRetryDelay is the pause before the one retry of a login check that
// failed on the network; a seam for tests.
var verifyRetryDelay = 2 * time.Second

// verifyLoginRetrying retries [Connector.verifyKeyLogin] once on a network
// error, never on a refused key (fail2ban).
func (c *Connector) verifyLoginRetrying(ctx context.Context, addr, user string, hostKey ssh.PublicKey, signer ssh.Signer, expected, keyPath string) error {
	err := c.verifyKeyLogin(ctx, addr, user, hostKey, signer, expected, keyPath)
	if err == nil || !isNetworkError(err) {
		return err
	}
	select {
	case <-ctx.Done():
		return err
	case <-time.After(verifyRetryDelay):
	}
	return c.verifyKeyLogin(ctx, addr, user, hostKey, signer, expected, keyPath)
}

// isNetworkError tells whether err is a dial, I/O or closed-connection error.
func isNetworkError(err error) bool {
	if _, ok := errors.AsType[net.Error](err); ok {
		return true
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (c *Connector) Verify(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
	return c.verify(ctx, deployData, connectionData, userRequester, progress, func(client deployerClient, _ string) (string, error) {
		content, err := client.GetAuthorizedKeys()
		return string(content), err
	})
}

// verify compares the target's file, which read fetches and may keep, with
// the expected one.
func (c *Connector) verify(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress, read func(client deployerClient, expected string) (string, error)) (bool, connector.Cache, error) {
	if ctx.Err() != nil {
		return false, nil, ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return false, nil, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return false, nil, err
	}

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.rendering_keys")}
	internalPublicKey, err := connectorSecret.publicKey()
	if err != nil {
		return false, nil, err
	}

	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return false, nil, err
	}
	expected := c.makeAuthorizedKeysAtPath(config.AuthorizedKeysPath, deployData.SystemKeySerial, connectorSecret.Hardening, internalPublicKey, deployData.Records)

	addr := canonicalSSHAddress(connectionData.Host, connectionData.Port)

	progress <- connector.Progress{Progress: 0.2, Status: i18n.Text("connector.status.checking_host_key")}
	client, _, knownHost, err := connectKnownHost(ctx, addr, connectionData.User, connectorCache.KnownHost, userRequester, config, func() (deployerClient, error) {
		progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
		return newDeployer(addr, connectionData.User, security.FromString(connectorSecret.PrivateKey), connectorSecret.passphraseBytes(), config)
	})
	if err != nil {
		return false, nil, err
	}
	defer client.Close()

	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.reading_keys")}
	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	remote, err := read(client, expected)
	if err != nil {
		return false, nil, i18n.WrapError(err, "errors.connector.read_keys")
	}

	if err := c.checkLegacyKeyFile(connectorCache, config.AuthorizedKeysPath, remote); err != nil && c.hashAuthorizedKeys(expected) != c.hashAuthorizedKeys(remote) {
		return false, nil, err
	}
	remoteHash := c.hashAuthorizedKeys(remote)
	expectedHash := c.hashAuthorizedKeys(expected)

	sources := keySourcesOf(client, connectionData.User, config.AuthorizedKeysPath, loggedInWith(client.AuthKeyType(), internalPublicKey))
	ok := remoteHash == expectedHash
	if ok {
		progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.verified")}
	} else {
		progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.drift_detected")}
	}

	trackedPath := connectorCache.ManagedKeysPath
	if ok {
		trackedPath = &config.AuthorizedKeysPath
	} else if trackedPath == nil && connectorCache.AuthorizedKeysHash == "" {
		// An observed unmanaged file is not evidence of a previous deployment.
		remoteHash = ""
	}
	return ok, &cache{AuthorizedKeysHash: remoteHash, ManagedKeysPath: trackedPath, KnownHost: knownHost, LastSeen: seen(addr, client, client.AuthKeyType()).taking(sources).remembering(connectorCache.LastSeen)}, nil
}

func (c *Connector) VerifyOffline(ctx context.Context, deployData connector.DeployData) (bool, error) {
	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return false, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return false, err
	}
	if connectorCache.AuthorizedKeysHash == "" {
		return false, nil
	}

	internalPublicKey, err := connectorSecret.publicKey()
	if err != nil {
		return false, err
	}
	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return false, err
	}
	authorizedKeys := c.makeAuthorizedKeysAtPath(config.AuthorizedKeysPath, deployData.SystemKeySerial, connectorSecret.Hardening, internalPublicKey, deployData.Records)
	localHash := c.hashAuthorizedKeys(authorizedKeys)

	return localHash == connectorCache.AuthorizedKeysHash, nil
}

func (c *Connector) Decommission(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return err
	}
	internalPublicKey, err := connectorSecret.publicKey()
	if err != nil {
		return err
	}

	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return err
	}
	addr := canonicalSSHAddress(connectionData.Host, connectionData.Port)

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	client, _, _, err := connectKnownHost(ctx, addr, connectionData.User, connectorCache.KnownHost, userRequester, config, func() (deployerClient, error) {
		progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
		return newDeployer(addr, connectionData.User, security.FromString(connectorSecret.PrivateKey), connectorSecret.passphraseBytes(), config)
	})
	if err != nil {
		return err
	}
	defer client.Close()

	progress <- connector.Progress{Progress: 0.5, Status: i18n.Text("connector.status.reading_keys")}
	remoteBytes, err := client.GetAuthorizedKeys()
	if err != nil {
		return i18n.WrapError(err, "errors.connector.read_keys")
	}

	if err := c.checkLegacyKeyFile(connectorCache, config.AuthorizedKeysPath, string(remoteBytes)); err != nil {
		return err
	}

	// This write removes the only key Keymaster connects with, so it has to be
	// the last operation against the target.
	if remaining, removed := c.withoutManagedBlock(string(remoteBytes), internalPublicKey); removed {
		progress <- connector.Progress{Progress: 0.7, Status: i18n.Text("connector.status.removing_keys")}
		if err := client.DeployAuthorizedKeys(remaining); err != nil {
			return i18n.WrapError(err, "errors.connector.deploy_keys")
		}
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return nil
}

// managedHeaderPrefixes are the comment lines makeAuthorizedKeys writes above
// the system key.
var managedHeaderPrefixes = []string{
	"# Keymaster SFTP path:",
	"# Keymaster Managed Keys (Serial:",
	"# Managed Key Fingerprint:",
	"# Payload Hash:",
	"# Verify:",
}

// withoutManagedBlock strips Keymaster's header and system key line from
// authorized_keys content, finding the system key by its key; removed reports
// whether it was there.
func (c *Connector) withoutManagedBlock(content, internalPublicKey string) (remaining string, removed bool) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			// a header line, or someone's comment; the prefixes below decide
		} else if strings.Contains(" "+trimmed+" ", " "+internalPublicKey+" ") {
			removed = true
			continue
		} else if isOwnLine(trimmed) && strings.HasSuffix(trimmed, " "+sshRetiringKeyComment) {
			continue
		}
		if slices.ContainsFunc(managedHeaderPrefixes, func(prefix string) bool { return strings.HasPrefix(trimmed, prefix) }) {
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		return content, false
	}

	remaining = strings.TrimSpace(strings.Join(kept, "\n"))
	if remaining != "" {
		remaining += "\n"
	}
	return remaining, true
}

func canonicalSSHAddress(host string, port int) string {
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(strings.TrimSpace(host), strconv.Itoa(port))
}

// makeAuthorizedKeys renders the authorized_keys content for an account. The
// restricted Keymaster system key (internalPublicKey) is always written first,
// followed by the deduplicated, non-expired user keys sorted deterministically
// so the resulting content, and therefore its fingerprint, is stable across
// runs and platforms.
func (c *Connector) makeAuthorizedKeys(serial int, keyLine hardening, internalPublicKey string, records []connector.DeployRecord) string {
	return c.makeAuthorizedKeysAtPath("", serial, keyLine, internalPublicKey, records)
}

func (c *Connector) makeAuthorizedKeysAtPath(keyPath string, serial int, keyLine hardening, internalPublicKey string, records []connector.DeployRecord) string {
	lines := make([]string, 0, 10+len(records))
	managedKeyFingerprint := c.managedKeyFingerprint(internalPublicKey)
	keyPayload := c.userKeyPayload(records)
	payloadHash := c.hashAuthorizedKeys(keyPayload)

	lines = append(lines,
		fmt.Sprintf("# Keymaster Managed Keys (Serial: %d)", serial),
		fmt.Sprintf("# Managed Key Fingerprint: %s", managedKeyFingerprint),
		fmt.Sprintf("# Payload Hash: sha256:%s", payloadHash),
	)
	if keyPath == "" {
		lines = append(lines, `# Verify: h=$(sed '1,/^$/d' ~/.ssh/authorized_keys | sed -z 's/\n*$//' | sha256sum | cut -d' ' -f1); grep -q "^# Payload Hash: sha256:$h$" ~/.ssh/authorized_keys && echo "matches" || echo "MODIFIED"`)
	} else {
		lines = append(lines, "# Keymaster SFTP path: "+keyPath)
	}
	lines = append(lines, keyLine.line(internalPublicKey, sshInternalKeyComment))

	if keyPayload != "" {
		lines = append(lines, "", keyPayload)
	}

	lines = append(lines, "")

	return strings.Join(lines, "\n")
}

func (c *Connector) userKeyPayload(records []connector.DeployRecord) string {
	lines := make([]string, 0, 7+len(records))

	userKeyLines := make([]string, 0)
	userKeyLinesGlobal := make([]string, 0)

	for _, r := range records {
		segments := make([]string, 0, 5)

		// options
		if !r.ExpiresAt.IsZero() {
			segments = append(segments, `expiry-time="`+r.ExpiresAt.UTC().Format(expiryTimeLayout)+`Z"`)
		}

		// algo & data
		segments = append(segments, r.Algorithm, r.Data)

		// comments
		if r.IsGlobal {
			segments = append(segments, globalKeyCommentPrefix)
		}
		recordComment := strings.TrimSpace(r.Comment)
		if recordComment != "" {
			segments = append(segments, recordComment)
		}

		// [options] algo data [comment]
		line := strings.Join(segments, " ")

		if r.IsGlobal {
			userKeyLinesGlobal = append(userKeyLinesGlobal, line)
		} else {
			userKeyLines = append(userKeyLines, line)
		}
	}

	if len(userKeyLinesGlobal) > 0 {
		// Sort for a deterministic ordering independent of the input order.
		slices.Sort(userKeyLinesGlobal)

		lines = append(lines, "", "# Global User Keys")
		lines = append(lines, userKeyLinesGlobal...)
	}

	if len(userKeyLines) > 0 {
		// Sort for a deterministic ordering independent of the input order.
		slices.Sort(userKeyLines)

		lines = append(lines, "", "# User Keys")
		lines = append(lines, userKeyLines...)
	}

	return strings.Join(lines, "\n")
}

func (c *Connector) managedKeyFingerprint(internalPublicKey string) string {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(internalPublicKey))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}

// hashAuthorizedKeys returns the SHA256 hex fingerprint of the given
// authorized_keys content. CRLF sequences are normalized to LF and trailing
// whitespace is trimmed per line so fingerprints stay stable when content is
// transferred between platforms.
func (c *Connector) hashAuthorizedKeys(str string) string {
	str = strings.ReplaceAll(str, "\r\n", "\n")
	lines := strings.Split(str, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

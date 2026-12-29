// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// RotateKey implements [connector.Connector]. The new key is generated here,
// installed next to the old one over the old key's connection and proven on a
// second connection; if the proof fails the previous file is put back. The old
// key stays authorized until the next deploy with the new secret, so a failure
// to store the new secret does not lock Keymaster out. The same goes for a key
// type the target does not support: it fails the proof. A target that names
// the algorithms it accepts and leaves out the new key type is not touched at
// all, see [refusesKeyType]. The new key is not encrypted.
func (c *Connector) RotateKey(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, keyTypeName string, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	oldSecret, err := secretOf(deployData)
	if err != nil {
		return nil, nil, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return nil, nil, err
	}
	newType, err := rotatedKeyType(keyTypeName, oldSecret.PublicKey)
	if err != nil {
		return nil, nil, err
	}

	config := connectionConfig(ctx)
	if err := configureKeyPath(config, deployData); err != nil {
		return nil, nil, err
	}
	addr := canonicalSSHAddress(connectionData.Host, connectionData.Port)

	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	hostKey, knownHost, err := resolveKnownHost(addr, connectorCache.KnownHost, userRequester, config.ConnectionTimeout)
	if err != nil {
		return nil, nil, err
	}
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)

	progress <- connector.Progress{Progress: 0.2, Status: i18n.Text("connector.status.connecting")}
	client, err := newDeployer(addr, connectionData.User, security.FromString(oldSecret.PrivateKey), oldSecret.passphraseBytes(), config)
	if err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.connect", connectionData.User, addr)
	}
	defer client.Close()

	// A login with a key of the new type has just proven the type; otherwise
	// ask the target before writing.
	var algs []string
	if client.AuthKeyType() != newType.algorithm {
		if algs, err = refusesKeyType(addr, hostKey, config.ConnectionTimeout, client, newType, userRequester); err != nil {
			return nil, nil, err
		}
	}

	original, err := client.GetAuthorizedKeys()
	if err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.read_keys")
	}

	if err := c.checkLegacyKeyFile(connectorCache, config.AuthorizedKeysPath, string(original)); err != nil {
		return nil, nil, err
	}
	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.generating_key")}
	privatePEM, publicLine, signer, err := newKeyPair(newType)
	if err != nil {
		return nil, nil, err
	}
	// The new key keeps the account's hardening; the old one stays in until the
	// next deploy, written the same way so it keeps working.
	newSecret := &secret{PrivateKey: string(privatePEM), PublicKey: publicLine, Hardening: oldSecret.Hardening, AuthorizedKeysPath: oldSecret.AuthorizedKeysPath}
	content := c.withRetiringKey(c.makeAuthorizedKeysAtPath(config.AuthorizedKeysPath, deployData.SystemKeySerial, newSecret.Hardening, newSecret.PublicKey, deployData.Records), newSecret.Hardening, newSecret.PublicKey, oldSecret.PublicKey)

	// Remember the confirmed legacy path before writing. If verification and
	// restoration both fail, the old key can still deploy to this same path.
	if save := deployData.SaveRotationCache; save != nil && config.AuthorizedKeysPath != "" &&
		connectorCache.ManagedKeysPath == nil && connectorCache.AuthorizedKeysHash != "" {
		confirmed := *connectorCache
		confirmed.ManagedKeysPath = &config.AuthorizedKeysPath
		if err := save(ctx, &confirmed); err != nil {
			return nil, nil, err
		}
	}

	progress <- connector.Progress{Progress: 0.5, Status: i18n.Text("connector.status.uploading_keys")}
	if err := client.DeployAuthorizedKeys(content); err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}

	progress <- connector.Progress{Progress: 0.7, Status: i18n.Text("connector.status.verifying_login")}
	if err := c.verifyKeyLogin(addr, connectionData.User, hostKey, signer, content, config.AuthorizedKeysPath); err != nil {
		progress <- connector.Progress{Progress: 0.9, Status: i18n.Text("connector.status.restoring_keys")}
		if restoreErr := client.DeployAuthorizedKeys(string(original)); restoreErr != nil {
			return nil, nil, i18n.WrapError(restoreErr, "errors.connector.onboarding_restore", err)
		}
		return nil, nil, i18n.WrapError(err, "errors.connector.onboarding_verify")
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	// The check above logged in with the new key, so the target accepts its type.
	// the list just sent replaces the stored one; a test result is kept
	last := seen(addr, client, newType.algorithm).listing(algs).remembering(connectorCache.LastSeen)
	return newSecret, &cache{AuthorizedKeysHash: c.hashAuthorizedKeys(content), ManagedKeysPath: &config.AuthorizedKeysPath, KnownHost: knownHost, LastSeen: last}, nil
}

// refusesKeyType returns an error if a rotation to key type t must not go
// ahead. The target's own list of accepted algorithms decides, whatever
// software it runs and whatever release it reports. A target that does not say
// is the user's call: the login with the new key will tell, and a failed one
// puts the previous file back. With no one to ask, the rotation stops. It
// returns the list the target sent, nil if none.
func refusesKeyType(addr string, hostKey ssh.PublicKey, timeout time.Duration, client deployerClient, t keyType, userRequester connector.UserRequester) ([]string, error) {
	// A probe that fails says as little about the target as a missing list.
	algs, _ := sigAlgsProbe(addr, hostKey, timeout)
	if settled, accepted := listsKeyType(algs, client.AuthKeyType(), t.algorithm); settled {
		if accepted {
			return algs, nil
		}
		return nil, i18n.NewError("errors.connector.key_type_not_listed", t.name, strings.Join(algs, ", "))
	}
	if userRequester != nil {
		target := addr
		if version := cleanServerVersion(client.ServerVersion()); version != "" {
			target += " (" + version + ")"
		}
		question := i18n.Text("connector.ssh.keytype.unknown.question", target, t.name)
		if userRequester.RequestChoice(question, []fmt.Stringer{i18n.Text("connector.ssh.keytype.unknown.try")}) == 0 {
			return algs, nil
		}
	}
	return nil, i18n.NewError("errors.connector.key_type_unknown", t.name)
}

// withRetiringKey adds the previous system key right below the new one, inside
// the header block, so the payload hash is unaffected.
func (c *Connector) withRetiringKey(content string, keyLine hardening, newPublicKey, oldPublicKey string) string {
	newLine := keyLine.line(newPublicKey, sshInternalKeyComment)
	oldLine := keyLine.line(oldPublicKey, sshRetiringKeyComment)
	return strings.Replace(content, newLine, newLine+"\n"+oldLine, 1)
}

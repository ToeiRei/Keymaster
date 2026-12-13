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
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// RotateKey implements [connector.Connector]. The new key is generated here,
// installed next to the old one over the old key's connection and proven on a
// second connection; if the proof fails the previous file is put back. The old
// key stays authorized until the next deploy with the new secret, so a failure
// to store the new secret does not lock Keymaster out. The same goes for a key
// type the target does not support: it fails the proof. A target that says
// beforehand that it does not accept the new key type is not touched at all,
// see [refusesKeyType]. The new key is not encrypted.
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

	config := transport.DefaultConnectionConfig()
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
	// stop before writing if the target says it does not accept it.
	if client.AuthKeyType() != newType.algorithm {
		if err := refusesKeyType(addr, hostKey, config.ConnectionTimeout, client, newType, userRequester); err != nil {
			return nil, nil, err
		}
	}

	original, err := client.GetAuthorizedKeys()
	if err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.read_keys")
	}

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.generating_key")}
	privatePEM, publicLine, signer, err := newKeyPair(newType)
	if err != nil {
		return nil, nil, err
	}
	newSecret := &secret{PrivateKey: string(privatePEM), PublicKey: publicLine}
	content := c.withRetiringKey(c.makeAuthorizedKeys(deployData.SystemKeySerial, newSecret.PublicKey, deployData.Records), newSecret.PublicKey, oldSecret.PublicKey)

	progress <- connector.Progress{Progress: 0.5, Status: i18n.Text("connector.status.uploading_keys")}
	if err := client.DeployAuthorizedKeys(content); err != nil {
		return nil, nil, i18n.WrapError(err, "errors.connector.deploy_keys")
	}

	progress <- connector.Progress{Progress: 0.7, Status: i18n.Text("connector.status.verifying_login")}
	if err := c.verifyKeyLogin(addr, connectionData.User, hostKey, signer, content); err != nil {
		progress <- connector.Progress{Progress: 0.9, Status: i18n.Text("connector.status.restoring_keys")}
		if restoreErr := client.DeployAuthorizedKeys(string(original)); restoreErr != nil {
			return nil, nil, i18n.WrapError(restoreErr, "errors.connector.onboarding_restore", err)
		}
		return nil, nil, i18n.WrapError(err, "errors.connector.onboarding_verify")
	}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	// The check above logged in with the new key, so the target accepts its type.
	return newSecret, &cache{c.hashAuthorizedKeys(content), knownHost, seen(addr, client, newType.algorithm)}, nil
}

// refusesKeyType returns an error if the target says it does not accept keys
// of type t. The target's own list of accepted algorithms decides, whatever
// software it runs. Without a list that settles it, the release an OpenSSH
// server reports does. A target that says neither is not refused: the login
// with the new key will tell.
func refusesKeyType(addr string, hostKey ssh.PublicKey, timeout time.Duration, client deployerClient, t keyType, userRequester connector.UserRequester) error {
	// A probe that fails says nothing about the target, so its error is not one
	// of the rotation.
	algs, _ := sigAlgsProbe(addr, hostKey, timeout)
	if settled, accepted := listsKeyType(algs, client.AuthKeyType(), t.algorithm); settled {
		if accepted {
			return nil
		}
		// RFC 8308 section 3.1 lets a client try an algorithm the list leaves
		// out, because not every server names all it accepts. That is the
		// user's call; with no one to ask the rotation stops.
		named := strings.Join(algs, ", ")
		if userRequester != nil {
			question := i18n.Text("connector.ssh.keytype.unlisted.question", addr, t.name, named)
			if userRequester.RequestChoice(question, []fmt.Stringer{i18n.Text("connector.ssh.keytype.unlisted.try")}) == 0 {
				return nil
			}
		}
		return i18n.NewError("errors.connector.key_type_not_listed", t.name, named)
	}
	if running, tooOld := tooOldFor(cleanServerVersion(client.ServerVersion()), t); tooOld {
		return i18n.NewError("errors.connector.key_type_unsupported", running, t.name, t.since)
	}
	return nil
}

// withRetiringKey adds the previous system key right below the new one, inside
// the header block, so the payload hash is unaffected.
func (c *Connector) withRetiringKey(content, newPublicKey, oldPublicKey string) string {
	newLine := sshInternalKeyOptions + " " + newPublicKey + " " + sshInternalKeyComment
	oldLine := sshInternalKeyOptions + " " + oldPublicKey + " " + sshRetiringKeyComment
	return strings.Replace(content, newLine, newLine+"\n"+oldLine, 1)
}

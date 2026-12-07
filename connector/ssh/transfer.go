// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/toeirei/keymaster/connector"
	"github.com/toeirei/keymaster/core/deploy"
	"github.com/toeirei/keymaster/core/security"
	"github.com/toeirei/keymaster/ui/i18n"
	"golang.org/x/crypto/ssh"
)

var _ connector.TransferPreparer = (*Connector)(nil)

type transferPreparation struct {
	client   deployerClient
	original string
	written  string
	key      []byte
	closed   bool
}

func (s *transferPreparation) PrivateKey() []byte {
	return append([]byte(nil), s.key...)
}

func (s *transferPreparation) Commit() {
	if !s.closed {
		s.closed = true
		s.client.Close()
		clear(s.key)
		s.key = nil
	}
}

func (s *transferPreparation) Abort() error {
	if s.closed {
		return errors.New("transfer preparation is already closed")
	}
	defer s.Commit()
	current, err := s.client.GetAuthorizedKeys()
	if err != nil {
		return i18n.WrapError(err, "errors.connector.read_keys")
	}
	if string(current) != s.written {
		return errors.New("cannot restore authorized_keys: remote file changed during transfer")
	}
	if err := s.client.DeployAuthorizedKeys(s.original); err != nil {
		return i18n.WrapError(err, "errors.connector.deploy_keys")
	}
	return nil
}

// PrepareTransfer installs and verifies a temporary key while retaining the
// source key and every existing line on the host.
func (c *Connector) PrepareTransfer(ctx context.Context, data connector.DeployData, target connector.ConnectionData, expiresAt time.Time, requester connector.UserRequester, progress chan<- connector.Progress) (connector.TransferPreparation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	secret, err := secretOf(data)
	if err != nil {
		return nil, err
	}
	cache, err := cacheOf(data)
	if err != nil {
		return nil, err
	}
	config := deploy.DefaultConnectionConfig()
	addr := canonicalSSHAddress(target.Host, target.Port)
	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	hostKey, _, err := resolveKnownHost(addr, cache.KnownHost, requester, config.ConnectionTimeout)
	if err != nil {
		return nil, err
	}
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)
	progress <- connector.Progress{Progress: 0.2, Status: i18n.Text("connector.status.connecting")}
	remote, err := newDeployer(addr, target.User, security.FromString(secret.PrivateKey), secret.passphraseBytes(), config, false)
	if err != nil {
		return nil, i18n.WrapError(err, "errors.connector.connect", target.User, addr)
	}
	original, err := remote.GetAuthorizedKeys()
	if err != nil {
		remote.Close()
		return nil, i18n.WrapError(err, "errors.connector.read_keys")
	}
	progress <- connector.Progress{Progress: 0.4, Status: i18n.Text("connector.status.generating_key")}
	privateKey, publicKey, signer, err := newKeyPair()
	if err != nil {
		remote.Close()
		return nil, err
	}
	content := string(original)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += `expiry-time="` + expiresAt.UTC().Format(expiryTimeLayout) + `Z",` + sshInternalKeyOptions + " " + publicKey + " keymaster-transfer\n"
	session := &transferPreparation{client: remote, original: string(original), written: content, key: privateKey}
	if err := ctx.Err(); err != nil {
		session.Commit()
		return nil, err
	}
	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.uploading_keys")}
	if err := remote.DeployAuthorizedKeys(content); err != nil {
		restoreErr := remote.DeployAuthorizedKeys(string(original))
		session.Commit()
		return nil, errors.Join(i18n.WrapError(err, "errors.connector.deploy_keys"), restoreErr)
	}
	progress <- connector.Progress{Progress: 0.8, Status: i18n.Text("connector.status.verifying_login")}
	if err := c.verifyKeyLogin(addr, target.User, hostKey, signer, content); err != nil {
		abortErr := session.Abort()
		if abortErr != nil {
			abortErr = fmt.Errorf("could not restore the original authorized_keys: %w", abortErr)
		}
		return nil, errors.Join(i18n.WrapError(err, "errors.connector.onboarding_verify"), abortErr)
	}
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return session, nil
}

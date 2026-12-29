// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

var _ connector.TransferPreparer = (*Connector)(nil)

type transferPreparation struct {
	mu       sync.Mutex
	client   deployerClient
	original string
	written  string
	line     string
	key      []byte
	closed   bool
}

func (s *transferPreparation) PrivateKey() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.key...)
}

func (s *transferPreparation) Commit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.close()
}

func (s *transferPreparation) close() {
	if !s.closed {
		s.closed = true
		s.client.Close()
		clear(s.key)
		s.key = nil
	}
}

// Abort puts the original file back. If the file was changed in the meantime,
// only the temporary key's line is removed and the other changes are kept.
func (s *transferPreparation) Abort() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("transfer preparation is already closed")
	}
	defer s.close()
	current, err := s.client.GetAuthorizedKeys()
	if err != nil {
		return i18n.WrapError(err, "errors.connector.read_keys")
	}
	restored := s.original
	if string(current) != s.written {
		var removed bool
		if restored, removed = withoutLine(string(current), s.line); !removed {
			return nil
		}
	}
	if err := s.client.DeployAuthorizedKeys(restored); err != nil {
		return i18n.WrapError(err, "errors.connector.deploy_keys")
	}
	return nil
}

// withoutLine drops every line of content equal to line, ignoring surrounding
// whitespace.
func withoutLine(content, line string) (string, bool) {
	lines := strings.SplitAfter(content, "\n")
	kept := lines[:0]
	for _, l := range lines {
		if strings.TrimSpace(l) == line {
			continue
		}
		kept = append(kept, l)
	}
	return strings.Join(kept, ""), len(kept) != len(lines)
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
	// The temporary key has to stop working on its own, and only OpenSSH is
	// known to honour expiry-time.
	if !secret.Hardening.canExpire() {
		return nil, i18n.NewError("errors.connector.transfer_needs_expiry", secret.Hardening.profile())
	}
	config := connectionConfig(ctx)
	if err := configureKeyPath(config, data); err != nil {
		return nil, err
	}
	addr := canonicalSSHAddress(target.Host, target.Port)
	progress <- connector.Progress{Progress: 0.1, Status: i18n.Text("connector.status.checking_host_key")}
	hostKey, _, err := resolveKnownHost(addr, cache.KnownHost, requester, config.ConnectionTimeout)
	if err != nil {
		return nil, err
	}
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)
	progress <- connector.Progress{Progress: 0.2, Status: i18n.Text("connector.status.connecting")}
	remote, err := newDeployer(addr, target.User, security.FromString(secret.PrivateKey), secret.passphraseBytes(), config)
	if err != nil {
		return nil, i18n.WrapError(err, "errors.connector.connect", target.User, addr)
	}
	original, err := remote.GetAuthorizedKeys()
	if err != nil {
		remote.Close()
		return nil, i18n.WrapError(err, "errors.connector.read_keys")
	}
	if err := c.checkLegacyKeyFile(cache, config.AuthorizedKeysPath, string(original)); err != nil {
		remote.Close()
		return nil, err
	}
	progress <- connector.Progress{Progress: 0.4, Status: i18n.Text("connector.status.generating_key")}
	// The type that just logged in is known to work here.
	tempType, ok := keyTypeOf(remote.AuthKeyType())
	if !ok {
		tempType = keyTypes[0]
	}
	privateKey, publicKey, signer, err := newKeyPair(tempType)
	if err != nil {
		remote.Close()
		return nil, err
	}
	content := string(original)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	line := `expiry-time="` + expiresAt.UTC().Format(expiryTimeLayout) + `Z",` + sshInternalKeyOptions + " " + publicKey + " keymaster-transfer"
	content += line + "\n"
	session := &transferPreparation{client: remote, original: string(original), written: content, line: line, key: privateKey}
	if _, err := saveConfirmedKeyPath(ctx, data.SaveConfirmedCache, cache, config.AuthorizedKeysPath); err != nil {
		session.Commit()
		return nil, err
	}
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
	if err := c.verifyKeyLogin(addr, target.User, hostKey, signer, content, config.AuthorizedKeysPath); err != nil {
		abortErr := session.Abort()
		if abortErr != nil {
			abortErr = fmt.Errorf("could not restore the original authorized_keys: %w", abortErr)
		}
		return nil, errors.Join(i18n.WrapError(err, "errors.connector.onboarding_verify"), abortErr)
	}
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return session, nil
}

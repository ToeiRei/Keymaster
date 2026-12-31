// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file reads the authorized_keys file of a host over SSH and tells which
// keys it lets in, without writing.

package ssh

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"golang.org/x/crypto/ssh"
)

// *[Connector] implements [connector.Comparer]
var _ connector.Comparer = (*Connector)(nil)

// Compare implements [connector.Comparer].
func (c *Connector) Compare(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Comparison, connector.Cache, error) {
	secret, err := secretOf(deployData)
	if err != nil {
		return connector.Comparison{}, nil, err
	}
	system, err := secret.publicKey()
	if err != nil {
		return connector.Comparison{}, nil, err
	}
	var held, wanted string
	ok, newCache, err := c.verify(ctx, deployData, connectionData, userRequester, progress, func(client deployerClient, expected string) (string, error) {
		wanted = expected
		content, err := client.GetAuthorizedKeys()
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		held = string(content)
		return held, err
	})
	if err != nil {
		return connector.Comparison{}, nil, err
	}
	return connector.Comparison{
		InSync:     ok,
		Held:       targetKeys(held, system),
		Wanted:     targetKeys(wanted, system),
		HeldFile:   held,
		WantedFile: wanted,
	}, newCache, nil
}

// targetKeys are the keys an authorized_keys file lets in. Lines that are no
// key are left out; sshd ignores them too. system is the public key Keymaster
// logs in with.
func targetKeys(content, system string) []connector.TargetKey {
	own, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(system))
	var keys []connector.TargetKey
	for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		pub, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(trimmed))
		if err != nil {
			continue
		}
		key := connector.TargetKey{
			Algorithm: pub.Type(),
			Data:      base64.StdEncoding.EncodeToString(pub.Marshal()),
			Comment:   comment,
			System:    own != nil && bytes.Equal(pub.Marshal(), own.Marshal()),
		}
		key.Marked = !key.System && isSystemLine(trimmed, comment, options)
		if rest, ok := strings.CutPrefix(comment, globalKeyCommentPrefix); ok && (rest == "" || rest[0] == ' ') {
			key.Comment = strings.TrimSpace(rest)
		}
		var kept []string
		expires := false
		for _, option := range options {
			at, exact, ok := parseExpiry(option)
			if ok && (key.ExpiresAt.IsZero() || at.Before(key.ExpiresAt)) {
				// sshd takes the earliest there is
				key.ExpiresAt = at
			}
			if !ok || !exact || expires {
				kept = append(kept, option)
			}
			expires = expires || ok
		}
		key.Options = strings.Join(kept, ",")
		keys = append(keys, key)
	}
	return keys
}

// isSystemLine tells whether a line that has another key than the account's
// system key looks like an old one of Keymaster's. Its comment "do not remove" is one
// people use as well, so that counts only with the options of a [hardening];
// one without any is left for the user to decide.
func isSystemLine(line, comment string, options []string) bool {
	if !isOwnLine(line) {
		return false
	}
	if comment != sshInternalKeyComment {
		return true
	}
	for restriction := range strings.SplitSeq(sshRestrictOptions, ",") {
		if !slices.Contains(options, restriction) {
			return false
		}
	}
	return !slices.ContainsFunc(options, func(option string) bool {
		command, ok := strings.CutPrefix(option, "command=")
		command = strings.Trim(command, `"`)
		return ok && command != "internal-sftp" && path.Base(command) != "sftp-server"
	})
}

// aheadOfUTC is how far a time zone is ahead of UTC at most.
const aheadOfUTC = 14 * time.Hour

// parseExpiry reads an expiry-time option. Keymaster writes it in UTC, which
// is exact. One in the time zone of the target, which is not known here, is
// read as the earliest moment it can mean: no key is ever said to last longer
// than it does.
func parseExpiry(option string) (at time.Time, exact, ok bool) {
	name, value, ok := strings.Cut(option, "=")
	if !ok || !strings.EqualFold(name, "expiry-time") {
		return time.Time{}, false, false
	}
	value = strings.ToUpper(strings.Trim(value, `"`))
	for _, zone := range []string{"Z", "UTC"} {
		if value, exact = strings.CutSuffix(value, zone); exact {
			break
		}
	}
	for _, layout := range []string{expiryTimeLayout, "200601021504", "20060102"} {
		if at, err := time.Parse(layout, value); err == nil {
			if !exact {
				at = at.Add(-aheadOfUTC)
			}
			return at, exact, true
		}
	}
	return time.Time{}, false, false
}

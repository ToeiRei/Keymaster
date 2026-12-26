// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"golang.org/x/crypto/ssh"
)

// *[Connector] implements [connector.Comparer]
var _ connector.Comparer = (*Connector)(nil)

// Compare implements [connector.Comparer].
func (c *Connector) Compare(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Comparison, connector.Cache, error) {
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
		Held:       targetKeys(held),
		Wanted:     targetKeys(wanted),
		HeldFile:   held,
		WantedFile: wanted,
	}, newCache, nil
}

// targetKeys are the keys an authorized_keys file lets in. Lines that are no
// key are left out; sshd ignores them too.
func targetKeys(content string) []connector.TargetKey {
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
			System:    isOwnLine(trimmed),
		}
		if rest, ok := strings.CutPrefix(comment, globalKeyCommentPrefix); ok && (rest == "" || rest[0] == ' ') {
			key.Comment = strings.TrimSpace(rest)
		}
		var kept []string
		for _, option := range options {
			if at, ok := parseExpiry(option); ok && key.ExpiresAt.IsZero() {
				key.ExpiresAt = at
				continue
			}
			kept = append(kept, option)
		}
		key.Options = strings.Join(kept, ",")
		keys = append(keys, key)
	}
	return keys
}

// parseExpiry reads an expiry-time option in UTC, as Keymaster writes it. One
// in the time zone of the target stays an option: which moment it means is
// not known here.
func parseExpiry(option string) (time.Time, bool) {
	name, value, ok := strings.Cut(option, "=")
	if !ok || !strings.EqualFold(name, "expiry-time") {
		return time.Time{}, false
	}
	value, ok = strings.CutSuffix(strings.Trim(value, `"`), "Z")
	if !ok {
		return time.Time{}, false
	}
	for _, layout := range []string{expiryTimeLayout, "200601021504", "20060102"} {
		if at, err := time.Parse(layout, value); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file gives the test client a comparison of hosts and lets a test edit
// what a host holds.

package testui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// CompareAccounts implements [client.Client].
func (c *Client) CompareAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) ([]client.Difference, error) {
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return nil, err
	}
	if err := c.VerifyAccounts(ctx, userRequester, progress, accountIds...); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	data, now := client.AccessData{Keys: keys, Rules: rules}, time.Now()
	access := client.ResolveAccess(data, accounts, now, false)
	expired := client.ResolveAccess(data, accounts, now, true)
	out := make([]client.Difference, len(accounts))
	for i, a := range accounts {
		file, err := c.accountDeployData(ctx, a)
		if err != nil {
			return nil, err
		}
		// the first line of a remote state names the account
		_, held, _ := strings.Cut(c.remoteStates[a.Id], "\n")
		out[i] = client.Compare(a.Id, client.Comparison{
			InSync:     c.remoteStates[a.Id] == c.accountDeployCache(a, file),
			Held:       targetKeys(held),
			Wanted:     targetKeys(file),
			HeldFile:   held,
			WantedFile: file,
		}, client.CompareData{Now: now, Access: access[a.Id], Expired: expired[a.Id], Keys: keys})
	}
	return out, nil
}

// ChangeHost replaces what the account's host holds, as someone editing its
// file by hand would.
func (c *Client) ChangeHost(account client.Account, lines ...string) {
	c.remoteStates[account.Id] = c.accountDeployCache(account, strings.Join(lines, "\n"))
}

func targetKeys(file string) []client.HostKey {
	var keys []client.HostKey
	for line := range strings.SplitSeq(file, "\n") {
		if f := strings.SplitN(line, " ", 3); len(f) == 3 {
			keys = append(keys, client.HostKey{Algorithm: f[0], Data: f[1], Comment: f[2]})
		}
	}
	return slices.Clip(keys)
}

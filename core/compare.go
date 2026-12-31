// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file compares what the hosts of accounts hold with what a deploy would
// write to them.

package core

import (
	"cmp"
	"context"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
)

// CompareAccounts implements [api.Service].
func (c *Core) CompareAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) ([]api.Difference, error) {
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return nil, err
	}

	// what the connectors read, by target: accounts are unique by it
	var mu sync.Mutex
	read := map[connector.ConnectionData]api.Difference{}
	compared := map[connector.ConnectionData]connector.Comparison{}
	compare := func(con connector.Connector) connectorOperation {
		return func(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
			comparer, ok := con.(connector.Comparer)
			if !ok {
				inSync, cache, err := con.Verify(ctx, deployData, connectionData, userRequester, progress)
				if err == nil {
					mu.Lock()
					defer mu.Unlock()
					read[connectionData] = api.Difference{InSync: inSync}
				}
				return inSync, cache, err
			}
			comparison, cache, err := comparer.Compare(ctx, deployData, connectionData, userRequester, progress)
			if err == nil {
				mu.Lock()
				defer mu.Unlock()
				compared[connectionData] = comparison
			}
			return comparison.InSync, cache, err
		}
	}
	if err := c.runAccounts(ctx, compare, "account.verify", userRequester, progress, runtime.GOMAXPROCS(0), accountIds...); err != nil {
		return nil, err
	}

	// what was read stays worth showing after a cancel
	ctx = context.WithoutCancel(ctx)
	data, err := c.accessData(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	access := api.ResolveAccess(data, accounts, now, false)
	expired := api.ResolveAccess(data, accounts, now, true)
	// the database gives them in an order of its own
	slices.SortFunc(accounts, func(a, b api.Account) int {
		return cmp.Compare(slices.Index(accountIds, a.Id), slices.Index(accountIds, b.Id))
	})
	var differences []api.Difference
	for _, a := range accounts {
		target := accountConnectionData(a)
		if comparison, ok := compared[target]; ok {
			differences = append(differences, api.Compare(a.Id, hostState(comparison), api.CompareData{Now: now, Access: access[a.Id], Expired: expired[a.Id], Keys: data.Keys}))
		} else if d, ok := read[target]; ok {
			d.Account = a.Id
			differences = append(differences, d)
		}
	}
	return differences, nil
}

func hostState(c connector.Comparison) api.Comparison {
	keys := func(in []connector.TargetKey) []api.HostKey {
		out := make([]api.HostKey, len(in))
		for i, k := range in {
			out[i] = api.HostKey(k)
		}
		return out
	}
	return api.Comparison{InSync: c.InSync, Held: keys(c.Held), Wanted: keys(c.Wanted), HeldFile: c.HeldFile, WantedFile: c.WantedFile}
}

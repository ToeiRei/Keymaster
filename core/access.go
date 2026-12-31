// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/uptrace/bun"
)

// accessData loads what [api.ResolveAccess] works on: every key with its
// tags and every rule, in a fixed number of queries on one snapshot.
func (c *Core) accessData(ctx context.Context) (api.AccessData, error) {
	var data api.AccessData
	err := c.readInTx(ctx, func(ctx context.Context, c *Core) error {
		var err error
		data, err = c.loadAccessData(ctx)
		return err
	})
	return data, err
}

func (c *Core) loadAccessData(ctx context.Context) (api.AccessData, error) {
	keys, err := c.publicKeys(ctx, nil)
	if err != nil {
		return api.AccessData{}, err
	}
	rules, err := listRules(ctx, c.bun)
	if err != nil {
		return api.AccessData{}, err
	}
	return api.AccessData{keys, rules}, nil
}

// resolveAccess resolves the keys of accounts at now, see
// [api.ResolveAccess]. The accounts must have been read with their tags.
func (c *Core) resolveAccess(ctx context.Context, accounts []api.Account, now time.Time, expired bool) (map[api.AccountId][]api.Access, error) {
	data, err := c.accessData(ctx)
	if err != nil {
		return nil, err
	}
	return api.ResolveAccess(data, accounts, now, expired), nil
}

// ListAccountAccess implements [api.Service].
func (c *Core) ListAccountAccess(ctx context.Context, accountId api.AccountId) ([]api.Access, error) {
	account, err := c.GetAccount(ctx, accountId)
	if err != nil {
		return nil, err
	}
	access, err := c.resolveAccess(ctx, []api.Account{account}, time.Now(), false)
	if err != nil {
		return nil, err
	}
	return access[accountId], nil
}

// deployRecords turns the keys reaching an account into what its connector
// writes. Keys for all accounts come first; each group is ordered by id.
func deployRecords(access []api.Access) []connector.DeployRecord {
	access = slices.Clone(access)
	slices.SortStableFunc(access, func(a, b api.Access) int {
		if a.AllAccounts != b.AllAccounts {
			if a.AllAccounts {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.PublicKey.Id, b.PublicKey.Id)
	})
	records := make([]connector.DeployRecord, len(access))
	for i, a := range access {
		records[i] = connector.DeployRecord{
			Algorithm: a.PublicKey.Algorithm,
			Data:      a.PublicKey.Data,
			Comment:   a.PublicKey.Comment,
			IsGlobal:  a.AllAccounts,
			ExpiresAt: a.ExpiresAt,
		}
	}
	return records
}

// tagsOf reads the tags of the keys or accounts ids (all with nil) of o,
// sorted.
func tagsOf(ctx context.Context, idb bun.IDB, o tagOwner, ids []int) (map[int][]string, error) {
	tags := map[int][]string{}
	if ids != nil && len(ids) == 0 {
		return tags, nil
	}
	var rows []struct {
		Owner int    `bun:"owner"`
		Tag   string `bun:"tag"`
	}
	q := idb.NewSelect().Model(o.model).ColumnExpr("? AS owner", bun.Ident(o.column)).Column("tag").
		OrderExpr("?", bun.Ident(o.column))
	if ids != nil {
		q = q.Where("? IN (?)", bun.Ident(o.column), bun.List(ids))
	}
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		tags[r.Owner] = append(tags[r.Owner], r.Tag)
	}
	for _, list := range tags {
		slices.Sort(list) // databases order by their collation
	}
	return tags, nil
}

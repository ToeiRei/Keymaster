// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/uptrace/bun"
)

// accessData loads what [client.ResolveAccess] works on: every key with its
// tags, every link and every rule, in a fixed number of queries on one
// snapshot.
func (c *Client) accessData(ctx context.Context) (client.AccessData, error) {
	var data client.AccessData
	err := c.readInTx(ctx, func(ctx context.Context, c *Client) error {
		var err error
		data, err = c.loadAccessData(ctx)
		return err
	})
	return data, err
}

func (c *Client) loadAccessData(ctx context.Context) (client.AccessData, error) {
	keys, err := c.publicKeysWithTags(ctx, nil)
	if err != nil {
		return client.AccessData{}, err
	}
	var linkModels []*db.LinkModel
	if err := c.bun.NewSelect().Model(&linkModels).Scan(ctx); err != nil {
		return client.AccessData{}, err
	}
	links := make([]client.Link, len(linkModels))
	for i, l := range linkModels {
		links[i] = modelToClientLink(*l)
	}
	rules, err := listRules(ctx, c.bun)
	if err != nil {
		return client.AccessData{}, err
	}
	var allAccounts []int
	for _, r := range rules {
		if r.AllAccounts() && r.PublicKeyId != 0 {
			allAccounts = append(allAccounts, int(r.PublicKeyId))
		}
	}
	markAllAccounts(keys, allAccounts)
	return client.AccessData{keys, links, rules}, nil
}

// resolveAccess resolves the keys of accounts at now, see
// [client.ResolveAccess]. The accounts must have been read with their tags.
func (c *Client) resolveAccess(ctx context.Context, accounts []client.Account, now time.Time, expired bool) (map[client.AccountId][]client.Access, error) {
	data, err := c.accessData(ctx)
	if err != nil {
		return nil, err
	}
	return client.ResolveAccess(data, accounts, now, expired), nil
}

// ListAccountAccess implements [client.Client].
func (c *Client) ListAccountAccess(ctx context.Context, accountId client.AccountId) ([]client.Access, error) {
	account, err := c.GetAccount(ctx, accountId)
	if err != nil {
		return nil, err
	}
	access, err := c.resolveAccess(ctx, []client.Account{account}, time.Now(), false)
	if err != nil {
		return nil, err
	}
	return access[accountId], nil
}

// deployRecords turns the keys reaching an account into what its connector
// writes. Keys for all accounts come first; each group is ordered by id.
func deployRecords(access []client.Access) []connector.DeployRecord {
	access = slices.Clone(access)
	slices.SortStableFunc(access, func(a, b client.Access) int {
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
		OrderExpr("?, tag", bun.Ident(o.column))
	if ids != nil {
		q = q.Where("? IN (?)", bun.Ident(o.column), bun.List(ids))
	}
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		tags[r.Owner] = append(tags[r.Owner], r.Tag)
	}
	return tags, nil
}

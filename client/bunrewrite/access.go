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
// tags, every link and every rule, in a fixed number of queries. The account
// tags come from accounts, which must have been read with their tags.
func (c *Client) accessData(ctx context.Context, accounts []client.Account) (client.AccessData, error) {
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
	tags := make(map[client.AccountId][]string, len(accounts))
	for _, a := range accounts {
		tags[a.Id] = a.Tags
	}
	return client.AccessData{Keys: keys, AccountTags: tags, Links: links, Rules: rules}, nil
}

// resolveAccess resolves the keys of accounts at now, see
// [client.ResolveAccess]. The accounts must have been read with their tags.
func (c *Client) resolveAccess(ctx context.Context, accounts []client.Account, now time.Time, expired bool) (map[client.AccountId][]client.Access, error) {
	data, err := c.accessData(ctx, accounts)
	if err != nil {
		return nil, err
	}
	ids := make([]client.AccountId, len(accounts))
	for i, a := range accounts {
		ids[i] = a.Id
	}
	return client.ResolveAccess(data, ids, now, expired), nil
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

// accountTagsOf reads the tags of the accounts ids (all with nil), sorted.
func accountTagsOf(ctx context.Context, idb bun.IDB, ids []int) (map[int][]string, error) {
	var rows []db.AccountTagModel
	q := idb.NewSelect().Model(&rows).Order("account_id", "tag")
	if ids != nil {
		if len(ids) == 0 {
			return map[int][]string{}, nil
		}
		q = q.Where("account_id IN (?)", bun.List(ids))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	tags := map[int][]string{}
	for _, r := range rows {
		tags[r.AccountId] = append(tags[r.AccountId], r.Tag)
	}
	return tags, nil
}

// publicKeyTagsOf reads the tags of the keys ids (all with nil), sorted.
func publicKeyTagsOf(ctx context.Context, idb bun.IDB, ids []int) (map[int][]string, error) {
	var rows []db.PublicKeyTagModel
	q := idb.NewSelect().Model(&rows).Order("public_key_id", "tag")
	if ids != nil {
		if len(ids) == 0 {
			return map[int][]string{}, nil
		}
		q = q.Where("public_key_id IN (?)", bun.List(ids))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	tags := map[int][]string{}
	for _, r := range rows {
		tags[r.PublicKeyId] = append(tags[r.PublicKeyId], r.Tag)
	}
	return tags, nil
}

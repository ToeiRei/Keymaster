// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file holds the operations made of several others, each in one
// transaction.

package core

import (
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/uptrace/bun"
)

// atomically runs fn on a copy of c bound to one transaction.
func (c *Core) atomically(ctx context.Context, fn func(ctx context.Context, c *Core) error) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, c.inTx(tx))
	})
}

// AddPublicKey implements [api.Service].
func (c *Core) AddPublicKey(ctx context.Context, k api.NewPublicKey) (api.PublicKey, error) {
	var key api.PublicKey
	err := c.atomically(ctx, func(ctx context.Context, c *Core) error {
		var err error
		if key, err = c.CreatePublicKey(ctx, k.Algorithm+" "+k.Data, k.Comment, k.Description, k.ExpiresAt); err != nil {
			return err
		}
		if len(k.Tags) > 0 {
			if err := c.SetPublicKeyTags(ctx, key.Id, k.Tags); err != nil {
				return err
			}
		}
		if k.AllAccounts {
			if _, err := c.CreateRule(ctx, api.Rule{PublicKeyId: key.Id}); err != nil {
				return err
			}
		}
		key, err = c.GetPublicKey(ctx, key.Id)
		return err
	})
	if err != nil {
		return api.PublicKey{}, err
	}
	return key, nil
}

// EditPublicKey implements [api.Service].
func (c *Core) EditPublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (api.PublicKey, error) {
	var key api.PublicKey
	err := c.atomically(ctx, func(ctx context.Context, c *Core) error {
		if _, err := c.UpdatePublicKey(ctx, id, comment, description, expiresAt); err != nil {
			return err
		}
		if err := c.SetPublicKeyTags(ctx, id, tags); err != nil {
			return err
		}
		var err error
		key, err = c.GetPublicKey(ctx, id)
		return err
	})
	if err != nil {
		return api.PublicKey{}, err
	}
	return key, nil
}

// ChangeKeyTags implements [api.Service].
func (c *Core) ChangeKeyTags(ctx context.Context, ids []api.PublicKeyId, add []string, remove []string) error {
	return changeTags(ctx, c, publicKeyTagOwner, ids, add, remove)
}

// ChangeAccountTags implements [api.Service].
func (c *Core) ChangeAccountTags(ctx context.Context, ids []api.AccountId, add []string, remove []string) error {
	return changeTags(ctx, c, accountTagOwner, ids, add, remove)
}

func changeTags[ID ~int](ctx context.Context, c *Core, o tagOwner, ids []ID, add, remove []string) error {
	if err := api.CheckTagChange(add, remove); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		var present []int
		if err := c.bun.NewSelect().Model(o.owner).Column("id").
			Where("id IN (?)", bun.List(ids)).Order("id").Scan(ctx, &present); err != nil {
			return err
		}
		have, err := tagsOf(ctx, c.bun, o, append([]int{}, present...))
		if err != nil {
			return err
		}
		for _, id := range present {
			tags, err := api.ChangeTags(have[id], add, remove)
			if err != nil {
				return err
			}
			if slices.Equal(tags, have[id]) {
				continue
			}
			if err := c.setTags(ctx, o, id, tags); err != nil {
				return err
			}
		}
		return nil
	})
}

// AddAccount implements [api.Service].
func (c *Core) AddAccount(ctx context.Context, d api.AccountData) (api.Account, error) {
	var account api.Account
	err := c.atomically(ctx, func(ctx context.Context, c *Core) error {
		created, err := c.CreateAccount(ctx, d.Username, d.Host, d.Port, d.Description, d.Connector, d.Secret)
		if err != nil {
			return err
		}
		if len(d.Tags) > 0 {
			if err := c.SetAccountTags(ctx, created.Id, d.Tags); err != nil {
				return err
			}
		}
		account, err = c.GetAccount(ctx, created.Id)
		return err
	})
	if err != nil {
		return api.Account{}, err
	}
	return account, nil
}

// EditAccount implements [api.Service].
func (c *Core) EditAccount(ctx context.Context, id api.AccountId, d api.AccountData) (api.Account, error) {
	var account api.Account
	err := c.atomically(ctx, func(ctx context.Context, c *Core) error {
		secret, err := c.keepSensitive(ctx, id, d)
		if err != nil {
			return err
		}
		if _, err := c.UpdateAccount(ctx, id, d.Username, d.Host, d.Port, d.Description, d.Connector, secret); err != nil {
			return err
		}
		if err := c.SetAccountTags(ctx, id, d.Tags); err != nil {
			return err
		}
		account, err = c.GetAccount(ctx, id)
		return err
	})
	if err != nil {
		return api.Account{}, err
	}
	return account, nil
}

// keepSensitive is d's secret with the stored value of each sensitive field
// left empty, if the account keeps its connector. A stored secret that does
// not parse has nothing to keep.
func (c *Core) keepSensitive(ctx context.Context, id api.AccountId, d api.AccountData) (map[string]string, error) {
	con, err := connector.Resolve(d.Connector)
	if err != nil {
		return nil, err
	}
	kept := slices.DeleteFunc(con.SecretFields(), func(f api.SecretField) bool {
		return !f.Sensitive || d.Secret[f.Key] != "" || slices.Contains(d.ClearSecret, f.Key)
	})
	if len(kept) == 0 {
		return d.Secret, nil
	}
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if account.Connector != d.Connector {
		return d.Secret, nil
	}
	stored, err := c.accountConnectorState(ctx, id)
	if err != nil {
		return nil, err
	}
	secret, err := con.ParseSecret(stored.ConnectorSecret)
	if err != nil {
		return d.Secret, nil
	}
	return api.KeepSecret(kept, api.SecretValues(secret.Fields()), d.Secret), nil
}

// SetAccountsActive implements [api.Service].
func (c *Core) SetAccountsActive(ctx context.Context, active bool, ids ...api.AccountId) error {
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		for _, id := range unique(ids) {
			if _, err := c.SetAccountActive(ctx, id, active); err != nil {
				return err
			}
		}
		return nil
	})
}

// EditTag implements [api.Service].
func (c *Core) EditTag(ctx context.Context, name string, t api.Tag) error {
	name, err := api.NormalizeTag(name)
	if err != nil {
		return err
	}
	if t.Name, err = api.NormalizeTag(t.Name); err != nil {
		return err
	}
	if t.Color, err = api.ParseTagColor(t.Color); err != nil {
		return err
	}
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		tags, err := c.ListTags(ctx)
		if err != nil {
			return err
		}
		old := api.FindTag(tags, name)
		if t.Name != name {
			if err := c.RenameTag(ctx, name, t.Name); err != nil {
				return err
			}
			if tags, err = c.ListTags(ctx); err != nil {
				return err
			}
		}
		merged := api.FindTag(tags, t.Name)
		edited := api.EditedTag(old, merged, t)
		if edited == merged {
			return nil
		}
		return c.UpdateTag(ctx, t.Name, edited.Color, edited.Description)
	})
}

// MergeTags implements [api.Service].
func (c *Core) MergeTags(ctx context.Context, others []string, keep string) error {
	others, err := api.NormalizeTags(others)
	if err != nil {
		return err
	}
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		for _, name := range others {
			if err := c.RenameTag(ctx, name, keep); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteTags implements [api.Service].
func (c *Core) DeleteTags(ctx context.Context, names ...string) error {
	names, err := api.NormalizeTags(names)
	if err != nil {
		return err
	}
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		for _, name := range names {
			if err := c.deleteTag(ctx, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteRules implements [api.Service].
func (c *Core) DeleteRules(ctx context.Context, ids ...api.RuleId) error {
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		for _, id := range unique(ids) {
			if err := c.DeleteRule(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ChangeRules implements [api.Service].
func (c *Core) ChangeRules(ctx context.Context, create []api.Rule, remove []api.RuleId) error {
	return c.atomically(ctx, func(ctx context.Context, c *Core) error {
		if err := c.DeleteRules(ctx, remove...); err != nil {
			return err
		}
		for _, r := range create {
			if _, err := c.CreateRule(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

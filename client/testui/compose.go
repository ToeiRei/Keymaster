// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package testui

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
)

// --- Several changes in one transaction ---

// atomically runs fn and takes its changes back if it fails.
func (c *Client) atomically(fn func() error) error {
	saved := *c
	saved.publicKeys, saved.accounts = maps.Clone(c.publicKeys), maps.Clone(c.accounts)
	saved.secrets = maps.Clone(c.secrets)
	saved.rules, saved.tagMetadata = maps.Clone(c.rules), maps.Clone(c.tagMetadata)
	err := fn()
	if err != nil {
		*c = saved
	}
	return err
}

// AddPublicKey implements [client.Client].
func (c *Client) AddPublicKey(ctx context.Context, k client.NewPublicKey) (client.PublicKey, error) {
	var key client.PublicKey
	err := c.atomically(func() error {
		var err error
		if key, err = c.CreatePublicKey(ctx, k.Algorithm+" "+k.Data, k.Comment, k.Description, k.ExpiresAt); err != nil {
			return err
		}
		if err := c.SetPublicKeyTags(ctx, key.Id, k.Tags); err != nil {
			return err
		}
		if k.AllAccounts {
			if _, err := c.CreateRule(ctx, client.Rule{PublicKeyId: key.Id}); err != nil {
				return err
			}
		}
		key = c.publicKeys[key.Id]
		return nil
	})
	return key, err
}

// EditPublicKey implements [client.Client].
func (c *Client) EditPublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (client.PublicKey, error) {
	err := c.atomically(func() error {
		if _, err := c.UpdatePublicKey(ctx, id, comment, description, expiresAt); err != nil {
			return err
		}
		return c.SetPublicKeyTags(ctx, id, tags)
	})
	return c.publicKeys[id], err
}

// ChangeKeyTags implements [client.Client].
func (c *Client) ChangeKeyTags(ctx context.Context, ids []client.PublicKeyId, add []string, remove []string) error {
	return changeTags(c, ids, add, remove,
		func(id client.PublicKeyId) ([]string, bool) { k, ok := c.publicKeys[id]; return k.Tags, ok },
		func(id client.PublicKeyId, tags []string) error { return c.SetPublicKeyTags(ctx, id, tags) })
}

// ChangeAccountTags implements [client.Client].
func (c *Client) ChangeAccountTags(ctx context.Context, ids []client.AccountId, add []string, remove []string) error {
	return changeTags(c, ids, add, remove,
		func(id client.AccountId) ([]string, bool) { a, ok := c.accounts[id]; return a.Tags, ok },
		func(id client.AccountId, tags []string) error { return c.SetAccountTags(ctx, id, tags) })
}

func changeTags[ID ~int](c *Client, ids []ID, add, remove []string, have func(ID) ([]string, bool), set func(ID, []string) error) error {
	if err := api.CheckTagChange(add, remove); err != nil {
		return err
	}
	return c.atomically(func() error {
		for _, id := range ids {
			tags, ok := have(id)
			if !ok {
				continue
			}
			changed, err := api.ChangeTags(tags, add, remove)
			if err != nil {
				return err
			}
			// it writes no audit entry for tags that stay the same
			if err := set(id, changed); err != nil {
				return err
			}
		}
		return nil
	})
}

// AddAccount implements [client.Client].
func (c *Client) AddAccount(ctx context.Context, d client.AccountData) (client.Account, error) {
	var account client.Account
	err := c.atomically(func() error {
		var err error
		if account, err = c.CreateAccount(ctx, d.Username, d.Host, d.Port, d.Description, d.Connector, d.Secret); err != nil {
			return err
		}
		if err := c.SetAccountTags(ctx, account.Id, d.Tags); err != nil {
			return err
		}
		account = c.accounts[account.Id]
		return nil
	})
	return account, err
}

// EditAccount implements [client.Client].
func (c *Client) EditAccount(ctx context.Context, id client.AccountId, d client.AccountData) (client.Account, error) {
	err := c.atomically(func() error {
		secret := d.Secret
		if stored, ok := c.secrets[id]; ok && c.accounts[id].Connector == d.Connector {
			con, err := connector.Resolve(d.Connector)
			if err != nil {
				return err
			}
			kept := slices.DeleteFunc(con.SecretFields(), func(f client.SecretField) bool { return slices.Contains(d.ClearSecret, f.Key) })
			secret = api.KeepSecret(kept, api.SecretValues(stored.Fields()), secret)
		}
		if _, err := c.UpdateAccount(ctx, id, d.Username, d.Host, d.Port, d.Description, d.Connector, secret); err != nil {
			return err
		}
		return c.SetAccountTags(ctx, id, d.Tags)
	})
	return c.accounts[id], err
}

// SetAccountsActive implements [client.Client].
func (c *Client) SetAccountsActive(ctx context.Context, active bool, ids ...client.AccountId) error {
	return c.atomically(func() error {
		for _, id := range ids {
			if _, err := c.SetAccountActive(ctx, id, active); err != nil {
				return err
			}
		}
		return nil
	})
}

// EditTag implements [client.Client].
func (c *Client) EditTag(ctx context.Context, name string, t client.Tag) error {
	return c.atomically(func() error {
		tags, _ := c.ListTags(ctx)
		old := api.FindTag(tags, name)
		if err := c.RenameTag(ctx, name, t.Name); err != nil {
			return err
		}
		tags, _ = c.ListTags(ctx)
		edited := api.EditedTag(old, api.FindTag(tags, t.Name), t)
		return c.UpdateTag(ctx, t.Name, edited.Color, edited.Description)
	})
}

// MergeTags implements [client.Client].
func (c *Client) MergeTags(ctx context.Context, others []string, keep string) error {
	return c.atomically(func() error {
		for _, name := range others {
			if err := c.RenameTag(ctx, name, keep); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteTags implements [client.Client].
func (c *Client) DeleteTags(ctx context.Context, names ...string) error {
	return c.atomically(func() error {
		for _, name := range names {
			if err := c.deleteTag(name); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteRules implements [client.Client].
func (c *Client) DeleteRules(ctx context.Context, ids ...client.RuleId) error {
	return c.atomically(func() error {
		for _, id := range ids {
			if err := c.DeleteRule(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ChangeRules implements [client.Client].
func (c *Client) ChangeRules(ctx context.Context, create []client.Rule, remove []client.RuleId) error {
	return c.atomically(func() error {
		for _, id := range remove {
			if err := c.DeleteRule(ctx, id); err != nil {
				return err
			}
		}
		for _, r := range create {
			if _, err := c.CreateRule(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package mock

import (
	"context"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// --- Several changes in one transaction ---

func (m *Client) AddPublicKey(ctx context.Context, k client.NewPublicKey) (client.PublicKey, error) {
	if m.Pre != nil {
		if err := m.Pre("AddPublicKey", map[string]any{"ctx": ctx, "k": k}); err != nil {
			return client.PublicKey{}, err
		}
	}
	if m.Overwrites.AddPublicKey != nil {
		return m.Overwrites.AddPublicKey(ctx, k)
	} else if m.BaseClient != nil {
		return m.BaseClient.AddPublicKey(ctx, k)
	}
	panic("Client.AddPublicKey not implemented")
}

func (m *Client) EditPublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (client.PublicKey, error) {
	if m.Pre != nil {
		if err := m.Pre("EditPublicKey", map[string]any{"ctx": ctx, "id": id, "comment": comment, "description": description, "expiresAt": expiresAt, "tags": tags}); err != nil {
			return client.PublicKey{}, err
		}
	}
	if m.Overwrites.EditPublicKey != nil {
		return m.Overwrites.EditPublicKey(ctx, id, comment, description, expiresAt, tags)
	} else if m.BaseClient != nil {
		return m.BaseClient.EditPublicKey(ctx, id, comment, description, expiresAt, tags)
	}
	panic("Client.EditPublicKey not implemented")
}

func (m *Client) ChangeKeyTags(ctx context.Context, ids []client.PublicKeyId, add []string, remove []string) error {
	if m.Pre != nil {
		if err := m.Pre("ChangeKeyTags", map[string]any{"ctx": ctx, "ids": ids, "add": add, "remove": remove}); err != nil {
			return err
		}
	}
	if m.Overwrites.ChangeKeyTags != nil {
		return m.Overwrites.ChangeKeyTags(ctx, ids, add, remove)
	} else if m.BaseClient != nil {
		return m.BaseClient.ChangeKeyTags(ctx, ids, add, remove)
	}
	panic("Client.ChangeKeyTags not implemented")
}

func (m *Client) AddAccount(ctx context.Context, d client.AccountData) (client.Account, error) {
	if m.Pre != nil {
		if err := m.Pre("AddAccount", map[string]any{"ctx": ctx, "d": d}); err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.AddAccount != nil {
		return m.Overwrites.AddAccount(ctx, d)
	} else if m.BaseClient != nil {
		return m.BaseClient.AddAccount(ctx, d)
	}
	panic("Client.AddAccount not implemented")
}

func (m *Client) EditAccount(ctx context.Context, id client.AccountId, d client.AccountData) (client.Account, error) {
	if m.Pre != nil {
		if err := m.Pre("EditAccount", map[string]any{"ctx": ctx, "id": id, "d": d}); err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.EditAccount != nil {
		return m.Overwrites.EditAccount(ctx, id, d)
	} else if m.BaseClient != nil {
		return m.BaseClient.EditAccount(ctx, id, d)
	}
	panic("Client.EditAccount not implemented")
}

func (m *Client) ChangeAccountTags(ctx context.Context, ids []client.AccountId, add []string, remove []string) error {
	if m.Pre != nil {
		if err := m.Pre("ChangeAccountTags", map[string]any{"ctx": ctx, "ids": ids, "add": add, "remove": remove}); err != nil {
			return err
		}
	}
	if m.Overwrites.ChangeAccountTags != nil {
		return m.Overwrites.ChangeAccountTags(ctx, ids, add, remove)
	} else if m.BaseClient != nil {
		return m.BaseClient.ChangeAccountTags(ctx, ids, add, remove)
	}
	panic("Client.ChangeAccountTags not implemented")
}

func (m *Client) SetAccountsActive(ctx context.Context, active bool, ids ...client.AccountId) error {
	if m.Pre != nil {
		if err := m.Pre("SetAccountsActive", map[string]any{"ctx": ctx, "active": active, "ids": ids}); err != nil {
			return err
		}
	}
	if m.Overwrites.SetAccountsActive != nil {
		return m.Overwrites.SetAccountsActive(ctx, active, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetAccountsActive(ctx, active, ids...)
	}
	panic("Client.SetAccountsActive not implemented")
}

func (m *Client) EditTag(ctx context.Context, name string, t client.Tag) error {
	if m.Pre != nil {
		if err := m.Pre("EditTag", map[string]any{"ctx": ctx, "name": name, "t": t}); err != nil {
			return err
		}
	}
	if m.Overwrites.EditTag != nil {
		return m.Overwrites.EditTag(ctx, name, t)
	} else if m.BaseClient != nil {
		return m.BaseClient.EditTag(ctx, name, t)
	}
	panic("Client.EditTag not implemented")
}

func (m *Client) MergeTags(ctx context.Context, others []string, keep string) error {
	if m.Pre != nil {
		if err := m.Pre("MergeTags", map[string]any{"ctx": ctx, "others": others, "keep": keep}); err != nil {
			return err
		}
	}
	if m.Overwrites.MergeTags != nil {
		return m.Overwrites.MergeTags(ctx, others, keep)
	} else if m.BaseClient != nil {
		return m.BaseClient.MergeTags(ctx, others, keep)
	}
	panic("Client.MergeTags not implemented")
}

func (m *Client) DeleteTags(ctx context.Context, names ...string) error {
	if m.Pre != nil {
		if err := m.Pre("DeleteTags", map[string]any{"ctx": ctx, "names": names}); err != nil {
			return err
		}
	}
	if m.Overwrites.DeleteTags != nil {
		return m.Overwrites.DeleteTags(ctx, names...)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeleteTags(ctx, names...)
	}
	panic("Client.DeleteTags not implemented")
}

func (m *Client) DeleteRules(ctx context.Context, ids ...client.RuleId) error {
	if m.Pre != nil {
		if err := m.Pre("DeleteRules", map[string]any{"ctx": ctx, "ids": ids}); err != nil {
			return err
		}
	}
	if m.Overwrites.DeleteRules != nil {
		return m.Overwrites.DeleteRules(ctx, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeleteRules(ctx, ids...)
	}
	panic("Client.DeleteRules not implemented")
}

func (m *Client) ChangeRules(ctx context.Context, create []client.Rule, remove []client.RuleId) error {
	if m.Pre != nil {
		if err := m.Pre("ChangeRules", map[string]any{"ctx": ctx, "create": create, "remove": remove}); err != nil {
			return err
		}
	}
	if m.Overwrites.ChangeRules != nil {
		return m.Overwrites.ChangeRules(ctx, create, remove)
	} else if m.BaseClient != nil {
		return m.BaseClient.ChangeRules(ctx, create, remove)
	}
	panic("Client.ChangeRules not implemented")
}

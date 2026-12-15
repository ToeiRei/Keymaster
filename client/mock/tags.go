// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package mock

import (
	"context"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// --- Tags & Rules ---

func (m *Client) SetPublicKeyTags(ctx context.Context, id client.PublicKeyId, tags []string) error {
	if m.Pre != nil {
		if err := m.Pre("SetPublicKeyTags", map[string]any{"ctx": ctx, "id": id, "tags": tags}); err != nil {
			return err
		}
	}
	if m.Overwrites.SetPublicKeyTags != nil {
		return m.Overwrites.SetPublicKeyTags(ctx, id, tags)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetPublicKeyTags(ctx, id, tags)
	}
	panic("Client.SetPublicKeyTags not implemented")
}

func (m *Client) SetAccountTags(ctx context.Context, id client.AccountId, tags []string) error {
	if m.Pre != nil {
		if err := m.Pre("SetAccountTags", map[string]any{"ctx": ctx, "id": id, "tags": tags}); err != nil {
			return err
		}
	}
	if m.Overwrites.SetAccountTags != nil {
		return m.Overwrites.SetAccountTags(ctx, id, tags)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetAccountTags(ctx, id, tags)
	}
	panic("Client.SetAccountTags not implemented")
}

func (m *Client) ListAccountAccess(ctx context.Context, accountId client.AccountId) ([]client.Access, error) {
	if m.Pre != nil {
		if err := m.Pre("ListAccountAccess", map[string]any{"ctx": ctx, "accountId": accountId}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListAccountAccess != nil {
		return m.Overwrites.ListAccountAccess(ctx, accountId)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAccountAccess(ctx, accountId)
	}
	panic("Client.ListAccountAccess not implemented")
}

func (m *Client) AccountHostInfo(ctx context.Context, id client.AccountId) ([]client.HostInfo, error) {
	if m.Pre != nil {
		if err := m.Pre("AccountHostInfo", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.AccountHostInfo != nil {
		return m.Overwrites.AccountHostInfo(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.AccountHostInfo(ctx, id)
	}
	panic("Client.AccountHostInfo not implemented")
}

func (m *Client) ListServers(ctx context.Context) ([]client.Server, error) {
	if m.Pre != nil {
		if err := m.Pre("ListServers", map[string]any{"ctx": ctx}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListServers != nil {
		return m.Overwrites.ListServers(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListServers(ctx)
	}
	panic("Client.ListServers not implemented")
}

func (m *Client) ListAccountHealth(ctx context.Context) ([]client.AccountHealth, error) {
	if m.Pre != nil {
		if err := m.Pre("ListAccountHealth", map[string]any{"ctx": ctx}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListAccountHealth != nil {
		return m.Overwrites.ListAccountHealth(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAccountHealth(ctx)
	}
	panic("Client.ListAccountHealth not implemented")
}

func (m *Client) ListTags(ctx context.Context) ([]client.Tag, error) {
	if m.Pre != nil {
		if err := m.Pre("ListTags", map[string]any{"ctx": ctx}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListTags != nil {
		return m.Overwrites.ListTags(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListTags(ctx)
	}
	panic("Client.ListTags not implemented")
}

func (m *Client) UpdateTag(ctx context.Context, name string, color string, description string) error {
	if m.Pre != nil {
		if err := m.Pre("UpdateTag", map[string]any{"ctx": ctx, "name": name, "color": color, "description": description}); err != nil {
			return err
		}
	}
	if m.Overwrites.UpdateTag != nil {
		return m.Overwrites.UpdateTag(ctx, name, color, description)
	} else if m.BaseClient != nil {
		return m.BaseClient.UpdateTag(ctx, name, color, description)
	}
	panic("Client.UpdateTag not implemented")
}

func (m *Client) RenameTag(ctx context.Context, oldName string, newName string) error {
	if m.Pre != nil {
		if err := m.Pre("RenameTag", map[string]any{"ctx": ctx, "oldName": oldName, "newName": newName}); err != nil {
			return err
		}
	}
	if m.Overwrites.RenameTag != nil {
		return m.Overwrites.RenameTag(ctx, oldName, newName)
	} else if m.BaseClient != nil {
		return m.BaseClient.RenameTag(ctx, oldName, newName)
	}
	panic("Client.RenameTag not implemented")
}

func (m *Client) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	if m.Pre != nil {
		if err := m.Pre("CreateRule", map[string]any{"ctx": ctx, "rule": rule}); err != nil {
			return client.Rule{}, err
		}
	}
	if m.Overwrites.CreateRule != nil {
		return m.Overwrites.CreateRule(ctx, rule)
	} else if m.BaseClient != nil {
		return m.BaseClient.CreateRule(ctx, rule)
	}
	panic("Client.CreateRule not implemented")
}

func (m *Client) ListRules(ctx context.Context, expired bool) ([]client.Rule, error) {
	if m.Pre != nil {
		if err := m.Pre("ListRules", map[string]any{"ctx": ctx, "expired": expired}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListRules != nil {
		return m.Overwrites.ListRules(ctx, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListRules(ctx, expired)
	}
	panic("Client.ListRules not implemented")
}

func (m *Client) UpdateRule(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error) {
	if m.Pre != nil {
		if err := m.Pre("UpdateRule", map[string]any{"ctx": ctx, "id": id, "expiresAt": expiresAt}); err != nil {
			return client.Rule{}, err
		}
	}
	if m.Overwrites.UpdateRule != nil {
		return m.Overwrites.UpdateRule(ctx, id, expiresAt)
	} else if m.BaseClient != nil {
		return m.BaseClient.UpdateRule(ctx, id, expiresAt)
	}
	panic("Client.UpdateRule not implemented")
}

func (m *Client) DeleteRule(ctx context.Context, id client.RuleId) error {
	if m.Pre != nil {
		if err := m.Pre("DeleteRule", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return err
		}
	}
	if m.Overwrites.DeleteRule != nil {
		return m.Overwrites.DeleteRule(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeleteRule(ctx, id)
	}
	panic("Client.DeleteRule not implemented")
}

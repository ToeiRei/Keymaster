// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package mock

import (
	"context"

	"github.com/toeirei/keymaster/v2/client"
)

// --- Leases ---
//
// Without an overwrite or base client everyone gets one.

func (m *Client) LeaseRecord(ctx context.Context, record client.Record) (client.LeaseId, error) {
	if m.Pre != nil {
		if err := m.Pre("LeaseRecord", map[string]any{"ctx": ctx, "record": record}); err != nil {
			return 0, err
		}
	}
	if m.Overwrites.LeaseRecord != nil {
		return m.Overwrites.LeaseRecord(ctx, record)
	} else if m.BaseClient != nil {
		return m.BaseClient.LeaseRecord(ctx, record)
	}
	return client.NoLeases{}.LeaseRecord(ctx, record)
}

func (m *Client) RenewLease(ctx context.Context, id client.LeaseId) error {
	if m.Pre != nil {
		if err := m.Pre("RenewLease", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return err
		}
	}
	if m.Overwrites.RenewLease != nil {
		return m.Overwrites.RenewLease(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.RenewLease(ctx, id)
	}
	return client.NoLeases{}.RenewLease(ctx, id)
}

func (m *Client) ReleaseLease(ctx context.Context, id client.LeaseId) {
	if m.Pre != nil {
		if err := m.Pre("ReleaseLease", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return
		}
	}
	if m.Overwrites.ReleaseLease != nil {
		m.Overwrites.ReleaseLease(ctx, id)
	} else if m.BaseClient != nil {
		m.BaseClient.ReleaseLease(ctx, id)
	}
}

// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package mock

import (
	"context"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// --- Devices ---

func (m *Client) ServerFingerprint(ctx context.Context) (string, error) {
	if m.Pre != nil {
		if err := m.Pre("ServerFingerprint", map[string]any{"ctx": ctx}); err != nil {
			return "", err
		}
	}
	if m.Overwrites.ServerFingerprint != nil {
		return m.Overwrites.ServerFingerprint(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ServerFingerprint(ctx)
	}
	panic("Client.ServerFingerprint not implemented")
}

func (m *Client) ListDevices(ctx context.Context) ([]client.Device, error) {
	if m.Pre != nil {
		if err := m.Pre("ListDevices", map[string]any{"ctx": ctx}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListDevices != nil {
		return m.Overwrites.ListDevices(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListDevices(ctx)
	}
	panic("Client.ListDevices not implemented")
}

func (m *Client) AddDevice(ctx context.Context, name string, publicKey string) (client.Device, error) {
	if m.Pre != nil {
		if err := m.Pre("AddDevice", map[string]any{"ctx": ctx, "name": name, "publicKey": publicKey}); err != nil {
			return client.Device{}, err
		}
	}
	if m.Overwrites.AddDevice != nil {
		return m.Overwrites.AddDevice(ctx, name, publicKey)
	} else if m.BaseClient != nil {
		return m.BaseClient.AddDevice(ctx, name, publicKey)
	}
	panic("Client.AddDevice not implemented")
}

func (m *Client) LockDevice(ctx context.Context, id client.DeviceId) error {
	if m.Pre != nil {
		if err := m.Pre("LockDevice", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return err
		}
	}
	if m.Overwrites.LockDevice != nil {
		return m.Overwrites.LockDevice(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.LockDevice(ctx, id)
	}
	panic("Client.LockDevice not implemented")
}

func (m *Client) UnlockDevice(ctx context.Context, id client.DeviceId) error {
	if m.Pre != nil {
		if err := m.Pre("UnlockDevice", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return err
		}
	}
	if m.Overwrites.UnlockDevice != nil {
		return m.Overwrites.UnlockDevice(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.UnlockDevice(ctx, id)
	}
	panic("Client.UnlockDevice not implemented")
}

func (m *Client) RemoveDevice(ctx context.Context, id client.DeviceId) error {
	if m.Pre != nil {
		if err := m.Pre("RemoveDevice", map[string]any{"ctx": ctx, "id": id}); err != nil {
			return err
		}
	}
	if m.Overwrites.RemoveDevice != nil {
		return m.Overwrites.RemoveDevice(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.RemoveDevice(ctx, id)
	}
	panic("Client.RemoveDevice not implemented")
}

func (m *Client) ListDeviceAuditLogs(ctx context.Context, id client.DeviceId, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	if m.Pre != nil {
		if err := m.Pre("ListDeviceAuditLogs", map[string]any{"ctx": ctx, "id": id, "after": after, "limit": limit}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListDeviceAuditLogs != nil {
		return m.Overwrites.ListDeviceAuditLogs(ctx, id, after, limit)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListDeviceAuditLogs(ctx, id, after, limit)
	}
	panic("Client.ListDeviceAuditLogs not implemented")
}

func (m *Client) DeviceActivity(ctx context.Context, id client.DeviceId, from time.Time) (client.DeviceActivity, error) {
	if m.Pre != nil {
		if err := m.Pre("DeviceActivity", map[string]any{"ctx": ctx, "id": id, "from": from}); err != nil {
			return client.DeviceActivity{}, err
		}
	}
	if m.Overwrites.DeviceActivity != nil {
		return m.Overwrites.DeviceActivity(ctx, id, from)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeviceActivity(ctx, id, from)
	}
	panic("Client.DeviceActivity not implemented")
}

func (m *Client) PreviewRollback(ctx context.Context, id client.DeviceId, since time.Time) (client.Rollback, error) {
	if m.Pre != nil {
		if err := m.Pre("PreviewRollback", map[string]any{"ctx": ctx, "id": id, "since": since}); err != nil {
			return client.Rollback{}, err
		}
	}
	if m.Overwrites.PreviewRollback != nil {
		return m.Overwrites.PreviewRollback(ctx, id, since)
	} else if m.BaseClient != nil {
		return m.BaseClient.PreviewRollback(ctx, id, since)
	}
	panic("Client.PreviewRollback not implemented")
}

func (m *Client) RollbackDevice(ctx context.Context, id client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	if m.Pre != nil {
		if err := m.Pre("RollbackDevice", map[string]any{"ctx": ctx, "id": id, "since": since, "digest": digest}); err != nil {
			return client.Rollback{}, err
		}
	}
	if m.Overwrites.RollbackDevice != nil {
		return m.Overwrites.RollbackDevice(ctx, id, since, digest)
	} else if m.BaseClient != nil {
		return m.BaseClient.RollbackDevice(ctx, id, since, digest)
	}
	panic("Client.RollbackDevice not implemented")
}

func (m *Client) SetServerPassword(ctx context.Context, password string) error {
	if m.Pre != nil {
		if err := m.Pre("SetServerPassword", map[string]any{"ctx": ctx, "password": password}); err != nil {
			return err
		}
	}
	if m.Overwrites.SetServerPassword != nil {
		return m.Overwrites.SetServerPassword(ctx, password)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetServerPassword(ctx, password)
	}
	panic("Client.SetServerPassword not implemented")
}

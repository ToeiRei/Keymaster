// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package testui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// --- Devices ---
//
// Nobody can reach this client, so its devices never change anything.

// ServerFingerprint implements [client.Client].
func (c *Client) ServerFingerprint(context.Context) (string, error) {
	return "SHA256:testuitestuitestuitestuitestuitestuitestui", nil
}

// ListDevices implements [client.Client].
func (c *Client) ListDevices(context.Context) ([]client.Device, error) {
	return slices.Clone(c.devices), nil
}

func (c *Client) device(id client.DeviceId) (*client.Device, error) {
	if i := slices.IndexFunc(c.devices, func(d client.Device) bool { return d.Id == id }); i >= 0 {
		return &c.devices[i], nil
	}
	return nil, i18n.NewError("errors.client.device_not_found", id)
}

// AddDevice implements [client.Client].
func (c *Client) AddDevice(_ context.Context, name string, publicKey string) (client.Device, error) {
	if name = strings.TrimSpace(name); name == "" {
		return client.Device{}, i18n.NewError("errors.client.device_name")
	}
	d := client.Device{Id: client.DeviceId(len(c.devices) + 1), Name: name, PublicKey: publicKey, Fingerprint: "SHA256:" + strconv.Itoa(len(publicKey)), Added: time.Now()}
	c.devices = append(c.devices, d)
	return d, c.writeAuditLog("device.create", client.AuditLogDetails{{Key: "id", Value: strconv.Itoa(int(d.Id))}, {Key: "name", Value: name}})
}

// LockDevice implements [client.Client].
func (c *Client) LockDevice(_ context.Context, id client.DeviceId) error {
	d, err := c.device(id)
	if err == nil && !d.Removed {
		d.Locked = true
	}
	return err
}

// UnlockDevice implements [client.Client].
func (c *Client) UnlockDevice(_ context.Context, id client.DeviceId) error {
	d, err := c.device(id)
	if err == nil {
		d.Locked = false
	}
	return err
}

// RemoveDevice implements [client.Client].
func (c *Client) RemoveDevice(_ context.Context, id client.DeviceId) error {
	d, err := c.device(id)
	if err != nil {
		return err
	}
	d.Removed = true
	return c.writeAuditLog("device.delete", client.AuditLogDetails{{Key: "id", Value: strconv.Itoa(int(id))}, {Key: "name", Value: d.Name}})
}

// ListDeviceAuditLogs implements [client.Client].
func (c *Client) ListDeviceAuditLogs(_ context.Context, id client.DeviceId, _ client.AuditLogId, _ int) ([]client.AuditLog, error) {
	_, err := c.device(id)
	return nil, err
}

// DeviceActivity implements [client.Client].
func (c *Client) DeviceActivity(_ context.Context, id client.DeviceId, _ time.Time) (client.DeviceActivity, error) {
	_, err := c.device(id)
	return client.DeviceActivity{}, err
}

// PreviewRollback implements [client.Client].
func (c *Client) PreviewRollback(_ context.Context, id client.DeviceId, _ time.Time) (client.Rollback, error) {
	_, err := c.device(id)
	return client.Rollback{}, err
}

// RollbackDevice implements [client.Client].
func (c *Client) RollbackDevice(ctx context.Context, id client.DeviceId, since time.Time, _ string) (client.Rollback, error) {
	return c.PreviewRollback(ctx, id, since)
}

// SetServerPassword implements [client.Client].
func (c *Client) SetServerPassword(context.Context, string) error { return nil }

// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/uptrace/bun"
)

// loginActions are entries of a device that change nothing.
var loginActions = []string{"device.unlock", "device.unlock_failed", "server.login", "server.login_failed", "server.unlock", "server.unlock_failed"}

// ListDeviceAuditLogs implements [api.Service].
func (c *Core) ListDeviceAuditLogs(ctx context.Context, id api.DeviceId, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
	device, err := getDevice(ctx, c.bun, id)
	if err != nil {
		return nil, err
	}
	return c.listAuditLogs(ctx, after, limit, api.DeviceId(device.ID))
}

// DeviceActivity implements [api.Service].
func (c *Core) DeviceActivity(ctx context.Context, id api.DeviceId, from time.Time) (api.DeviceActivity, error) {
	var result api.DeviceActivity
	err := c.readInTx(ctx, func(ctx context.Context, c *Core) error {
		device, err := getDevice(ctx, c.bun, id)
		if err != nil {
			return err
		}
		var entries []db.AuditLogModel
		if err := c.bun.NewSelect().Model(&entries).Column("timestamp").Where("device_id = ?", device.ID).
			Where("action NOT IN (?)", bun.List(loginActions)).Scan(ctx); err != nil {
			return err
		}
		counts := map[int64]int{}
		for _, e := range entries {
			if !e.Timestamp.Before(from) {
				counts[e.Timestamp.Truncate(api.ActivityStep).Unix()]++
			}
		}
		for start, n := range counts {
			result.Counts = append(result.Counts, api.ActivityCount{time.Unix(start, 0), n})
		}
		slices.SortFunc(result.Counts, func(a, b api.ActivityCount) int { return a.Start.Compare(b.Start) })

		result.KeptSince = c.changes.keptSince(time.Now())
		// a restore deletes all changes
		var restores []db.AuditLogModel
		if err := c.bun.NewSelect().Model(&restores).Column("timestamp").Where("action = ?", "data.import").
			Order("id DESC").Limit(1).Scan(ctx); err != nil {
			return err
		}
		if len(restores) > 0 && restores[0].Timestamp.After(result.KeptSince) {
			result.KeptSince = restores[0].Timestamp
		}
		return nil
	})
	return result, err
}

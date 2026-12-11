// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"context"
	"fmt"
)

// AuditFilter selects which recorded activities are displayed.
type AuditFilter string

const (
	AuditAll       AuditFilter = "all"
	AuditNotable   AuditFilter = "notable"
	AuditAttention AuditFilter = "attention"
)

// Valid reports whether the filter is supported.
func (f AuditFilter) Valid() bool {
	return f == AuditAll || f == AuditNotable || f == AuditAttention
}

// Matches reports whether an entry belongs in the selected activity view.
func (f AuditFilter) Matches(entry AuditLog) bool {
	if f == AuditAll {
		return true
	}
	result := ""
	for _, detail := range entry.Details {
		if detail.Key == "result" {
			result = detail.Value
			break
		}
	}
	attention := result == "error" || result == "partial" || result == "failed"
	if f == AuditAttention {
		return attention
	}
	if f != AuditNotable {
		return false
	}
	if attention {
		return true
	}
	switch entry.Action {
	case "account.verify.requested":
		return result != "" && result != "success"
	case "account.verify":
		return result != "success"
	default:
		return true
	}
}

// ListFilteredAuditLogs filters the complete log before applying offset and limit.
func ListFilteredAuditLogs(ctx context.Context, c Client, filter AuditFilter, offset, limit int) ([]AuditLog, error) {
	if !filter.Valid() {
		return nil, fmt.Errorf("invalid audit filter %q", filter)
	}
	if filter == AuditAll {
		return c.ListAuditLogs(ctx, offset, limit)
	}
	const batchSize = 100
	var filtered []AuditLog
	skipped := 0
	for rawOffset := 0; ; rawOffset += batchSize {
		entries, err := c.ListAuditLogs(ctx, rawOffset, batchSize)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !filter.Matches(entry) {
				continue
			}
			if skipped < offset {
				skipped++
				continue
			}
			filtered = append(filtered, entry)
			if limit > 0 && len(filtered) == limit {
				return filtered, nil
			}
		}
		if len(entries) < batchSize {
			return filtered, nil
		}
	}
}

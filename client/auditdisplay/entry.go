// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"context"
	"fmt"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Group is a heading over label/value rows; an empty heading has none.
type Group struct {
	Heading string
	Rows    []client.AuditLogDetail
}

// Entry is everything about an entry for a details view: its metadata, the
// resolved sections s and the raw fields. Rows may have empty values.
func Entry(l client.AuditLog, s Sections) []Group {
	row := func(label, value string) client.AuditLogDetail { return client.AuditLogDetail{i18n.T(label), value} }
	meta := []client.AuditLogDetail{
		row("auditlog.col_time", l.Timestamp.Local().Format(time.DateTime)),
		row("auditlog.col_action", i18n.TAuditAction(l.Action)),
		row("auditlog.entry_action_code", l.Action),
		row("auditlog.col_user", l.Metadata.Hostuser),
		row("auditlog.entry_host", l.Metadata.Hostname),
		row("auditlog.entry_referrer", l.Metadata.Referer),
		row("auditlog.entry_id", fmt.Sprint(l.Id)),
	}
	return []Group{
		{"", meta},
		{i18n.T("auditlog.section_subject"), s.Subject},
		{i18n.T("auditlog.section_outcome"), s.Outcome},
		{i18n.T("auditlog.section_other"), s.Other},
		{i18n.T("auditlog.entry_fields"), l.Details},
	}
}

// Window is how many entries a load reads at a time; the log has no retention.
const Window = 500

// Newest reads the newest window, or windows down to reach (0: one window);
// complete tells the whole log was read.
func Newest(ctx context.Context, cl client.Client, reach client.AuditLogId) (logs []client.AuditLog, complete bool, err error) {
	var after client.AuditLogId
	for {
		page, err := cl.ListAuditLogs(ctx, after, Window)
		if err != nil {
			return nil, false, err
		}
		logs = append(logs, page...)
		if len(page) < Window {
			return logs, true, nil
		}
		after = page[len(page)-1].Id
		if after <= reach || reach == 0 {
			return logs, false, nil
		}
	}
}

// Older reads the window below the entry below; complete tells it ends the log.
func Older(ctx context.Context, cl client.Client, below client.AuditLogId) (logs []client.AuditLog, complete bool, err error) {
	logs, err = cl.ListAuditLogs(ctx, below, Window)
	if err != nil {
		return nil, false, err
	}
	return logs, len(logs) < Window, nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package auditlog is the read-only audit log: the newest entries first,
// older ones loaded on request, details in a popup.
package auditlog

import (
	"context"
	"slices"
	"sync"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// window is how many entries a load adds; the log has no retention.
const window = 500

type record struct {
	entry   client.AuditLog
	details string
}

// store loads the newest limit entries; complete is set once a load
// returned fewer, i.e. the whole log. After loadOlder the next load only
// appends the following window to loaded, formatted with the accounts and
// keys of the last full load.
type store struct {
	cl       client.Client
	mu       sync.Mutex
	limit    int
	complete bool
	older    bool
	loaded   []record
	format   *auditdisplay.Formatter
}

// New is the audit log page.
func New(cl client.Client) *crud.List[record, client.AuditLogId] {
	s := &store{cl: cl, limit: window}
	older := key.NewBinding(key.WithKeys("o"), key.WithHelp("o", i18n.T("auditlog.load_older")))
	return crud.New(i18n.Text("auditlog.entry_singular"), i18n.Text("auditlog.entry_plural"),
		func(r record) client.AuditLogId { return r.entry.Id }, s.list).
		Columns(columns()...).
		Search().
		Filters(crud.OptionFilter(i18n.Text("auditlog.activity"), option(client.AuditNotable), option(client.AuditAttention))).
		Open(func(c *kit.Ctx, r record) tea.Cmd { openEntry(c, r); return nil }).
		Actions(crud.Always[record](i18n.Text("auditlog.load_older"), older, s.loadOlder))
}

func option(f client.AuditFilter) crud.FilterOption[record] {
	return crud.FilterOption[record]{i18n.Text("audit_filter." + string(f)), func(r record) bool { return f.Matches(r.entry) }}
}

func (s *store) list(ctx context.Context) ([]record, error) {
	s.mu.Lock()
	limit, older, loaded, format := s.limit, s.older, s.loaded, s.format
	s.older = false
	s.mu.Unlock()
	if older && format != nil && len(loaded) > 0 {
		return s.append(ctx, loaded, *format)
	}
	accounts, err := s.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := s.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := s.cl.ListAuditLogs(ctx, 0, limit)
	if err != nil {
		return nil, err
	}
	f := auditdisplay.New(accounts, keys)
	records := make([]record, len(logs))
	for i, l := range logs {
		records[i] = record{l, f.Details(l)}
	}
	s.mu.Lock()
	s.complete = len(logs) < limit
	s.loaded, s.format = records, &f
	s.mu.Unlock()
	return records, nil
}

// append loads the window after loaded. Entries added since then shift the
// offset, so the window can start with known entries: ids fall, only those
// below the oldest loaded one are new. A window of known entries only is
// skipped.
func (s *store) append(ctx context.Context, loaded []record, f auditdisplay.Formatter) ([]record, error) {
	oldest := loaded[len(loaded)-1].entry.Id
	records := slices.Clip(loaded)
	for offset := len(loaded); ; {
		logs, err := s.cl.ListAuditLogs(ctx, offset, window)
		if err != nil {
			return nil, err
		}
		n := len(records)
		for _, l := range logs {
			if l.Id < oldest {
				records = append(records, record{l, f.Details(l)})
			}
		}
		complete := len(logs) < window
		if len(records) > n || complete {
			s.mu.Lock()
			s.complete = complete
			s.loaded = records
			s.mu.Unlock()
			return records, nil
		}
		offset += len(logs)
	}
}

func (s *store) loadOlder(c *kit.Ctx) tea.Cmd {
	s.mu.Lock()
	complete := s.complete
	if !complete {
		// a full reload keeps the grown size, as before
		s.limit += window
		s.older = true
	}
	s.mu.Unlock()
	if complete {
		message.Open(c, message.Info, i18n.Text("auditlog.all_loaded"), nil)
		return nil
	}
	return crud.Reload(c)
}

func columns() []widget.Column[record] {
	text := func(title string, width int, value func(r record) string) widget.Column[record] {
		return widget.Column[record]{i18n.Text(title), width, value, widget.CompareText(value)}
	}
	return []widget.Column[record]{
		{i18n.Text("auditlog.col_time"), 16, func(r record) string { return r.entry.Timestamp.Local().Format("2006-01-02 15:04") },
			func(a, b record) int { return a.entry.Timestamp.Compare(b.entry.Timestamp) }},
		text("auditlog.col_user", 14, func(r record) string { return r.entry.Metadata.Hostuser }),
		text("auditlog.col_action", 0, func(r record) string { return i18n.TAuditAction(r.entry.Action) }),
		text("auditlog.col_details", 0, func(r record) string { return r.details }),
	}
}

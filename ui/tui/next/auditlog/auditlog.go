// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package auditlog is the read-only audit log: the newest entries first,
// older ones loaded on request, details in a popup.
package auditlog

import (
	"context"
	"errors"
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
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// window is how many entries a load adds; the log has no retention.
const window = 500

// record is an entry with its table summary and the popup's detail line.
type record struct {
	entry   client.AuditLog
	summary auditdisplay.Summary
	details string
}

func newRecord(f auditdisplay.Formatter, l client.AuditLog) record {
	return record{l, f.Summarize(l), f.Details(l)}
}

// store loads the newest limit entries; complete is set once a load
// returned fewer, i.e. the whole log. loadOlder fetches the following window
// behind a progress popup, formatted with the accounts and keys of the last
// full load, and hands loaded plus that window to the next load as pending.
type store struct {
	cl       client.Client
	mu       sync.Mutex
	limit    int
	complete bool
	loaded   []record
	format   *auditdisplay.Formatter
	// gen counts full loads; older entries fetched for another load are dropped
	gen     int
	pending []record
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
	limit, pending := s.limit, s.pending
	s.pending = nil
	s.mu.Unlock()
	if pending != nil {
		return pending, nil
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
		records[i] = newRecord(f, l)
	}
	s.mu.Lock()
	s.complete = len(logs) < limit
	s.loaded, s.format = records, &f
	s.gen++
	s.mu.Unlock()
	return records, nil
}

// older is loaded and the window after it, and how many entries from the
// newest on that reaches. Entries added since then shift the offset, so the
// window can start with known entries: ids fall, only those below the oldest
// loaded one are new. A window of known entries only is skipped.
func (s *store) older(ctx context.Context, loaded []record, f auditdisplay.Formatter) (records []record, reach int, complete bool, err error) {
	oldest := loaded[len(loaded)-1].entry.Id
	records = slices.Clip(loaded)
	for offset := len(loaded); ; {
		logs, err := s.cl.ListAuditLogs(ctx, offset, window)
		if err != nil {
			return nil, 0, false, err
		}
		n := len(records)
		for _, l := range logs {
			if l.Id < oldest {
				records = append(records, newRecord(f, l))
			}
		}
		complete := len(logs) < window
		if len(records) > n || complete {
			return records, offset + len(logs), complete, ctx.Err()
		}
		offset += len(logs)
	}
}

// olderLoad is what loadOlder's popup returns.
type olderLoad struct {
	records  []record
	reach    int
	complete bool
	err      error
}

func (s *store) loadOlder(c *kit.Ctx) tea.Cmd {
	s.mu.Lock()
	complete, loaded, format, gen := s.complete, s.loaded, s.format, s.gen
	s.mu.Unlock()
	if complete {
		message.Open(c, message.Info, i18n.Text("auditlog.all_loaded"), nil)
		return nil
	}
	if format == nil || len(loaded) == 0 {
		return nil
	}
	work := func(ctx context.Context, _ progress.Report) olderLoad {
		records, reach, complete, err := s.older(ctx, loaded, *format)
		return olderLoad{records, reach, complete, err}
	}
	progress.New(progress.Spinner, i18n.Text("auditlog.loading_older"), work).Cancellable().Open(c, func(o olderLoad) tea.Cmd {
		if errors.Is(o.err, context.Canceled) {
			return nil
		}
		if o.err != nil {
			message.Open(c, message.Error, i18n.Text("crud.error_loading", i18n.Text("auditlog.entry_plural"), o.err.Error()), nil)
			return nil
		}
		if !s.applyOlder(gen, o) {
			return nil
		}
		return crud.Reload(c)
	})
	return nil
}

// applyOlder hands the older entries of o, fetched for the full load gen, to
// the next load; it is false when another full load came in between.
func (s *store) applyOlder(gen int, o olderLoad) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	// a full reload grows by a window, and reaches as far as this one did
	s.limit = max(s.limit+window, o.reach)
	s.complete, s.loaded, s.pending = o.complete, o.records, o.records
	return true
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
		text("auditlog.col_target", 0, func(r record) string { return r.summary.Target }),
		text("auditlog.col_result", 0, func(r record) string { return r.summary.Result() }),
	}
}

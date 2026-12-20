// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package auditlog is the read-only audit log page: the newest entries
// first, older ones loaded on request, details in a dialog.
package auditlog

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the page's own controls.
const (
	ID        = "auditlog"
	DetailsID = "auditlog_details"
	OlderID   = "auditlog_older"
)

type record struct {
	entry    client.AuditLog
	details  string
	sections auditdisplay.Sections
}

func newRecord(l client.AuditLog, f auditdisplay.Formatter) record {
	s := f.Sections(l)
	return record{l, s.Summary(), s}
}

// Page lists the log. A load reads the newest window, or down to reach once
// older windows were loaded; loading older entries hands the loaded ones
// plus the next window to the following load as pending.
type Page struct {
	cl   client.Client
	list *crud.List[record]
	// busy is set while older entries load; frame thread only
	busy bool

	mu       sync.Mutex
	reach    client.AuditLogId
	complete bool
	loaded   []record
	format   *auditdisplay.Formatter
	// gen counts full loads; older entries fetched for another load are dropped
	gen     int
	pending []record
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// New is the audit log page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("auditlog.entry_singular"), i18n.T("auditlog.entry_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.entry.Id), 10) }, p.load, columns()...).
		Filter(i18n.T("audit_filter."+string(client.AuditNotable)), func(r record) bool { return client.AuditNotable.Matches(r.entry) }).
		Filter(i18n.T("audit_filter."+string(client.AuditAttention)), func(r record) bool { return client.AuditAttention.Matches(r.entry) }).
		Action(crud.Action[record]{ID: DetailsID, Label: i18n.T("auditlog.entry_title"), Do: func(w *gg.Window, rs []record) { show(w, rs[0]) }}).
		Action(crud.Action[record]{ID: OlderID, Label: i18n.T("auditlog.load_older"), Always: true, Do: func(w *gg.Window, _ []record) { p.loadOlder(w) }})
	p.list.Table().OnActivate(show)
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View {
	if !p.busy {
		return p.list.View(w)
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: []gg.View{
		kit.Muted(i18n.T("auditlog.loading_older")), p.list.View(w),
	}})
}

// Refresh loads the log again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

func columns() []table.Column[record] {
	return []table.Column[record]{
		{ID: "time", Title: i18n.T("auditlog.col_time"), Width: 150,
			Text:    func(r record) string { return r.entry.Timestamp.Local().Format("2006-01-02 15:04") },
			Compare: func(a, b record) int { return a.entry.Timestamp.Compare(b.entry.Timestamp) }},
		{ID: "user", Title: i18n.T("auditlog.col_user"), Width: 120, Text: func(r record) string { return r.entry.Metadata.Hostuser }},
		{ID: "action", Title: i18n.T("auditlog.col_action"), Width: 200, Text: func(r record) string { return i18n.TAuditAction(r.entry.Action) }},
		{ID: "details", Title: i18n.T("auditlog.col_details"), Width: 520, Text: func(r record) string { return r.details }},
	}
}

func (p *Page) load(ctx context.Context) ([]record, error) {
	p.mu.Lock()
	reach, pending := p.reach, p.pending
	p.pending = nil
	p.mu.Unlock()
	if pending != nil {
		return pending, nil
	}
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	logs, complete, err := auditdisplay.Newest(ctx, p.cl, reach)
	if err != nil {
		return nil, err
	}
	f := auditdisplay.New(accounts, keys)
	records := make([]record, len(logs))
	for i, l := range logs {
		records[i] = newRecord(l, f)
	}
	p.mu.Lock()
	p.complete, p.loaded, p.format = complete, records, &f
	p.gen++
	p.mu.Unlock()
	return records, nil
}

// older is what a load of older entries brings.
type older struct {
	records  []record
	complete bool
}

func (p *Page) loadOlder(w *gg.Window) {
	p.mu.Lock()
	complete, loaded, format, gen := p.complete, p.loaded, p.format, p.gen
	p.mu.Unlock()
	if complete {
		kit.Message(w, i18n.T("auditlog.load_older"), i18n.T("auditlog.all_loaded"))
		return
	}
	if p.busy || format == nil || len(loaded) == 0 {
		return
	}
	p.busy = true
	f := *format
	kit.Load(w, func(ctx context.Context) (older, error) {
		logs, complete, err := auditdisplay.Older(ctx, p.cl, loaded[len(loaded)-1].entry.Id)
		if err != nil {
			return older{}, err
		}
		records := slices.Clip(loaded)
		for _, l := range logs {
			records = append(records, newRecord(l, f))
		}
		return older{records, complete}, nil
	}, func(w *gg.Window, o older, err error) {
		p.busy = false
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			kit.Error(w, i18n.T("auditlog.load_older"), errors.New(i18n.T("crud.error_loading", i18n.T("auditlog.entry_plural"), err)))
		case p.apply(gen, o):
			p.list.Reload(w)
		}
	})
}

// apply hands o, fetched for the full load gen, to the next load; it is
// false when another full load came in between.
func (p *Page) apply(gen int, o older) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen != gen {
		return false
	}
	// a full reload reaches as far down as this one did
	p.reach = o.records[len(o.records)-1].entry.Id
	p.complete, p.loaded, p.pending = o.complete, o.records, o.records
	return true
}

// show shows everything about the entry of r.
func show(w *gg.Window, r record) {
	var groups []kit.Group
	for _, g := range auditdisplay.Entry(r.entry, r.sections) {
		fields := make([]kit.Field, len(g.Rows))
		for i, d := range g.Rows {
			fields[i] = kit.Field{Label: d.Key, Value: d.Value}
		}
		groups = append(groups, kit.Group{Heading: g.Heading, Fields: fields})
	}
	kit.Details(w, i18n.T("auditlog.entry_title"), groups)
}

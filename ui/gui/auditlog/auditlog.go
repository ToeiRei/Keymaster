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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the page's own controls. AccountID and KeyID are in the details of
// an entry and lead to its account or key; ConnectID starts from an empty log.
const (
	ID        = "auditlog"
	DetailsID = "auditlog_details"
	OlderID   = "auditlog_older"
	ReloadID  = "auditlog_reload"
	AccountID = "auditlog_account"
	KeyID     = "auditlog_key"
	ConnectID = "auditlog_connect"
)

// narrowRoom is the room below which the table drops the result.
const narrowRoom = 700

// showFilter is the ID of the activity filter, as in [kit.Place].
const showFilter = "show"

// Page lists the log. A load reads the newest window, or down to reach once
// older windows were loaded; loading older entries hands the loaded ones
// plus the next window to the following load as pending.
type Page struct {
	cl   client.Client
	list *crud.List[record]
	// busy is set while older entries load; narrow while there is no room
	// for the result; frame thread only
	busy, narrow bool

	mu       sync.Mutex
	reach    client.AuditLogId
	complete bool
	loaded   []record
	format   *formatter
	// gen counts full loads; older entries fetched for another load are dropped
	gen     int
	pending []record
}

// *[Page] is a page that refreshes, takes a place and has header buttons.
var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
)

// New is the audit log page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("auditlog.entry_singular"), i18n.T("auditlog.entry_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.entry.Id), 10) }, p.load, p.columns()...).
		Headed().
		OwnOptions().
		FilterBy(showFilter, stage.IconEye, i18n.T("crud.show"), filters, func(r record, values []string) bool {
			return slices.ContainsFunc(values, func(v string) bool { return client.AuditFilter(v).Matches(r.entry) })
		}).
		Blank(crud.Blank{Picture: picture, Title: i18n.T("auditlog.empty_title"), Text: i18n.T("auditlog.empty_text"), Buttons: func() []gg.View {
			return []gg.View{kit.PrimaryButton(ConnectID, i18n.T("auditlog.connect"), func(w *gg.Window) {
				kit.GoTo(w, kit.Place{Page: "accounts", New: true})
			}, kit.Icon(stage.IconPlus))}
		}}).
		Action(crud.Action[record]{ID: DetailsID, Label: i18n.T("auditlog.open_entry"), Icon: stage.IconEye, Main: true,
			Do: func(w *gg.Window, rs []record) { show(w, rs[0]) }})
	p.list.Table().OnActivate(show)
	p.list.Table().SortBy("time", true)
	return p
}

// filters are the choices of the activity filter; none chosen shows all.
func filters() []stage.Option {
	var out []stage.Option
	for _, f := range []client.AuditFilter{client.AuditNotable, client.AuditAttention} {
		out = append(out, stage.Option{Value: string(f), Label: i18n.T("audit_filter." + string(f))})
	}
	return out
}

// Place chooses the activity filter of pl.
func (p *Page) Place(w *gg.Window, pl kit.Place) { p.list.Place(w, pl) }

// Actions is the reload button of the header; an empty log has none.
func (p *Page) Actions(*gg.Window) []gg.View {
	if p.list.Loaded() && len(p.list.All()) == 0 && p.isComplete() {
		return nil
	}
	return []gg.View{kit.Button(ReloadID, i18n.T("crud.reload"), p.Refresh, kit.Icon(stage.IconReload))}
}

// View is the list with, below it, the way to older entries.
func (p *Page) View(w *gg.Window) gg.View {
	room := kit.Room(w)
	p.narrow = room < narrowRoom
	body := p.list.View(w)
	if p.list.Loaded() && len(p.list.All()) == 0 {
		return body
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(12),
		Content: []gg.View{body, p.foot(w, room)}}))
}

// foot tells how much of the log is loaded and loads more. It keeps its
// height, so that the list does not jump.
func (p *Page) foot(w *gg.Window, room float32) gg.View {
	s := stage.New(w)
	var views []gg.View
	switch n := len(p.list.All()); {
	case n == 0:
	case p.isComplete():
		views = []gg.View{s.Text(i18n.T("auditlog.all_loaded"), s.Muted, stage.SizeSmall, false)}
	default:
		views = []gg.View{
			s.Button(stage.Button{ID: OlderID, Label: i18n.T("auditlog.load_older"), Busy: p.busy, Do: p.loadOlder}),
			s.Text(i18n.T("auditlog.loaded", n), s.Muted, stage.SizeSmall, false),
		}
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: 32, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		Spacing: gg.SpacingPx(16), Content: views}))
}

func (p *Page) isComplete() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.complete
}

// Refresh loads the log again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// Command does what a shortcut asks of the list. As in the terminal interface
// the key of the view options loads older entries here.
func (p *Page) Command(w *gg.Window, c kit.Command) bool {
	if c == kit.Options {
		if !p.busy && !p.isComplete() {
			p.loadOlder(w)
		}
		return true
	}
	return p.list.Command(w, c)
}

func (p *Page) columns() []table.Column[record] {
	return []table.Column[record]{
		{ID: "time", Title: i18n.T("auditlog.col_time"), Width: 104,
			Text:    func(r record) string { return when(r.entry.Timestamp) },
			Compare: func(a, b record) int { return a.entry.Timestamp.Compare(b.entry.Timestamp) }},
		{ID: "user", Title: i18n.T("auditlog.col_user"), Width: 160, Rank: 2, Text: func(r record) string { return r.entry.Metadata.Hostuser }},
		{ID: "action", Title: i18n.T("auditlog.col_action"), Width: 180,
			Text: func(r record) string { return actionName(r.entry) },
			Look: func(r record) table.Look {
				look := table.Look{Bold: true}
				// without the result column, a failure still shows
				if _, tone := outcome(r.entry); p.narrow && (tone == kit.ToneBad || tone == kit.ToneWarn) {
					look.Tone = tone
				}
				return look
			}},
		{ID: "details", Title: i18n.T("auditlog.col_details"), Width: 160, Fill: true, Text: func(r record) string { return r.subject }},
		{ID: "result", Title: i18n.T("auditlog.col_result"), Width: 120, Rank: 1,
			Text: func(r record) string { text, _ := outcome(r.entry); return text },
			Look: func(r record) table.Look {
				_, tone := outcome(r.entry)
				return table.Look{Tone: tone, Pill: tone != kit.ToneMuted}
			}},
		// hidden, but the search looks through it
		{ID: "more", Title: i18n.T("auditlog.col_more"), Width: 320, Rank: 3, Hidden: true, Text: func(r record) string { return r.details }},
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
	f := newFormatter(accounts, keys)
	records := make([]record, len(logs))
	for i, l := range logs {
		records[i] = f.record(l)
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
	if p.busy || complete || format == nil || len(loaded) == 0 {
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
			records = append(records, f.record(l))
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

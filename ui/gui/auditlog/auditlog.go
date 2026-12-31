// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package auditlog is the read-only audit log page: the newest entries
// first, page by page, details in a dialog.
package auditlog

import (
	"context"
	"slices"
	"strconv"
	"sync"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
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
	NewestID  = "auditlog_newest"
	NewerID   = "auditlog_newer"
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

const (
	// pageSize is how many entries a page has
	pageSize = 50
	// scanSize is how many are read at a time to find those that match
	scanSize = 250
)

// Page lists the log one page at a time and reads no more than that. The log
// has no end one could count to, so there are only the ways to newer and older
// entries. A search or filter reads on until the page is full.
type Page struct {
	cl   client.Client
	list *crud.List[record]
	// below are the entries the pages up to this one begin after, 0 for the
	// newest; frame thread only, like narrow, set while there is no room for
	// the result
	below  []client.AuditLogId
	narrow bool

	mu sync.Mutex
	// shown is the page the list has, more tells there is one after it
	shown int
	more  bool
	// gen counts the loads; only the newest one tells what is shown
	gen int
	// format names accounts and keys as of the last full load
	format *formatter
}

// *[Page] is a page that refreshes, takes a place and has header buttons.
var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
)

// New is the audit log page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl, below: []client.AuditLogId{0}}
	p.list = crud.New(ID, i18n.T("auditlog.entry_singular"), i18n.T("auditlog.entry_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.entry.Id), 10) }, nil, p.columns()...).
		Headed().
		OwnOptions().
		Paged(p.load).
		FilterBy(showFilter, stage.IconEye, i18n.T("gui.crud.show"), filters, nil).
		Blank(crud.Blank{Picture: picture, Title: i18n.T("gui.auditlog.empty_title"), Text: i18n.T("gui.auditlog.empty_text"), Buttons: func() []gg.View {
			return []gg.View{kit.PrimaryButton(ConnectID, i18n.T("gui.auditlog.connect"), func(w *gg.Window) {
				kit.GoTo(w, kit.Place{Page: "accounts", New: true})
			}, kit.Icon(stage.IconPlus))}
		}}).
		Action(crud.Action[record]{ID: DetailsID, Label: i18n.T("gui.auditlog.open_entry"), Icon: stage.IconEye, Main: true,
			Do: func(w *gg.Window, rs []record) { show(w, rs[0]) }})
	p.list.Table().OnActivate(show)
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
	if p.list.Loaded() && len(p.list.All()) == 0 && !p.list.Narrowed() {
		return nil
	}
	return []gg.View{kit.Button(ReloadID, i18n.T("crud.reload"), p.Refresh, kit.Icon(stage.IconReload))}
}

// View is the list with, below it, the ways to other pages.
func (p *Page) View(w *gg.Window) gg.View {
	room := kit.Room(w)
	p.narrow = room < narrowRoom
	body := p.list.View(w)
	if !p.list.Loaded() || len(p.list.All()) == 0 {
		return body
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(12),
		Content: []gg.View{body, p.foot(w, room)}}))
}

// foot tells which entries are shown and turns the page.
func (p *Page) foot(w *gg.Window, room float32) gg.View {
	s := stage.New(w)
	p.mu.Lock()
	shown, more := p.shown, p.more
	p.mu.Unlock()
	first := shown*pageSize + 1
	way := func(id, label string, on bool, to int) stage.Turn {
		t := stage.Turn{ID: id, Label: i18n.T(label)}
		if on {
			t.Do = func(w *gg.Window) { p.turn(w, to) }
		}
		return t
	}
	return s.Pager(room, stage.Pager{Text: i18n.T("gui.auditlog.range", first, first+len(p.list.All())-1),
		First: way(NewestID, "gui.auditlog.newest", shown > 0, 0), Back: way(NewerID, "gui.auditlog.newer", shown > 0, shown-1),
		Next: way(OlderID, "gui.auditlog.older", more, shown+1)})
}

// turn goes to page n, at most one after the shown one.
func (p *Page) turn(w *gg.Window, n int) {
	p.mu.Lock()
	shown, more := p.shown, p.more
	p.mu.Unlock()
	all := p.list.All()
	if p.list.Loading() || n < 0 || n > shown && (!more || len(all) == 0) {
		return
	}
	p.below = p.below[:shown+1]
	if n > shown {
		p.below = append(p.below, all[len(all)-1].entry.Id)
	}
	p.below = p.below[:n+1]
	p.list.Turn(w)
}

// Refresh loads the page again, with the names of now.
func (p *Page) Refresh(w *gg.Window) {
	p.mu.Lock()
	p.format = nil
	p.mu.Unlock()
	p.list.Reload(w)
}

// Command does what a shortcut asks of the list. As in the terminal interface
// the key of the view options shows older entries here.
func (p *Page) Command(w *gg.Window, c kit.Command) bool {
	if c == kit.Reload {
		p.Refresh(w)
		return true
	}
	if c == kit.Options {
		p.mu.Lock()
		next := p.shown + 1
		p.mu.Unlock()
		p.turn(w, next)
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
		{ID: "result", Title: i18n.T("gui.auditlog.col_result"), Width: 120, Rank: 1,
			Text: func(r record) string { text, _ := outcome(r.entry); return text },
			Look: func(r record) table.Look {
				_, tone := outcome(r.entry)
				return table.Look{Tone: tone, Pill: tone != kit.ToneMuted}
			}},
		// hidden, but the search looks through it
		{ID: "more", Title: i18n.T("gui.auditlog.col_more"), Width: 320, Rank: 3, Hidden: true, Text: func(r record) string { return r.details }},
	}
}

// load is the load of the page to show for q, the first one if q is fresh.
func (p *Page) load(q crud.Query, fresh bool) func(context.Context) ([]record, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if fresh {
		p.below, p.shown, p.more = p.below[:1], 0, false
	}
	n, below := len(p.below)-1, p.below[len(p.below)-1]
	p.gen++
	gen, format := p.gen, p.format
	return func(ctx context.Context) ([]record, error) {
		if format == nil {
			f, err := p.names(ctx)
			if err != nil {
				return nil, err
			}
			format = f
		}
		records, more, err := p.read(ctx, *format, q, below)
		if err != nil {
			return nil, err
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.gen == gen {
			p.shown, p.more, p.format = n, more, format
		}
		return records, nil
	}
}

func (p *Page) names(ctx context.Context) (*formatter, error) {
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	f := newFormatter(accounts, keys)
	return &f, nil
}

// read is a page of the entries q asks for older than below, and whether
// there are more. It reads one entry more than the page has to tell.
func (p *Page) read(ctx context.Context, f formatter, q crud.Query, below client.AuditLogId) (records []record, more bool, err error) {
	size := pageSize + 1
	if q.Any() {
		size = scanSize
	}
	show := q.Filters[showFilter]
	for {
		logs, err := p.cl.ListAuditLogs(ctx, below, size)
		if err != nil {
			return nil, false, err
		}
		for _, l := range logs {
			if len(show) > 0 && !slices.ContainsFunc(show, func(v string) bool { return client.AuditFilter(v).Matches(l) }) {
				continue
			}
			r := f.record(l)
			if !p.list.Table().Matches(r, q.Text) {
				continue
			}
			if len(records) == pageSize {
				return records, true, nil
			}
			records = append(records, r)
		}
		if len(logs) < size {
			return records, false, nil
		}
		below = logs[len(logs)-1].Id
	}
}

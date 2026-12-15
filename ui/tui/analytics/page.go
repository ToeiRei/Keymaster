// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/tiles"
)

// Page shows every statistic as a tile; enter lists the accounts or keys of
// the selected row, and the box below explains it.
type Page struct {
	cl       client.Client
	sections []section
	err      error
	loading  bool
	spinner  *widget.Spinner
	// sec and row are the selection; offset scrolls the tiles
	sec, row, offset int
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Handler]
var _ kit.Handler = (*Page)(nil)

// [Page] implements [kit.Keyed]
var _ kit.Keyed = (*Page)(nil)

// [Page] implements [kit.Mounter]
var _ kit.Mounter = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// New is the analytics page.
func New(cl client.Client) *Page {
	return &Page{cl: cl, spinner: widget.NewSpinner(spinner.Points)}
}

// tone colors an entry: kinds of findings, unusual or unknown values.
type tone int

const (
	plain tone = iota
	good
	muted
	warn
	bad
)

// entry is one row of a tile; open lists what it counts.
type entry struct {
	label string
	tone  tone
	count int
	// weak counts weak keys among them
	weak    int
	explain string
	open    func(c *kit.Ctx, cl client.Client) tea.Cmd
}

// section is one tile.
type section struct {
	title   string
	entries []entry
}

type loaded struct {
	sections []section
	err      error
}

func (p *Page) Title() string { return i18n.T("menu.analytics") }

func (p *Page) Mount(c *kit.Ctx) tea.Cmd { return p.reload(c) }

func (p *Page) reload(c *kit.Ctx) tea.Cmd {
	if p.loading {
		return nil
	}
	p.loading = true
	return c.Go(func(ctx context.Context) tea.Msg {
		s, err := loadSections(ctx, p.cl)
		return loaded{s, err}
	})
}

func (p *Page) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loaded:
		p.loading = false
		p.err = msg.err
		if msg.err == nil {
			p.sections = msg.sections
			p.clamp()
		}
	case dashboard.Reload:
		return p.reload(c)
	}
	return nil
}

func (p *Page) Children() []kit.Component {
	if p.loading {
		return []kit.Component{p.spinner}
	}
	return nil
}

func (p *Page) FocusedChild() kit.Component { return nil }

// clamp keeps the selection on an existing row.
func (p *Page) clamp() {
	if len(p.sections) == 0 {
		p.sec, p.row = 0, 0
		return
	}
	p.sec = min(max(p.sec, 0), len(p.sections)-1)
	p.row = min(max(p.row, 0), len(p.sections[p.sec].entries)-1)
}

// move steps the selection by one row, crossing into the next or previous tile.
func (p *Page) move(d int) {
	if len(p.sections) == 0 {
		return
	}
	p.row += d
	switch {
	case p.row < 0 && p.sec > 0:
		p.sec--
		p.row = len(p.sections[p.sec].entries) - 1
	case p.row >= len(p.sections[p.sec].entries) && p.sec < len(p.sections)-1:
		p.sec++
		p.row = 0
	}
	p.clamp()
}

// jump selects the first row of the tile d away.
func (p *Page) jump(d int) {
	if len(p.sections) == 0 {
		return
	}
	p.sec = (p.sec + d + len(p.sections)) % len(p.sections)
	p.row = 0
}

func (p *Page) selected() (entry, bool) {
	if p.sec >= len(p.sections) || p.row >= len(p.sections[p.sec].entries) || p.row < 0 {
		return entry{}, false
	}
	return p.sections[p.sec].entries[p.row], true
}

func (p *Page) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: keys.Up(), Do: func(*kit.Ctx) tea.Cmd { p.move(-1); return nil }},
		{Key: keys.Down(), Do: func(*kit.Ctx) tea.Cmd { p.move(1); return nil }},
		{Key: keys.NextInRow(), Do: func(*kit.Ctx) tea.Cmd { p.jump(1); return nil }},
		{Key: keys.PrevInRow(), Do: func(*kit.Ctx) tea.Cmd { p.jump(-1); return nil }},
		{Key: keys.Details(), Do: func(c *kit.Ctx) tea.Cmd {
			if e, ok := p.selected(); ok && e.open != nil {
				return e.open(c, p.cl)
			}
			return nil
		}},
		{Key: keys.Reload(), Do: func(c *kit.Ctx) tea.Cmd { return p.reload(c) }},
	}
}

func (p *Page) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	switch {
	case p.err != nil:
		return st.Error.Render(i18n.T("crud.error_loading", i18n.T("menu.analytics"), p.err.Error()))
	case p.sections == nil:
		return c.Render(p.spinner, 4, 1) + " " + st.Muted.Render(i18n.T("crud.loading", i18n.T("menu.analytics")))
	}
	return p.render(st, w, h)
}

// render draws the tiles, scrolled to keep the selection in view, above the
// explanation of the selected row.
func (p *Page) render(st *theme.Styles, w, h int) string {
	explain := p.explanation(st, w, h >= legendFrom)
	ts := make([]tiles.Tile, len(p.sections))
	for i, s := range p.sections {
		ts[i] = tiles.Tile{Title: s.title, Lines: func(w int, _ bool) []string { return p.lines(st, i, w) }}
	}
	grid, tops := tiles.Arrange(st, ts, w, tiles.Columns(w, len(ts)), true)
	room := h - len(explain)
	if room < 3 {
		explain, room = nil, h
	}
	if p.sec < len(tops) {
		y := tops[p.sec] + p.row
		switch {
		case y < p.offset+1:
			p.offset = max(0, y-1)
		case y >= p.offset+room-1:
			p.offset = y - room + 2
		}
	}
	p.offset = min(p.offset, max(0, len(grid)-room))
	end := min(len(grid), p.offset+room)
	// a tile's top border alone at the bottom says nothing
	for _, t := range tops {
		if t-1 == end-1 && end-1 > p.offset {
			grid[end-1] = ""
		}
	}
	grid = grid[p.offset:end]
	return strings.Join(append(grid, explain...), "\n")
}

// lines draws the rows of section i: label, bar, count, note.
func (p *Page) lines(st *theme.Styles, i, w int) []string {
	s := p.sections[i]
	labelW, countW, most := 0, 0, 0
	for _, e := range s.entries {
		labelW = max(labelW, lipgloss.Width(e.label))
		countW = max(countW, len(fmt.Sprint(e.count)))
		most = max(most, e.count)
	}
	labelW = min(labelW, max(1, w/2))
	barW := min(barWidth, w-labelW-countW-2)
	out := make([]string, len(s.entries))
	for j, e := range s.entries {
		count := fmt.Sprintf("%*d", countW, e.count)
		note := ""
		if e.weak > 0 {
			note = i18n.T("analytics.weak_note", e.weak)
		}
		if e.open == nil && e.count == 0 {
			count = ""
		}
		if i == p.sec && j == p.row {
			bar := strings.Repeat("█", max(0, barW))
			if e.count == 0 || barW <= 0 {
				bar = strings.Repeat(" ", max(0, barW))
			}
			out[j] = st.Selected.Render(tiles.Fit(strings.TrimRight(tiles.Fit(e.label, labelW)+" "+bar+" "+count+" "+note, " "), w))
			continue
		}
		bar := ""
		if e.count > 0 {
			bar = tiles.Bar(st, e.count, most, barW)
		} else {
			bar = strings.Repeat(" ", max(0, barW))
		}
		if note != "" {
			note = " " + st.Warning.Render(note)
		}
		out[j] = toneStyle(st, e.tone).Render(tiles.Fit(e.label, labelW)) + " " + bar + " " + count + note
	}
	return out
}

// barWidth caps the bars.
const barWidth = 12

func toneStyle(st *theme.Styles, t tone) lipgloss.Style {
	switch t {
	case good:
		return st.Success
	case muted:
		return st.Muted
	case warn:
		return st.Warning
	case bad:
		return st.Error
	}
	return st.Text
}

// legendFrom is the height from which the color legend is shown.
const legendFrom = 30

// explanation is the box below the tiles: what the selected row means and,
// with legend, what the colors say.
func (p *Page) explanation(st *theme.Styles, w int, legend bool) []string {
	e, _ := p.selected()
	var lines []string
	if e.explain != "" {
		lines = append(lines, tiles.Wrap(e.explain, w-4)...)
	}
	if legend {
		lines = append(lines, "")
		for _, l := range tiles.Wrap(i18n.T("analytics.legend"), w-4) {
			lines = append(lines, st.Muted.Render(l))
		}
	}
	return strings.Split(tiles.Frame(st, i18n.T("analytics.explain_title"), lines, w), "\n")
}

// loadSections reads what the tiles show.
func loadSections(ctx context.Context, cl client.Client) ([]section, error) {
	s, err := load(ctx, cl)
	if err != nil {
		return nil, err
	}
	servers, err := cl.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	return buildSections(s.health, servers, keys, timeNow()), nil
}

// sortEntries puts the largest counts first, muted ones last.
func sortEntries(es []entry) {
	slices.SortStableFunc(es, func(a, b entry) int {
		if (a.tone == muted) != (b.tone == muted) {
			if a.tone == muted {
				return 1
			}
			return -1
		}
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label))
	})
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the calendar that shades each day by how many deploys and
// verifies it had.
package analytics

import (
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The measures of the calendar: a year of weeks, a column each.
const (
	calWeeks    = 53
	calLabels   = 32
	leastPitch  = 10
	mostPitch   = 34
	monthHeight = 18
)

// ramp are the shades from few to many operations, red for failed ones.
func ramp(s *stage.Stage, failed bool) [4]gg.Color {
	rgb := func(v uint32) gg.Color { return gg.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }
	shades := [4]uint32{0xbccdf5, 0x85a3e8, 0x4a74d4, 0x1e3f96}
	switch {
	case failed && s.Dark:
		shades = [4]uint32{0x5c2723, 0x963b35, 0xe06058, 0xf7b0ab}
	case failed:
		shades = [4]uint32{0xf4c3c0, 0xe7837d, 0xcf4a43, 0x8f1d17}
	case s.Dark:
		shades = [4]uint32{0x233c72, 0x3259ad, 0x5b8cf0, 0xa9c3fb}
	}
	return [4]gg.Color{rgb(shades[0]), rgb(shades[1]), rgb(shades[2]), rgb(shades[3])}
}

// level is the shade of n operations where most is the busiest day, 0 for
// none. While there are few, each has its own shade.
func level(n, most int) int {
	if n <= 0 {
		return 0
	}
	if most <= 4 {
		return n
	}
	return (n*4 + most - 1) / most
}

// calDay is what happened on one day.
type calDay struct{ deploys, verifies, failed int }

func (d calDay) of(kind string) int {
	switch kind {
	case kindDeploy:
		return d.deploys
	case kindVerify:
		return d.verifies
	case kindFailed:
		return d.failed
	}
	return d.deploys + d.verifies
}

// weeksFor are the columns that fill width, with their pitch: a year where
// that is neither too narrow nor too wide for it.
func weeksFor(width float32) (weeks int, pitch float32) {
	width -= calLabels
	pitch = width / calWeeks
	switch {
	case pitch < leastPitch:
		return int(width / leastPitch), leastPitch
	case pitch > mostPitch:
		weeks = int(width/mostPitch) + 1
		return weeks, width / float32(weeks)
	}
	return calWeeks, pitch
}

// dayRadius is that of the square of a day as large as size.
func dayRadius(size float32) float32 {
	if size < 16 {
		return 2
	}
	return 4
}

// calendar is the head, the days and the foot of the calendar of ops, which
// are those of the chosen account.
func (p *Page) calendar(s *stage.Stage, width float32, d *data, from, to time.Time, ops []insight.Op, loading bool) []gg.View {
	matching := 0
	for _, op := range ops {
		if ofKind(op, p.kind) {
			matching++
		}
	}
	title := insight.Count("gui.analytics.ops", matching)
	if loading {
		title = i18n.T("gui.analytics.loading_log")
	}
	sub := p.accountName(d) + ", " + i18n.T("gui.analytics.range", insight.Date(from), insight.Date(to))
	kinds := []stage.Option{
		{Value: kindAll, Label: i18n.T("gui.analytics.kind.all")},
		{Value: kindDeploy, Label: i18n.T("menu.deploy")},
		{Value: kindVerify, Label: i18n.T("menu.verify")},
		{Value: kindFailed, Label: i18n.T("gui.analytics.kind.failed")},
	}
	segment := s.Segment(KindID, kinds, p.kind, width, func(_ *gg.Window, v string) { p.kind = v })
	side := max(s.TextWidth(title, 17, true), s.TextWidth(sub, stage.SizeSmall, false))
	beside := side+16+s.SegmentWidth(kinds) <= width
	titles := stage.Column(min(side+2, width), 2, s.Text(title, s.Colors.Text, 17, true), s.Text(s.Short(sub, stage.SizeSmall, false, width), s.Muted, stage.SizeSmall, false))
	head := stage.Column(width, 10, titles, segment)
	if beside {
		head = stage.Row(width, 16, titles, stage.Gap(), segment)
	}
	views := []gg.View{head}

	weeks, pitch := weeksFor(width)
	views = append(views, p.grid(s, weeks, pitch, from, to, ops))
	if covered := int(to.Sub(from).Hours()/24/7) + 1; covered > weeks {
		views = append(views, s.Paragraph(i18n.T("gui.analytics.calendar_cut", weeks), s.Muted, stage.SizeSmall, false, width))
	}
	return append(views, p.calendarFoot(s, width, loading))
}

// daySquare is the square of a day; one without a color is empty, with a
// hairline so it shows on the card.
func daySquare(s *stage.Stage, c gg.ContainerCfg, size float32) gg.View {
	empty := c.ID != "" && c.Color == (gg.Color{})
	if empty {
		c.Color = s.Soft
	}
	c.Width, c.Height, c.Sizing, c.Radius = size, size, gg.FixedFixed, gg.RadiusPx(dayRadius(size))
	c = stage.Bare(c)
	if empty {
		c.ColorBorder, c.SizeBorder = s.Colors.Line, gg.BorderPx(1)
	}
	return gg.Column(c)
}

// grid draws weeks columns of days up to the week of to. Days outside the
// period are faint, days to come are left out.
func (p *Page) grid(s *stage.Stage, weeks int, pitch float32, from, to time.Time, ops []insight.Op) gg.View {
	gap := float32(3)
	if pitch < 13 {
		gap = 2
	}
	// the squares are whole pixels; what that leaves goes between the weeks
	cell := float32(int(pitch)) - gap
	at := func(week int) float32 {
		return float32(int(float32(week)*(pitch*float32(weeks)-cell)/float32(max(1, weeks-1)) + .01))
	}
	days := map[string]calDay{}
	for _, op := range ops {
		key := op.At.Local().Format(dateLayout)
		x := days[key]
		if op.Deploy {
			x.deploys++
		} else {
			x.verifies++
		}
		if op.Failed {
			x.failed++
		}
		days[key] = x
	}
	most := 0
	for key, x := range days {
		if key >= from.Format(dateLayout) && key <= to.Format(dateLayout) {
			most = max(most, x.of(p.kind))
		}
	}

	today := insight.Midnight(timeNow())
	start := insight.Monday(to).AddDate(0, 0, -7*(weeks-1))
	shades := ramp(s, p.kind == kindFailed)
	faint := s.Soft
	faint.A = 130
	square := func(c gg.ContainerCfg) gg.View { return daySquare(s, c, cell) }
	columns := make([]gg.View, weeks)
	for i := range columns {
		cells := make([]gg.View, 7)
		for r := range cells {
			day := start.AddDate(0, 0, 7*i+r)
			key := day.Format(dateLayout)
			id := "cal_" + key
			switch {
			case day.After(today):
				cells[r] = square(gg.ContainerCfg{})
			case day.Before(from) || day.After(to):
				cells[r] = square(gg.ContainerCfg{Color: faint})
			case p.history.Missing(day):
				cells[r] = s.Details(id, insight.Date(day), []stage.Detail{{Label: i18n.T("gui.analytics.day_missing")}}, square(gg.ContainerCfg{ID: id, Color: s.Track}))
			default:
				x := days[key]
				c := gg.ContainerCfg{ID: id}
				if n := level(x.of(p.kind), most); n > 0 {
					c.Color = shades[n-1]
				}
				lines := []stage.Detail{{Label: i18n.T("gui.analytics.day_none")}}
				if x != (calDay{}) {
					lines = insight.OpLines(s, x.deploys, x.verifies, x.failed)
				}
				cells[r] = s.Details(id, insight.Date(day), lines, square(c))
			}
		}
		columns[i] = stage.At(at(i), 0, stage.Column(cell, gap, cells...))
	}

	width := calLabels + float32(weeks)*pitch
	label := func(x, y float32, text string) gg.View {
		return stage.At(x, y, s.Text(text, s.Muted, stage.SizeSmall, false))
	}
	months := strings.Split(i18n.T("gui.analytics.months"), ",")
	var names []gg.View
	last := float32(-100)
	for i := range weeks {
		monday := start.AddDate(0, 0, 7*i)
		x := calLabels + at(i)
		// a month is named over the week it starts in; the first column only
		// if the next name is far enough
		starts := monday.AddDate(0, 0, 6).Month() != monday.AddDate(0, 0, -1).Month()
		if i == 0 {
			starts = monday.AddDate(0, 0, 20).Month() == monday.Month()
		}
		if m := int(monday.AddDate(0, 0, 6).Month()) - 1; starts && x-last >= 30 && x+24 <= width && m < len(months) {
			names, last = append(names, label(x, 0, months[m])), x
		}
	}
	var weekdays []gg.View
	for i, name := range strings.Split(i18n.T("gui.analytics.weekdays"), ",") {
		weekdays = append(weekdays, label(0, float32(2*i)*(cell+gap)+cell/2-8, name))
	}
	height := 7*(cell+gap) - gap
	return stage.Column(width, 4,
		gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: monthHeight, Sizing: gg.FixedFixed, Content: names})),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(0), Content: []gg.View{
			gg.Canvas(stage.Bare(gg.ContainerCfg{Width: calLabels, Height: height, Sizing: gg.FixedFixed, Content: weekdays})),
			gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width - calLabels, Height: height, Sizing: gg.FixedFixed, Content: columns})),
		}})))
}

// calendarFoot says when the last activity was and what the shades mean.
func (p *Page) calendarFoot(s *stage.Stage, width float32, loading bool) gg.View {
	text := " "
	if ops := p.selected(p.history.Ops); len(ops) > 0 && !loading {
		day := insight.Midnight(ops[0].At)
		today := insight.Midnight(timeNow())
		ago := int(today.Sub(day).Hours()+12) / 24
		when := i18n.T("gui.analytics.days_ago", ago)
		switch ago {
		case 0:
			when = i18n.T("gui.analytics.today")
		case 1:
			when = i18n.T("gui.analytics.yesterday")
		}
		text = i18n.T("gui.analytics.last_active", insight.Date(day), when)
	}
	shades := ramp(s, p.kind == kindFailed)
	legend := []gg.View{s.Text(i18n.T("gui.analytics.less"), s.Muted, stage.SizeSmall, false),
		daySquare(s, gg.ContainerCfg{ID: "cal_legend"}, 12)}
	for _, c := range shades {
		legend = append(legend, daySquare(s, gg.ContainerCfg{Color: c}, 12))
	}
	// the last word needs a little room, or its end is cut
	legend = append(legend, s.Text(i18n.T("gui.analytics.more"), s.Muted, stage.SizeSmall, false), gg.Row(stage.Bare(gg.ContainerCfg{Width: 2, Height: 1, Sizing: gg.FixedFixed})))
	scale := stage.Row(0, 4, legend...)
	words := s.TextWidth(i18n.T("gui.analytics.less"), stage.SizeSmall, false) + s.TextWidth(i18n.T("gui.analytics.more"), stage.SizeSmall, false)
	if s.TextWidth(text, stage.SizeSmall, false)+words+5*16+32 > width {
		return stage.Column(width, 8, s.Paragraph(text, s.Muted, stage.SizeSmall, false, width), scale)
	}
	return stage.Row(width, 16, s.Text(text, s.Muted, stage.SizeSmall, false), stage.Gap(), scale)
}

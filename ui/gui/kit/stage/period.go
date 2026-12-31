// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the calendar for choosing the first and last day of a
// period.

package stage

import (
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Period is a calendar to choose the first and the last day of a period. The
// first press begins it, the second ends it, whichever of them is earlier.
type Period struct {
	From, To time.Time
	// Last is the last day one can choose, zero for any.
	Last time.Time
	// Begin and End are the labels of the two fields, Days is how long the
	// period is.
	Begin, End string
	Days       func(n int) string
	// Quick are periods to choose with one press.
	Quick []Span
	Pick  func(w *gg.Window, from, to time.Time)
}

// Span is a period with a name.
type Span struct {
	Label    string
	From, To time.Time
}

// choosing is a period being chosen.
type choosing struct {
	period func() Period
	// from is the day pressed first, zero before that; at is the day under
	// the pointer or, with the keys, the cursor.
	from, at time.Time
	keys     bool
	// years is set while the months of a year are shown in place of the days.
	years bool
	// begin and end are what is typed, wrong whether it is no period.
	begin, end string
	wrong      bool
}

// IDs in the calendar of a period.
const (
	PeriodBeginID = "period_begin"
	PeriodEndID   = "period_end"
	periodTitle   = "period_title"
)

// QuickID is the ID of the i-th of the quick choices of a calendar.
func QuickID(i int) string { return "quick_" + strconv.Itoa(i) }

const (
	dayCell, dayButton = 36, 32
	monthWidth         = 7 * dayCell
	quickWidth         = 136
	periodPad          = 12
	periodGap          = 20
)

func sameDay(a, b time.Time) bool { return a.Year() == b.Year() && a.YearDay() == b.YearDay() }

// midnight is the day of t without its time.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// openPeriod opens the calendar under the control path of ctx, or closes it.
func openPeriod(ctx gg.EventCtx, path string, period func() Period) {
	w := ctx.Window
	if openAt(w, path) != nil {
		ClosePopups(w)
		return
	}
	p := period()
	openPopup(w, popup{path: path, spot: SpotOf(ctx), month: monthOf(p.To), dates: &choosing{period: period, at: midnight(p.To),
		begin: p.From.Format(dayLayout), end: p.To.Format(dayLayout)}})
}

func (p Period) late(d time.Time) bool { return !p.Last.IsZero() && d.After(p.Last) }

// span is what is marked: the period or, once one has begun, what a press at
// the pointer would make it.
func (c *choosing) span(p Period) (from, to time.Time) {
	if c.from.IsZero() {
		return midnight(p.From), midnight(p.To)
	}
	from, to = c.from, c.at
	if to.Before(from) {
		from, to = to, from
	}
	return from, to
}

// press is a press on the day d.
func (o *popup) press(w *gg.Window, p Period, d time.Time) {
	c := o.dates
	if p.late(d) {
		return
	}
	if c.from.IsZero() {
		c.from, c.at = d, d
		w.InvalidateLayout()
		return
	}
	c.at = d
	from, to := c.span(p)
	o.choose(w, p, from, to)
}

func (o *popup) choose(w *gg.Window, p Period, from, to time.Time) {
	ClosePopups(w)
	w.SetFocus(o.path)
	p.Pick(w, from, to)
}

// typed takes what is in the two fields.
func (o *popup) typed(w *gg.Window, p Period) {
	c := o.dates
	from, e1 := time.ParseInLocation(dayLayout, c.begin, time.Local)
	to, e2 := time.ParseInLocation(dayLayout, c.end, time.Local)
	if c.wrong = e1 != nil || e2 != nil || to.Before(from) || p.late(to); !c.wrong {
		o.choose(w, p, from, to)
	}
	w.InvalidateLayout()
}

// periodKeys moves through the open calendar of path; it reports whether it
// used the key.
func periodKeys(path string, ctx gg.EventCtx) bool {
	w := ctx.Window
	o := openAt(w, path)
	if o == nil || o.dates == nil {
		return false
	}
	c, p := o.dates, o.dates.period()
	d := c.at
	switch ctx.Event.KeyCode {
	case gg.KeyEscape:
		if c.from.IsZero() {
			return escape(path, ctx)
		}
		// first back to the period as it was
		c.from, c.at = time.Time{}, midnight(p.To)
		w.InvalidateLayout()
		ctx.Consume()
		return true
	case gg.KeyLeft:
		d = d.AddDate(0, 0, -1)
	case gg.KeyRight:
		d = d.AddDate(0, 0, 1)
	case gg.KeyUp:
		d = d.AddDate(0, 0, -7)
	case gg.KeyDown:
		d = d.AddDate(0, 0, 7)
	case gg.KeyPageUp:
		d = d.AddDate(0, -1, 0)
	case gg.KeyPageDown:
		d = d.AddDate(0, 1, 0)
	case gg.KeyEnter, gg.KeySpace:
		o.press(w, p, d)
		ctx.Consume()
		return true
	default:
		return false
	}
	if p.late(d) {
		d = midnight(p.Last)
	}
	c.at, c.keys, c.years = d, true, false
	if m := monthOf(d); m.After(o.month) || m.Before(o.month.AddDate(0, -1, 0)) {
		o.month = m
	}
	w.InvalidateLayout()
	ctx.Consume()
	return true
}

// periodMenu is the open calendar: the quick choices beside two months, or one
// if the window is narrow. o.month is the later one.
func (s *Stage) periodMenu(o *popup, ww, wh float32) gg.View {
	c, p := o.dates, o.dates.period()
	months, quick := 2, len(p.Quick) > 0
	side := float32(0)
	if quick {
		side = quickWidth + 2*periodPad
	}
	wide := func() float32 { return side + float32(months)*(monthWidth+periodGap) - periodGap + 2*periodPad }
	if wide() > ww-2*menuEdge {
		months = 1
	}
	if wide() > ww-2*menuEdge {
		quick, side = false, 0
	}
	width := wide()
	inner := width - side - 2*periodPad

	from, to := c.span(p)
	begin, end := c.begin, c.end
	if !c.from.IsZero() {
		begin, end = from.Format(dayLayout), to.Format(dayLayout)
	}
	field := func(id, label, value string, put *string) gg.View {
		return s.Input(Input{ID: id, Label: label, Value: value, Width: (inner - 16 - s.TextWidth("–", SizeText, false)) / 2, Bad: c.wrong,
			Change: func(_ *gg.Window, v string) { *put, c.wrong, c.from = v, false, time.Time{} },
			Enter:  func(w *gg.Window) { o.typed(w, p) }, Escape: func(w *gg.Window) { ClosePopups(w); w.SetFocus(o.path) }})
	}
	days := int(to.Sub(from).Hours()/24+.5) + 1
	const line, weekdays = 32, 28
	main := []gg.View{Row(inner, 8, field(PeriodBeginID, p.Begin, begin, &c.begin), s.Text("–", s.Muted, SizeText, false), field(PeriodEndID, p.End, end, &c.end))}
	var body gg.View
	if c.years {
		body = s.monthsOf(o, p, inner)
	} else {
		var beside []gg.View
		for i := range months {
			beside = append(beside, s.monthDays(o, p, o.month.AddDate(0, i-months+1, 0), i == 0, i == months-1, from, to))
		}
		body = Row(inner, periodGap, beside...)
	}
	high := float32(line + weekdays + 6*dayCell)
	main = append(main, gg.Column(Bare(gg.ContainerCfg{Width: inner, Height: high, Sizing: gg.FixedFixed, Content: []gg.View{body}})), Row(inner, 0, s.Text(p.Days(days), s.Muted, SizeSmall, false)))
	const gap = 10
	tall := controlHeight + high + 18 + 2*gap + 2*periodPad
	content := gg.Column(Bare(gg.ContainerCfg{Width: inner + 2*periodPad, Height: tall, Sizing: gg.FixedFixed, Padding: gg.PadAll(periodPad), Spacing: gg.SpacingPx(gap), Content: main}))
	parts := []gg.View{content}
	if quick {
		var rows []gg.View
		for i, q := range p.Quick {
			row := s.option(QuickID(i), optionRow, sameDay(q.From, from) && sameDay(q.To, to), s.Text(q.Label, s.Colors.Text, SizeText, false))
			row.A11YRole, row.A11YCfg = gg.AccessRoleButton, gg.A11YCfg{A11YLabel: q.Label}
			row.OnClick = func(ctx gg.EventCtx) { o.choose(ctx.Window, p, q.From, q.To); ctx.Consume() }
			rows = append(rows, gg.Row(row))
		}
		parts = []gg.View{gg.Column(Bare(gg.ContainerCfg{Width: side - 1, Height: tall, Sizing: gg.FixedFixed, Padding: gg.PadAll(periodPad), Spacing: gg.NoSpacing, Content: rows})),
			s.LineDown(tall), content}
	}
	x, y := o.place(width, tall, ww, wh)
	return gg.Column(s.floating(layerID, x, y, s.sheet(width, 0, Row(width, 0, parts...))))
}

// monthDays is the month with the days from from to to marked. The arrows are at
// the outer ends of the months.
func (s *Stage) monthDays(o *popup, p Period, month time.Time, first, last bool, from, to time.Time) gg.View {
	c, loc := o.dates, gg.CurrentLocale()
	now := time.Now()
	turn := func(d int) func(*gg.Window) {
		return func(*gg.Window) { o.month = o.month.AddDate(0, d, 0) }
	}
	arrow := func(on bool, id, icon, label string, d int) gg.View {
		if !on {
			return Cell(controlHeight, Row(0, 0))
		}
		return Cell(controlHeight, s.Tool(id, icon, label, turn(d)))
	}
	title := gg.Row(Bare(gg.ContainerCfg{ID: periodTitle + "_" + strconv.Itoa(int(month.Month())), Height: 28, Sizing: gg.FitFixed, Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(4), Radius: gg.RadiusPx(ItemRadius), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
		A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: loc.MonthsFull[month.Month()-1] + " " + strconv.Itoa(month.Year())},
		OnClick: func(ctx gg.EventCtx) { c.years = true; ctx.Window.InvalidateLayout(); ctx.Consume() },
		Content: []gg.View{s.Text(loc.MonthsFull[month.Month()-1]+" "+strconv.Itoa(month.Year()), s.Colors.Text, SizeText, true), s.Icon(IconDown, 14, s.Muted)}}))
	views := []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: monthWidth, Height: 32, Sizing: gg.FixedFixed, VAlign: gg.VAlignMiddle, Spacing: gg.NoSpacing, Content: []gg.View{
		arrow(first, "month_before", IconLeft, "‹", -1), Gap(), title, Gap(), arrow(last, "month_after", IconRight, "›", 1)}})), s.weekdays()}
	d := weekStart(month)
	for range 6 {
		var row []gg.View
		left, right := -1, -1
		for i := range 7 {
			day := d
			d = d.AddDate(0, 0, 1)
			if day.Month() != month.Month() {
				// it is in the month beside this one
				continue
			}
			if !day.Before(from) && !day.After(to) {
				if right = i; left < 0 {
					left = i
				}
			}
			cell := Bare(gg.ContainerCfg{ID: DayID(day), Width: dayButton, Height: dayButton, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ItemRadius), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
				A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: day.Format(dayLayout)},
				OnClick: func(ctx gg.EventCtx) { o.press(ctx.Window, p, day); ctx.Consume() },
				OnMouseMove: func(ctx gg.EventCtx) {
					if !c.from.IsZero() && !c.at.Equal(day) && !p.late(day) {
						c.at, c.keys = day, false
						ctx.Window.InvalidateLayout()
					}
				}})
			ends := sameDay(day, from) || sameDay(day, to)
			fg := s.Colors.Text
			switch {
			case p.late(day):
				fg, cell.Hover, cell.Disabled = s.Control, gg.HoverStyle{}, true
			case ends:
				fg, cell.Color, cell.Hover = white, s.Fill, gg.HoverStyle{}
				cell.A11YState = gg.AccessStateSelected
			case sameDay(day, now):
				fg = s.Accent
			}
			if c.keys && sameDay(day, c.at) {
				s.Ring(&cell)
			}
			cell.Content = []gg.View{s.Text(strconv.Itoa(day.Day()), fg, SizeText, ends || sameDay(day, now))}
			row = append(row, At(float32(i*dayCell)+(dayCell-dayButton)/2, (dayCell-dayButton)/2, gg.Row(cell)))
		}
		if left >= 0 {
			// one band behind the days of a week, not one patch for each
			band := gg.Row(Bare(gg.ContainerCfg{Width: float32((right-left)*dayCell + dayButton), Height: dayButton, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ItemRadius), Color: s.Selected}))
			row = append([]gg.View{At(float32(left*dayCell)+(dayCell-dayButton)/2, (dayCell-dayButton)/2, band)}, row...)
		}
		views = append(views, gg.Canvas(Bare(gg.ContainerCfg{Width: monthWidth, Height: dayCell, Sizing: gg.FixedFixed, Content: row})))
	}
	return Column(monthWidth, 0, views...)
}

// monthsOf is the year of the calendar, to go to one of its months at once.
func (s *Stage) monthsOf(o *popup, p Period, width float32) gg.View {
	c, loc := o.dates, gg.CurrentLocale()
	year := o.month.Year()
	turn := func(d int) func(*gg.Window) {
		return func(*gg.Window) { o.month = o.month.AddDate(d, 0, 0) }
	}
	views := []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: width, Height: 32, Sizing: gg.FixedFixed, VAlign: gg.VAlignMiddle, Spacing: gg.NoSpacing, Content: []gg.View{
		s.Tool("month_before", IconLeft, "‹", turn(-1)), Gap(), s.Text(strconv.Itoa(year), s.Colors.Text, SizeText, true), Gap(), s.Tool("month_after", IconRight, "›", turn(1))}}))}
	const each, gap = 3, 8
	wide := (width - (each-1)*gap) / each
	for i := 0; i < 12; i += each {
		var row []gg.View
		for m := i; m < i+each; m++ {
			first := time.Date(year, time.Month(m+1), 1, 0, 0, 0, 0, time.Local)
			b := Bare(gg.ContainerCfg{ID: "period_month_" + strconv.Itoa(m+1), Width: wide, Height: 48, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ItemRadius), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
				A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: loc.MonthsFull[m]},
				OnClick: func(ctx gg.EventCtx) {
					o.month, c.years = first, false
					ctx.Window.InvalidateLayout()
					ctx.Consume()
				}})
			fg := s.Colors.Text
			switch {
			case p.late(first):
				fg, b.Hover, b.Disabled = s.Control, gg.HoverStyle{}, true
			case first.Equal(o.month):
				fg, b.Color, b.Hover = s.Accent, s.Selected, gg.HoverStyle{}
			}
			b.Content = []gg.View{s.Text(loc.MonthsFull[m], fg, SizeText, false)}
			row = append(row, gg.Row(b))
		}
		views = append(views, Row(width, gap, row...))
	}
	return Column(width, gap, views...)
}

// weekStart is the first day of the week the month begins in.
func weekStart(month time.Time) time.Time {
	return month.AddDate(0, 0, -((int(month.Weekday()) - int(gg.CurrentLocale().Date.FirstDayOfWeek) + 7) % 7))
}

// weekdays is the line over the days of a month.
func (s *Stage) weekdays() gg.View {
	loc := gg.CurrentLocale()
	row := make([]gg.View, 7)
	for i := range row {
		row[i] = gg.Row(Bare(gg.ContainerCfg{Width: dayCell, Height: 28, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(loc.WeekdaysShort[(int(loc.Date.FirstDayOfWeek)+i)%7], s.Muted, SizeSmall, false)}}))
	}
	return Row(0, 0, row...)
}

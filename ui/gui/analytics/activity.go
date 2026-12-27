// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The periods and the kinds of operations to show.
const (
	period30     = "30"
	period90     = "90"
	periodMonth  = "month"
	periodYear   = "year"
	periodCustom = "custom"

	kindAll    = "all"
	kindDeploy = "deploy"
	kindVerify = "verify"
	kindFailed = "failed"
)

// dateLayout is how the date fields are written.
const dateLayout = "2006-01-02"

// span is the first and the last day of the shown period.
func (p *Page) span(now time.Time) (from, to time.Time) {
	today := insight.Midnight(now)
	switch p.period {
	case period30:
		return today.AddDate(0, 0, -29), today
	case period90:
		return today.AddDate(0, 0, -89), today
	case periodMonth:
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		return first.AddDate(0, -1, 0), first.AddDate(0, 0, -1)
	case periodCustom:
		return p.from, p.to
	}
	return time.Date(today.Year(), 1, 1, 0, 0, 0, 0, today.Location()), today
}

// own shows the period from from to to in the date fields.
func (p *Page) own(from, to time.Time) {
	p.period, p.from, p.to = periodCustom, from, to
	p.fromText, p.toText = from.Format(dateLayout), to.Format(dateLayout)
}

// typed are the dates of the fields, ok if both are and in order.
func (p *Page) typed() (from, to time.Time, ok bool) {
	from, e1 := time.ParseInLocation(dateLayout, strings.TrimSpace(p.fromText), time.Local)
	to, e2 := time.ParseInLocation(dateLayout, strings.TrimSpace(p.toText), time.Local)
	return from, to, e1 == nil && e2 == nil && !from.After(to)
}

// readLog reads the audit log back to from, on top of h.
func (p *Page) readLog(w *gg.Window, h insight.History, from time.Time) {
	p.histGen++
	gen := p.histGen
	p.histLoading = true
	kit.Load(w, func(ctx context.Context) (insight.History, error) { return insight.ReadHistory(ctx, p.cl, h, from) },
		func(_ *gg.Window, h insight.History, err error) {
			if gen != p.histGen {
				return
			}
			p.histLoading, p.histErr = false, err
			if err == nil {
				p.history = h
			}
		})
}

// within tells whether op is of a day from from to to.
func onDays(op insight.Op, from, to time.Time) bool {
	return !op.At.Before(from) && op.At.Before(to.AddDate(0, 0, 1))
}

func ofKind(op insight.Op, kind string) bool {
	switch kind {
	case kindDeploy:
		return op.Deploy
	case kindVerify:
		return !op.Deploy
	case kindFailed:
		return op.Failed
	}
	return true
}

// selected are the ops of the chosen account, all of them for none.
func (p *Page) selected(ops []insight.Op) []insight.Op {
	if p.account == 0 {
		return ops
	}
	id := insight.AccountKey(p.account)
	var out []insight.Op
	for _, op := range ops {
		if op.Account == id {
			out = append(out, op)
		}
	}
	return out
}

// accountName is the address of the chosen account, or that all are.
func (p *Page) accountName(d *data) string {
	if i := slices.IndexFunc(d.accounts, func(a client.Account) bool { return a.Id == p.account }); i >= 0 {
		return d.accounts[i].Address()
	}
	return i18n.T("analytics.all_accounts")
}

// activity is what was deployed and verified in a period.
func (p *Page) activity(w *gg.Window, s *stage.Stage, width float32, d *data) gg.View {
	now := timeNow()
	from, to := p.span(now)
	if p.histErr == nil && !p.histLoading && !p.history.Covers(from) {
		p.readLog(w, p.history, from)
	}
	loading := !p.history.Covers(from)
	title := s.Section(i18n.T("analytics.activity"))
	views := []gg.View{title}
	if p.histErr != nil {
		views = append(views, s.Banner(width, stage.ToneBad, stage.IconWarn, i18n.T("analytics.log_error"), p.histErr.Error(),
			s.Button(stage.Button{ID: RetryID + "_log", Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: p.histLoading, Do: func(w *gg.Window) {
				p.histErr = nil
				p.readLog(w, p.history, from)
			}})))
		if loading {
			return stage.Column(width, within, views...)
		}
	}
	if p.history.Complete && len(p.history.Ops) == 0 {
		return stage.Column(width, within, append(views, p.never(s, width))...)
	}
	var all []insight.Op
	for _, op := range p.history.Ops {
		if onDays(op, from, to) {
			all = append(all, op)
		}
	}
	own := p.selected(all)
	views[0] = stage.Row(width, 16, title, stage.Gap(), p.accountPicker(s, min(268, width/2), d))
	views = append(views, p.periods(s, width, from, to), p.tiles(s, width, own, loading))
	if p.history.Missing(from) {
		views = append(views, s.Paragraph(i18n.T("analytics.partial", p.history.Read, insight.Date(p.history.Since)), s.Warn, stage.SizeSmall, false, width))
	}
	inner := width - 32
	var box []gg.View
	if !loading && len(own) == 0 {
		box = append(box, p.quiet(s, inner))
	} else {
		box = append(box, p.calendar(s, inner, d, from, to, own, loading)...)
	}
	parts := []gg.View{stage.Inset(width, within, box...)}
	if !loading && len(all) > 0 {
		parts = append(parts, stage.Inset(width, within, p.perAccount(s, inner, d, all)))
	}
	return stage.Column(width, within, append(views, gg.Column(s.Sheet(width, "", nil, parts...)))...)
}

// accountPicker chooses whose activity is shown.
func (p *Page) accountPicker(s *stage.Stage, width float32, d *data) gg.View {
	accounts := slices.Clone(d.accounts)
	slices.SortStableFunc(accounts, func(a, b client.Account) int { return cmp.Compare(a.Address(), b.Address()) })
	options := []stage.Option{{Value: "", Label: i18n.T("analytics.all_accounts")}}
	for _, a := range accounts {
		options = append(options, stage.Option{Value: insight.AccountKey(a.Id), Label: a.Address()})
	}
	chosen := ""
	if p.account != 0 {
		chosen = insight.AccountKey(p.account)
	}
	return s.Picker(stage.Picker{ID: AccountID, Icon: stage.IconAccount, Label: i18n.T("account.entity_singular"), Prefix: i18n.T("analytics.account_prefix"), Width: width,
		Options: options, Values: []string{chosen}, Search: len(accounts) > 8, Pick: func(_ *gg.Window, values []string) {
			p.account = 0
			if len(values) > 0 {
				id, _ := strconv.ParseInt(values[0], 10, 64)
				p.account = client.AccountId(id)
			}
		}})
}

// periods choose the period. Its first and last day are at the other end of
// the line, as fields for one's own.
func (p *Page) periods(s *stage.Stage, width float32, from, to time.Time) gg.View {
	const dateField, between = 150, 16
	options := []stage.Option{}
	for _, v := range []string{period30, period90, periodMonth, periodYear, periodCustom} {
		options = append(options, stage.Option{Value: v, Label: i18n.T("analytics.period." + v)})
	}
	choose := s.Segment(PeriodID, options, p.period, width, func(_ *gg.Window, v string) {
		if v == periodCustom {
			if p.period != periodCustom {
				p.own(p.span(timeNow()))
			}
			return
		}
		p.period = v
	})
	_, _, ok := p.typed()
	own := p.period == periodCustom
	var days gg.View
	var wide float32
	if own {
		field := func(id, label, value string, change func(string)) gg.View {
			return s.Input(stage.Input{ID: id, Label: i18n.T(label), Value: value, Width: dateField, Date: true, Bad: !ok, Change: func(_ *gg.Window, v string) {
				change(v)
				if f, t, ok := p.typed(); ok {
					p.from, p.to = f, t
				}
			}})
		}
		wide = 2*dateField + 2*8 + s.TextWidth("–", stage.SizeText, false)
		days = stage.Row(0, 8, field(FromID, "analytics.from", p.fromText, func(v string) { p.fromText = v }),
			s.Text("–", s.Muted, stage.SizeText, false), field(ToID, "analytics.to", p.toText, func(v string) { p.toText = v }))
	} else {
		text := i18n.T("analytics.range", insight.Date(from), insight.Date(to))
		wide = 16 + 8 + s.TextWidth(text, stage.SizeText, false)
		days = stage.Row(0, 8, s.Icon(stage.IconDate, 16, s.Muted), s.Text(text, s.Muted, stage.SizeText, false))
	}
	views := []gg.View{stage.Row(width, 0, choose, stage.Gap(), days)}
	if s.SegmentWidth(options)+between+wide > width {
		views = []gg.View{choose, days}
	}
	if own && !ok {
		views = append(views, s.Paragraph(i18n.T("analytics.range_bad"), s.Bad, stage.SizeSmall, false, width))
	}
	return stage.Column(width, 12, views...)
}

// tally counts what was done in a period.
type tally struct {
	deploys, verifies, failed  int
	deployed, verified, broken map[string]bool
	days                       map[string]bool
	last                       time.Time
}

func count(ops []insight.Op) tally {
	t := tally{deployed: map[string]bool{}, verified: map[string]bool{}, broken: map[string]bool{}, days: map[string]bool{}}
	for _, op := range ops {
		if op.Deploy {
			t.deploys++
			t.deployed[op.Account] = true
		} else {
			t.verifies++
			t.verified[op.Account] = true
		}
		if op.Failed {
			t.failed++
			t.broken[op.Account] = true
		}
		t.days[op.At.Local().Format(dateLayout)] = true
		if op.At.After(t.last) {
			t.last = op.At
		}
	}
	return t
}

// tiles are the four numbers of the period.
func (p *Page) tiles(s *stage.Stage, width float32, ops []insight.Op, loading bool) gg.View {
	t := count(ops)
	on := func(m map[string]bool) string { return insight.Count("analytics.on_accounts", len(m)) }
	failed, days := i18n.T("analytics.no_failures"), i18n.T("analytics.in_period")
	if t.failed > 0 {
		failed = on(t.broken)
	}
	if !t.last.IsZero() {
		days = i18n.T("analytics.last_on", insight.Day(t.last))
	}
	tiles := [4][3]string{
		{strconv.Itoa(t.deploys), i18n.T("analytics.tile.deploys"), on(t.deployed)},
		{strconv.Itoa(t.verifies), i18n.T("analytics.tile.verifies"), on(t.verified)},
		{strconv.Itoa(t.failed), i18n.T("analytics.tile.failed"), failed},
		{strconv.Itoa(len(t.days)), i18n.T("analytics.tile.days"), days},
	}
	per := 4
	if width < 620 {
		per = 2
	}
	each := (width - float32(per-1)*within) / float32(per)
	views := make([]gg.View, len(tiles))
	for i, x := range tiles {
		if loading {
			x[0], x[2] = "…", " "
		}
		room := each - 32
		c := s.Card(each,
			s.Text(x[0], s.Colors.Text, stage.SizeTitle, true),
			s.Text(s.Short(x[1], stage.SizeText, false, room), s.Colors.Text, stage.SizeText, false),
			s.Text(s.Short(x[2], stage.SizeSmall, false, room), s.Muted, stage.SizeSmall, false))
		c.Padding, c.Spacing = gg.PadAll(16), gg.SpacingPx(4)
		views[i] = gg.Column(c)
	}
	return stage.Flow(width, within, views...)
}

// never is shown while nothing was deployed or verified at all.
func (p *Page) never(s *stage.Stage, width float32) gg.View {
	c := s.Card(width, s.Empty(width-2, insight.ActivityPicture(s), i18n.T("analytics.never_title"), i18n.T("analytics.never_text"),
		s.Button(stage.Button{ID: FirstDeployID, Label: i18n.T("menu.deploy"), Kind: stage.Primary, Icon: stage.IconUpload,
			Do: func(w *gg.Window) { deploy.Open(w, deploy.Deploy, p.cl, p.Refresh) }})))
	c.Padding = gg.PadVH(24, 0)
	return gg.Column(c)
}

// quiet says that nothing happened in the period and offers the last one in
// which something did.
func (p *Page) quiet(s *stage.Stage, width float32) gg.View {
	views := []gg.View{s.Centered(i18n.T("analytics.quiet_title"), s.Colors.Text, stage.SizeText, true, width)}
	// newest first
	ops := p.selected(p.history.Ops)
	text := i18n.T("analytics.quiet_unknown")
	if len(ops) > 0 {
		text = i18n.T("analytics.quiet_text", insight.Date(ops[0].At))
	}
	views = append(views, s.Centered(text, s.Muted, stage.SizeText, false, min(460, width)))
	if len(ops) > 0 {
		last := insight.Midnight(ops[0].At)
		views = append(views, s.Button(stage.Button{ID: LastID, Label: i18n.T("analytics.show_last"), Do: func(*gg.Window) { p.own(last.AddDate(0, 0, -29), last) }}))
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Padding: gg.PadVH(32, 0), Spacing: gg.SpacingPx(10), Content: views}))
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws what opens below a rule: the keys it names and the accounts
// it lets them into.

package tags

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Measures of what opens below a rule. Its height is reckoned, as the list
// asks for it before it draws.
const (
	whomPad  = 16
	whomLine = 20
	// whomHead is the title of a side, whomName a name of one line
	whomHead = 44
	whomName = 32
	whomFoot = 32
	// whomGap is between the two sides, where the rule is
	whomGap = 48
	// whomBelow is the room to the next rule
	whomBelow = 8
	// whomMost is how many names a side has at most
	whomMost = 5
	// whomBeside is the room the sides need to be beside each other
	whomBeside = 440
)

// whom are the keys a rule names and the accounts it lets them into, for as
// long as it is open.
type whom struct {
	keys     []client.PublicKey
	accounts []client.Account
	closing  bool
	// share is how far it is open
	share float32
}

// whomID is the ID of what opens below the rule id.
func whomID(id client.RuleId) string { return RulesID + "_whom_" + strconv.Itoa(int(id)) }

// ruleOpenID is the ID of the button that opens the rule id.
func ruleOpenID(id client.RuleId) string { return RulesID + "_open_" + strconv.Itoa(int(id)) }

// matching are the keys and the active accounts that r is about, the expired
// keys last.
func (set *ruleSet) matching(r client.Rule) (keys []client.PublicKey, accounts []client.Account) {
	now := time.Now()
	var expired []client.PublicKey
	for _, k := range set.keys {
		switch {
		case !r.MatchesKey(k):
		case client.Expired(k.ExpiresAt, now):
			expired = append(expired, k)
		default:
			keys = append(keys, k)
		}
	}
	for _, a := range set.accounts {
		if a.IsActive && r.MatchesAccount(a.Id, a.Tags) {
			accounts = append(accounts, a)
		}
	}
	return append(keys, expired...), accounts
}

// isOpen reports whether r shows whom it lets in.
func (p *Rules) isOpen(id client.RuleId) bool { return p.open[id] != nil && !p.open[id].closing }

// toggle opens r to show whom it lets in where, or closes it.
func (p *Rules) toggle(w *gg.Window, r ruleRecord) {
	id := r.rule.Id
	if o := p.open[id]; o != nil {
		o.closing = !o.closing
		return
	}
	o := &whom{}
	o.keys, o.accounts = p.matching(r.rule)
	p.open[id] = o
	stage.Begin(w, whomID(id))
}

// reopen looks the names of the open rules up again.
func (p *Rules) reopen() {
	for id, o := range p.open {
		found := false
		for _, r := range p.records {
			if r.rule.Id == id {
				o.keys, o.accounts = p.matching(r.rule)
				found = true
			}
		}
		if !found && !p.closing[id] {
			delete(p.open, id)
		}
	}
}

// openings moves what opens or closes on.
func (p *Rules) openings(w *gg.Window) {
	for id, o := range p.open {
		to := float32(1)
		if o.closing {
			to = 0
		}
		if o.share = stage.Move(w, whomID(id), to, stage.Swift); o.closing && o.share <= 0 {
			delete(p.open, id)
		}
	}
}

// whomEntry is a name on a side of an open rule.
type whomEntry struct {
	id, label string
	// lines are label as it fits
	lines []string
	icon  string
	to    kit.Place
	// expires is set for a key that has expired or soon will, waits for an
	// account that has yet to be deployed to
	expires      time.Time
	gone, waits  bool
	badge        string
	tone         kit.Tone
	link         bool
	height, room float32
}

// whomSide is what one side of an open rule shows.
type whomSide struct {
	title, tag, icon string
	none             bool
	entries          []whomEntry
	height           float32
}

// whomSizes are the measures of what opens below a rule in a row width wide,
// with what it shows.
type whomSizes struct {
	// left is the room before it, inner that in it, side that of a side
	left, inner, side float32
	// beside is set where the accounts have room beside the keys
	beside         bool
	keys, accounts whomSide
	lines          int
	hint           []string
	height         float32
}

func (p *Rules) whomSizes(s *stage.Stage, width float32, r ruleRecord, o *whom) whomSizes {
	z := whomSizes{left: ruleCheck}
	if width < 420 {
		z.left = 4
	}
	z.inner = width - z.left - 2*whomPad - 4
	z.side, z.beside = z.inner, z.inner >= whomBeside
	if z.beside {
		z.side = float32(int((z.inner - whomGap) / 2))
	}
	z.lines = len(s.Lines(r.sentence(), stage.SizeText, true, z.inner))
	z.keys, z.accounts = p.whomKeys(s, z.side, r, o), p.whomAccounts(s, z.side, r, o)
	body := z.keys.height + whomGap + z.accounts.height
	if z.beside {
		body = max(z.keys.height, z.accounts.height)
		z.keys.height, z.accounts.height = body, body
	}
	z.height = 2*whomPad + float32(z.lines)*whomLine + 12 + body + 12 + whomFoot + whomBelow
	if text, _ := r.hint(); text != "" {
		z.hint = s.Lines(text, stage.SizeSmall, false, z.inner-22)
		z.height += float32(len(z.hint))*whomLine + 4
	}
	return z
}

// whomKeys is the side of the keys, width wide.
func (p *Rules) whomKeys(s *stage.Stage, width float32, r ruleRecord, o *whom) whomSide {
	d := whomSide{tag: r.rule.PublicKeyTag, icon: stage.IconKey}
	d.title, d.none = r.count(false)
	now := time.Now()
	return d.fill(s, width, "publickeys", len(o.keys), func(i int) whomEntry {
		k := o.keys[i]
		key := strconv.Itoa(int(k.Id))
		e := whomEntry{id: key, label: cmp.Or(k.Comment, k.Description, k.Algorithm), icon: stage.IconKey, to: kit.Place{Page: "publickeys", Key: key}}
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			e.gone, e.expires = true, k.ExpiresAt
		case client.ExpirySoon:
			e.expires = k.ExpiresAt
		}
		return e
	})
}

// whomAccounts is the side of the accounts, width wide.
func (p *Rules) whomAccounts(s *stage.Stage, width float32, r ruleRecord, o *whom) whomSide {
	d := whomSide{tag: r.rule.AccountTag, icon: stage.IconAccount}
	d.title, d.none = r.count(true)
	return d.fill(s, width, "accounts", len(o.accounts), func(i int) whomEntry {
		a := o.accounts[i]
		key := strconv.Itoa(int(a.Id))
		return whomEntry{id: key, label: a.Address(), icon: stage.IconAccount, waits: p.dirty[a.Id], to: kit.Place{Page: "accounts", Key: key}}
	})
}

// nameLines breaks a name that is wider than width into two lines: before the
// host if it has one, so that both tell it from similar names where they are
// cut.
func nameLines(s *stage.Stage, name string, width float32) []string {
	name = strings.Join(strings.Fields(name), " ")
	short := func(text string) string { return s.Short(text, stage.SizeText, false, width) }
	if s.TextWidth(name, stage.SizeText, false) <= width {
		return []string{name}
	}
	if i := strings.LastIndex(name, "@") + 1; i > 1 && i < len(name) {
		return []string{short(name[:i]), short(name[i:])}
	}
	lines := s.Lines(name, stage.SizeText, false, width)
	if len(lines) == 1 {
		return lines
	}
	return []string{lines[0], short(strings.TrimSpace(strings.TrimPrefix(name, lines[0])))}
}

// fill gives d the first of its n names, and a link to all of them on page
// where there are more.
func (d whomSide) fill(s *stage.Stage, width float32, page string, n int, of func(int) whomEntry) whomSide {
	d.height = whomHead + 1 + 2*4
	shown := n
	if n > whomMost {
		shown = whomMost - 1
	}
	for i := range shown {
		e := of(i)
		e.id = page + "_" + e.id
		e.room = width - 2*12 - 14 - 8
		if !e.expires.IsZero() {
			// where there is no room for both, the name is worth more
			text, tone, _ := ExpiryText(e.expires)
			if wide := s.PillWidth(text) + 10; e.room-wide >= 110 {
				e.badge, e.tone, e.room = text, tone, e.room-wide
			}
		}
		if e.waits {
			e.room -= 14 + 8
		}
		e.lines = nameLines(s, e.label, e.room)
		e.height = whomName + float32(len(e.lines)-1)*whomLine
		d.entries = append(d.entries, e)
	}
	if rest := n - shown; rest > 0 {
		to := kit.Place{Page: page}
		if d.tag != "" {
			// all of them are on the page of the side, by the same tag
			to.Filters = map[string][]string{"tag": {d.tag}}
		}
		text := i18n.T("gui.rules.preview_more", rest)
		d.entries = append(d.entries, whomEntry{id: page + "_all", label: text, lines: []string{text}, link: true, to: to, height: whomName})
	}
	for _, e := range d.entries {
		d.height += e.height
	}
	if n == 0 {
		d.height += whomName
	}
	return d
}

// sentence says what the rule of r allows.
func (r ruleRecord) sentence() string { return Sentence(r.rule, r.keyName, r.accountName) }

// hint is what is odd about r: that it lets nobody in, which warns, or that
// another rule already allows all of it.
func (r ruleRecord) hint() (text string, warns bool) {
	if r.idleText != "" {
		return r.idleText, true
	}
	return r.coveredText, false
}

// fixed is a row of exactly that size.
func fixed(width, height float32, align gg.VerticalAlign, v ...gg.View) gg.View {
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, VAlign: align, Spacing: gg.SpacingPx(6), Content: v}))
}

// view draws the side as a card width wide. A name leads to its page.
func (d whomSide) view(s *stage.Stage, id string, width float32, hue gg.Color) gg.View {
	fg := s.Colors.Text
	if d.none {
		fg = s.Warn
	}
	const pad = 12
	short := s.Short(d.title, stage.SizeText, true, width-2*pad-32)
	title := s.Text(short, fg, stage.SizeText, true)
	if short != d.title {
		title = s.Hint(id+"_"+d.icon+"_title", d.title, title)
	}
	head := []gg.View{s.Tile(d.icon, 24, s.Accent, s.Selected), title}
	if room := width - 2*pad - 32 - 12 - s.TextWidth(d.title, stage.SizeText, true); d.tag != "" && room >= 70 {
		head = append(head, stage.Gap(), s.Tag(stage.Tag{Text: s.Short(d.tag, stage.SizeSmall, false, min(150, room-30)), Color: hue}))
	}
	rows := make([]gg.View, 0, len(d.entries)+1)
	for _, e := range d.entries {
		rowID := id + "_" + e.id
		var views []gg.View
		if e.link {
			views = append(views, s.Text(e.label, s.Accent, stage.SizeText, false), s.Icon(stage.IconRight, 14, s.Accent))
		} else {
			fg, mark := s.Colors.Text, s.Muted
			if e.gone {
				fg = s.Muted
			}
			lines := make([]gg.View, len(e.lines))
			for i, l := range e.lines {
				lines[i] = s.Text(l, fg, stage.SizeText, false)
			}
			views = append(views, s.Icon(e.icon, 14, mark), stage.Column(e.room, 1, lines...))
			if e.badge != "" {
				views = append(views, s.Hint(rowID+"_expires", Moment(e.expires), s.Badge(e.badge, e.tone)))
			}
			if e.waits {
				views = append(views, s.Hint(rowID+"_waits", i18n.T("gui.account.state.dirty"), s.Icon(stage.IconUpload, 14, s.Warn)))
			}
		}
		view := gg.Row(stage.Bare(gg.ContainerCfg{ID: rowID, Width: width - 2*4, Height: e.height, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, pad-4), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
			A11YRole: gg.AccessRoleLink, A11YCfg: gg.A11YCfg{A11YLabel: e.label}, Content: views,
			OnClick: func(ctx gg.EventCtx) { kit.GoTo(ctx.Window, e.to); ctx.Consume() }}))
		if slices.ContainsFunc(e.lines, func(l string) bool { return strings.HasSuffix(l, "…") }) {
			view = s.Hint(rowID+"_tip", e.label, view)
		}
		rows = append(rows, view)
	}
	if len(rows) == 0 {
		rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Height: whomName, Sizing: gg.FillFixed, Padding: gg.PadVH(0, pad-4), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(i18n.T("gui.rules.preview_none"), s.Muted, stage.SizeText, false)}})))
	}
	c := s.Card(width,
		gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: whomHead, Sizing: gg.FixedFixed, Padding: gg.PadVH(0, pad), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: head})),
		s.Line(),
		gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(4), Spacing: gg.NoSpacing, Content: rows})))
	c.Height, c.Sizing, c.Radius = d.height, gg.FixedFixed, gg.RadiusPx(10)
	return gg.Column(c)
}

// whomLink is what joins the two sides: a line with an arrow on it.
func whomLink(s *stage.Stage, beside bool, width float32) gg.View {
	const size = 26
	circle := stage.Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, Radius: gg.RadiusPx(size / 2),
		HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{s.Icon(stage.IconRight, 14, s.Accent)}})
	// Bare has no border
	circle.SizeBorder = gg.BorderPx(.5)
	line := stage.Bare(gg.ContainerCfg{Width: whomGap, Height: 1.5, Sizing: gg.FixedFixed, Color: s.Control, Radius: gg.NoRadius})
	c := stage.Bare(gg.ContainerCfg{Width: whomGap, Height: whomHead, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle})
	if !beside {
		line.Width, line.Height = line.Height, line.Width
		circle.Content = []gg.View{s.Icon(stage.IconDown, 14, s.Accent)}
		c.Width, c.Height = width, whomGap
	}
	c.Content = []gg.View{gg.Row(line), gg.Row(circle)}
	return gg.Stack(c)
}

// whom shows what r allows in words, and the names behind it.
func (p *Rules) whom(s *stage.Stage, width float32, r ruleRecord, o *whom) gg.View {
	z := p.whomSizes(s, width, r, o)
	id := whomID(r.rule.Id)
	keyHue, _ := kit.Hue(p.meta.Color(r.rule.PublicKeyTag))
	accountHue, _ := kit.Hue(p.meta.Color(r.rule.AccountTag))
	sides := []gg.View{z.keys.view(s, id, z.side, keyHue), whomLink(s, z.beside, z.inner), z.accounts.view(s, id, z.side, accountHue)}
	body := stage.Column(z.inner, 0, sides...)
	if z.beside {
		body = gg.Row(stage.Bare(gg.ContainerCfg{Width: z.inner, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, VAlign: gg.VAlignTop, Content: sides}))
	}
	space := func(height float32) gg.View { return fixed(z.inner, height, gg.VAlignTop) }
	content := []gg.View{fixed(z.inner, float32(z.lines)*whomLine, gg.VAlignTop, s.Paragraph(r.sentence(), s.Colors.Text, stage.SizeText, true, z.inner))}
	if text, warns := r.hint(); text != "" {
		icon, fg := stage.IconInfo, s.Muted
		if warns {
			icon, fg = stage.IconWarn, s.Warn
		}
		content = append(content, space(4), fixed(z.inner, float32(len(z.hint))*whomLine, gg.VAlignTop, s.Icon(icon, 16, fg), s.Paragraph(text, fg, stage.SizeSmall, false, z.inner-22)))
	}
	// the end of the rule is beside what changes it
	button := i18n.T("gui.rules.edit_expiry")
	until, wide := s.Text(ExpirySentence(r.rule.ExpiresAt), s.Muted, stage.SizeSmall, false), s.PillWidth(ExpirySentence(r.rule.ExpiresAt))
	if !r.rule.ExpiresAt.IsZero() {
		until = ExpiryBadge(s, id+"_expires", r.rule.ExpiresAt)
	}
	foot := []gg.View{until, stage.Gap()}
	if wide+s.ButtonWidth(button)+24+12 > z.inner {
		foot = nil
	}
	foot = append(foot, s.Button(stage.Button{ID: id + "_edit", Label: button, Icon: stage.IconDate, Do: func(w *gg.Window) { p.edit(w, r) }}))
	content = append(content, space(12), body, space(12), fixed(z.inner, whomFoot, gg.VAlignMiddle, foot...))
	area := gg.Column(stage.Bare(gg.ContainerCfg{ID: id, Width: width - z.left - 4, Height: z.height - whomBelow, Sizing: gg.FixedFixed, Color: s.Soft, Radius: gg.RadiusPx(14), Padding: gg.PadAll(whomPad), Spacing: gg.NoSpacing,
		A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YLabel: r.sentence()}, Content: content}))
	c := stage.Bare(gg.ContainerCfg{Width: width, Height: z.height * o.share, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Clip: o.share < 1, Padding: gg.NewPadding(0, 0, 0, z.left), Content: []gg.View{area},
		// a click beside the names does not reach the list
		OnClick: func(ctx gg.EventCtx) { stage.ClosePopups(ctx.Window); ctx.Consume() }})
	stage.Fade(&c, o.share)
	return gg.Column(c)
}

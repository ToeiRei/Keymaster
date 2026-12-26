// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"strconv"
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
	whomPad  = 12
	whomLine = 20
	whomName = 24
	whomFoot = 24
	// whomBelow is the room to the next rule
	whomBelow = 8
	// whomMost is how many names a side has at most
	whomMost = 5
)

// whom are the keys a rule lets in and the accounts it lets them into, for as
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

// matching are the keys that have not expired and the active accounts that r
// is about.
func (set *ruleSet) matching(r client.Rule) (keys []client.PublicKey, accounts []client.Account) {
	now := time.Now()
	for _, k := range set.keys {
		if !client.Expired(k.ExpiresAt, now) && r.MatchesKey(k) {
			keys = append(keys, k)
		}
	}
	for _, a := range set.accounts {
		if a.IsActive && r.MatchesAccount(a.Id, a.Tags) {
			accounts = append(accounts, a)
		}
	}
	return keys, accounts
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

// whomSizes are the measures of what opens below a rule in a row width wide.
type whomSizes struct {
	// left is the room before it, inner that in it, side that of the names
	left, inner, side float32
	// beside is set where the accounts have room beside the keys
	beside bool
	lines  int
	hint   []string
	height float32
}

func (p *Rules) whomSizes(s *stage.Stage, width float32, r ruleRecord, o *whom) whomSizes {
	z := whomSizes{left: ruleCheck}
	if width < 420 {
		z.left = 4
	}
	z.inner = width - z.left - 2*whomPad - 4
	z.side, z.beside = z.inner, z.inner >= 300
	if z.beside {
		z.side = float32(int((z.inner - 32) / 2))
	}
	z.lines = len(s.Lines(r.sentence(), stage.SizeText, true, z.inner))
	names := func(n int) float32 { return whomLine + whomName*float32(max(1, min(n, whomMost))) }
	keys, accounts := names(len(o.keys)), names(len(o.accounts))
	body := max(keys, accounts)
	if !z.beside {
		body = keys + 8 + accounts
	}
	z.height = 2*whomPad + float32(z.lines)*whomLine + 10 + body + 6 + whomFoot + whomBelow
	if text, _ := r.hint(); text != "" {
		z.hint = s.Lines(text, stage.SizeSmall, false, z.inner-22)
		z.height += float32(len(z.hint))*whomLine + 4
	}
	return z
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

// whom shows what r allows in words, and the names behind it.
func (p *Rules) whom(s *stage.Stage, width float32, r ruleRecord, o *whom) gg.View {
	z := p.whomSizes(s, width, r, o)
	id := whomID(r.rule.Id)
	fixed := func(width, height float32, align gg.VerticalAlign, v ...gg.View) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, VAlign: align, Spacing: gg.SpacingPx(6), Content: v}))
	}
	// a name leads to its page
	name := func(id, icon, label string, fg gg.Color, do func(*gg.Window)) gg.View {
		const pad = 6
		room := z.side - 2*pad
		var views []gg.View
		if icon != "" {
			views, room = append(views, s.Icon(icon, 14, s.Muted)), room-20
		}
		short := s.Short(label, stage.SizeText, false, room)
		view := gg.Row(stage.Bare(gg.ContainerCfg{ID: id, Height: whomName, Sizing: gg.FitFixed, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, pad), Spacing: gg.SpacingPx(6), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Selected},
			A11YRole: gg.AccessRoleLink, A11YCfg: gg.A11YCfg{A11YLabel: label}, Content: append(views, s.Text(short, fg, stage.SizeText, false)),
			OnClick: func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() }}))
		if short != label {
			view = s.Hint(id+"_tip", label, view)
		}
		// the text and not the area is in line with the title
		return stage.Outset(z.side, pad, view)
	}
	// all of a side are on the page of the keys or accounts, by the same tag
	side := func(title string, n int, of func(int) (string, string, kit.Place), icon, page, tag string) gg.View {
		views := []gg.View{fixed(z.side, whomLine, gg.VAlignTop, s.Text(title, s.Muted, stage.SizeSmall, false))}
		shown := n
		if n > whomMost {
			shown = whomMost - 1
		}
		for i := range shown {
			key, label, to := of(i)
			views = append(views, name(id+"_"+page+"_"+key, icon, label, s.Colors.Text, func(w *gg.Window) { kit.GoTo(w, to) }))
		}
		if rest := n - shown; rest > 0 {
			to := kit.Place{Page: page}
			if tag != "" {
				to.Filters = map[string][]string{"tag": {tag}}
			}
			views = append(views, name(id+"_"+page+"_all", "", i18n.T("rules.preview_more", rest), s.Accent, func(w *gg.Window) { kit.GoTo(w, to) }))
		}
		if n == 0 {
			views = append(views, fixed(z.side, whomName, gg.VAlignMiddle, s.Text(i18n.T("rules.preview_none"), s.Muted, stage.SizeText, false)))
		}
		return stage.Column(z.side, 0, views...)
	}
	keysTitle, _ := r.count(false)
	accountsTitle, _ := r.count(true)
	keys := side(keysTitle, len(o.keys), func(i int) (string, string, kit.Place) {
		k := o.keys[i]
		key := strconv.Itoa(int(k.Id))
		return key, cmp.Or(k.Comment, k.Algorithm), kit.Place{Page: "publickeys", Key: key}
	}, stage.IconKey, "publickeys", r.rule.PublicKeyTag)
	accounts := side(accountsTitle, len(o.accounts), func(i int) (string, string, kit.Place) {
		a := o.accounts[i]
		key := strconv.Itoa(int(a.Id))
		return key, a.Address(), kit.Place{Page: "accounts", Key: key}
	}, stage.IconAccount, "accounts", r.rule.AccountTag)
	body := stage.Column(z.inner, 8, keys, accounts)
	if z.beside {
		arrow := gg.Row(stage.Bare(gg.ContainerCfg{Width: 32, Height: whomLine, Sizing: gg.FixedFixed, VAlign: gg.VAlignTop, Content: []gg.View{s.Icon(stage.IconRight, 16, s.Muted)}}))
		body = gg.Row(stage.Bare(gg.ContainerCfg{Width: z.inner, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, VAlign: gg.VAlignTop, Content: []gg.View{keys, arrow, accounts}}))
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
	content = append(content, space(10), body, space(6), fixed(z.inner, whomFoot, gg.VAlignMiddle,
		s.Button(stage.Button{ID: id + "_edit", Label: i18n.T("rules.edit_expiry"), Kind: stage.Link, FlushLeft: true, Do: func(w *gg.Window) { p.edit(w, r) }})))
	area := gg.Column(stage.Bare(gg.ContainerCfg{ID: id, Width: width - z.left - 4, Height: z.height - whomBelow, Sizing: gg.FixedFixed, Color: s.Soft, Radius: gg.RadiusPx(10), Padding: gg.PadAll(whomPad), Spacing: gg.NoSpacing,
		A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YLabel: r.sentence()}, Content: content}))
	c := stage.Bare(gg.ContainerCfg{Width: width, Height: z.height * o.share, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Clip: o.share < 1, Padding: gg.NewPadding(0, 0, 0, z.left), Content: []gg.View{area},
		// a click beside the names does not reach the list
		OnClick: func(ctx gg.EventCtx) { stage.ClosePopups(ctx.Window); ctx.Consume() }})
	stage.Fade(&c, o.share)
	return gg.Column(c)
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"context"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// CloseID is the ID of the button that leaves the new rule.
const CloseID = "rule_close"

// The line of the preview moves every tick, one length in a round, and rests
// after a while, so the window can sleep.
const (
	flowAnimation = "rules_flow"
	flowTick      = 33 * time.Millisecond
	flowRound     = 1500 * time.Millisecond
	flowRest      = 9 * time.Second
)

// ruleData are the picks of a new rule.
type ruleData struct {
	keys, accounts string
	expiresAt      time.Time
}

func (d ruleData) rule() (client.Rule, error) {
	keyTag, keyID, err := side(d.keys)
	if err != nil {
		return client.Rule{}, err
	}
	accountTag, accountID, err := side(d.accounts)
	if err != nil {
		return client.Rule{}, err
	}
	return client.Rule{PublicKeyId: client.PublicKeyId(keyID), PublicKeyTag: keyTag, AccountId: client.AccountId(accountID), AccountTag: accountTag, ExpiresAt: d.expiresAt}, nil
}

// warn warns of a rule that reaches nobody now, e.g. by a typo in a tag.
func (p *Rules) warn(d ruleData) string {
	r, err := d.rule()
	if err != nil {
		// saving reports it
		return ""
	}
	if ruleset.MatchedKeys(p.keys, r, time.Now()) == 0 || ruleset.MatchedAccounts(p.accounts, r) == 0 {
		return i18n.T("rules.matches_nothing")
	}
	return ""
}

// newRule is the task of creating a rule, over the whole window.
type newRule struct {
	p *Rules
	// the picks, "" while none is made
	keys, accounts string
	// the expiry date as typed
	until         string
	tried, saving bool
	err           string
	focus         kit.Focuser
	// where the line of the preview is, and until when it moves
	phase float32
	rest  time.Time
}

// *[newRule] implements [kit.Page]
var _ kit.Page = (*newRule)(nil)

// sidesOf are the picks that make the sides of r.
func sidesOf(r client.Rule) (keys, accounts string) {
	pick := func(tag string, id int64) string {
		switch {
		case tag != "":
			return sideTag + tag
		case id != 0:
			return sideId + strconv.FormatInt(id, 10)
		}
		return sideAll
	}
	return pick(r.PublicKeyTag, int64(r.PublicKeyId)), pick(r.AccountTag, int64(r.AccountId))
}

// create covers the window with a new rule.
func (p *Rules) create(w *gg.Window) { p.createFrom(w, "", "") }

// createFrom is create with picks made already.
func (p *Rules) createFrom(w *gg.Window, keys, accounts string) {
	if !p.loaded && !p.loading {
		p.Refresh(w)
	}
	stage.ClosePopups(w)
	n := &newRule{p: p, keys: keys, accounts: accounts}
	kit.Cover(w, n)
	n.move(w)
}

// move runs the line of the preview for a while.
func (n *newRule) move(w *gg.Window) {
	n.rest = time.Now().Add(flowRest)
	w.AnimationRemove(flowAnimation)
	w.AnimationAdd(&gg.Animate{AnimID: flowAnimation, Repeat: true, Delay: flowTick, Callback: func(_ *gg.Animate, w *gg.Window) {
		if kit.Covered(w) != kit.Page(n) || time.Now().After(n.rest) {
			w.AnimationRemove(flowAnimation)
			return
		}
		if n.phase += float32(flowTick) / float32(flowRound); n.phase >= 1 {
			n.phase--
		}
	}})
}

// close leaves the task.
func (n *newRule) close(w *gg.Window) {
	w.AnimationRemove(flowAnimation)
	stage.ClosePopups(w)
	kit.Uncover(w)
}

// data are the picks; false if the date cannot be read.
func (n *newRule) data() (ruleData, bool) {
	at, err := form.ParseTime(n.until)
	return ruleData{n.keys, n.accounts, at}, err == nil
}

// matched are the names of the unexpired keys and the active accounts the
// picks match; a side not picked yet matches nothing.
func (n *newRule) matched() (keys, accounts []string) {
	now := time.Now()
	d, _ := n.data()
	r, err := d.rule()
	if err != nil {
		return nil, nil
	}
	if n.keys != "" {
		for _, k := range n.p.keys {
			if !client.Expired(k.ExpiresAt, now) && r.MatchesKey(k) {
				keys = append(keys, cmp.Or(k.Comment, k.Algorithm))
			}
		}
	}
	if n.accounts != "" {
		for _, a := range n.p.accounts {
			if a.IsActive && r.MatchesAccount(a.Id, a.Tags) {
				accounts = append(accounts, a.Address())
			}
		}
	}
	return keys, accounts
}

// refused is why the client would not take the rule, "" if it would.
func (n *newRule) refused() string {
	if n.keys == "" || n.accounts == "" {
		return ""
	}
	d, _ := n.data()
	r, err := d.rule()
	if err == nil {
		_, err = r.Normalize()
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func (n *newRule) save(w *gg.Window) {
	if n.saving || n.refused() != "" {
		return
	}
	if n.keys == "" || n.accounts == "" {
		n.tried = true
		return
	}
	d, ok := n.data()
	if !ok {
		return
	}
	r, err := d.rule()
	if err != nil {
		n.err = err.Error()
		return
	}
	stage.ClosePopups(w)
	n.saving, n.err = true, ""
	cl := n.p.cl
	kit.Go(w, func(ctx context.Context) error {
		_, err := cl.CreateRule(ctx, r)
		return err
	}, func(w *gg.Window, err error) {
		n.saving = false
		if err != nil {
			n.err = err.Error()
			return
		}
		if kit.Covered(w) == kit.Page(n) {
			n.close(w)
		}
		n.p.Refresh(w)
	})
}

// keyOptions are all keys, the tags, then the keys. They have no icons, which
// would take the place of the colors of the tags.
func (p *Rules) keyOptions() []stage.Option {
	now := time.Now()
	count := func(r client.Rule) string { return strconv.Itoa(ruleset.MatchedKeys(p.keys, r, now)) }
	opts := []stage.Option{{Value: sideAll, Label: i18n.T("rules.all_keys"), Note: count(client.Rule{})}}
	for _, t := range p.tags {
		hue, _ := kit.Hue(p.meta.Color(t.Name))
		opts = append(opts, stage.Option{Value: sideTag + t.Name, Label: i18n.T("rules.tag", t.Name), Color: hue, Note: count(client.Rule{PublicKeyTag: t.Name})})
	}
	for _, k := range p.keys {
		opts = append(opts, stage.Option{Value: sideId + strconv.FormatInt(int64(k.Id), 10), Label: cmp.Or(k.Comment, k.Algorithm)})
	}
	return opts
}

// accountOptions are all accounts, the tags, then the accounts.
func (p *Rules) accountOptions() []stage.Option {
	count := func(r client.Rule) string { return strconv.Itoa(ruleset.MatchedAccounts(p.accounts, r)) }
	opts := []stage.Option{{Value: sideAll, Label: i18n.T("rules.all_accounts"), Note: count(client.Rule{})}}
	for _, t := range p.tags {
		hue, _ := kit.Hue(p.meta.Color(t.Name))
		opts = append(opts, stage.Option{Value: sideTag + t.Name, Label: i18n.T("rules.tag", t.Name), Color: hue, Note: count(client.Rule{AccountTag: t.Name})})
	}
	for _, a := range p.accounts {
		opts = append(opts, stage.Option{Value: sideId + strconv.FormatInt(int64(a.Id), 10), Label: a.Address()})
	}
	return opts
}

// Escape leaves the page, as Cancel does.
func (n *newRule) Escape(w *gg.Window) { n.close(w) }

// View draws the preview over the three fields.
func (n *newRule) View(w *gg.Window) gg.View {
	s := stage.New(w)
	width := min(680, s.Width-48)
	f := stage.Frame{ID: "rule_flow", Title: "Keymaster", Width: width, Spacing: 20, OnClick: stage.ClosePopups,
		Close: stage.Button{ID: CloseID, Label: i18n.T("crud.close"), Do: n.close}}
	cancel := s.Button(stage.Button{ID: crud.CancelID, Label: i18n.T("crud.btn_cancel"), Do: n.close})
	if !n.p.loaded || n.p.err != nil {
		f.Foot = s.Foot(cancel, "")
		text := i18n.T("crud.loading", i18n.T("rules.entity_plural"))
		if n.p.err != nil {
			text = n.p.err.Error()
		}
		f.Content = []gg.View{s.Centered(text, s.Muted, stage.SizeText, false, width)}
		return s.Frame(f)
	}
	n.focus.Focus(w, KeySideID)

	keys, accounts := n.matched()
	d, dated := n.data()
	badge := ""
	if dated && !d.expiresAt.IsZero() {
		badge = i18n.T("rules.preview_until", Day(d.expiresAt))
	}
	title := gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Spacing: gg.SpacingPx(4), Content: []gg.View{
		s.Text(i18n.T("rules.add_rule"), s.Colors.Text, stage.SizeTitle, true), n.sentence(s, keys, accounts)}}))

	narrow := width < 560
	wide := [3]float32{width, width, width}
	if !narrow {
		side := float32(int((width - 32) * .36))
		wide = [3]float32{side, side, width - 32 - 2*side}
	}
	required := func(v string) string {
		if n.tried && v == "" {
			return i18n.T("form.required")
		}
		return ""
	}
	pick := func(id, label, hint, value string, options []stage.Option, width float32, set func(string)) gg.View {
		return s.Labelled(label, s.Picker(stage.Picker{ID: id, Label: label, Empty: i18n.T("rules.form.pick"), Options: options, Values: []string{value}, Width: width,
			Search: true, SearchText: i18n.T("crud.search_placeholder"), NoMatches: i18n.T("gui.no_matches"), Bad: required(value) != "",
			Pick: func(w *gg.Window, vs []string) {
				set(vs[0])
				n.err = ""
				n.move(w)
			}}), hint, required(value), width)
	}
	change := func(w *gg.Window, v string) { n.until = v; n.move(w) }
	now := time.Now()
	wrong := ""
	if !dated {
		wrong = i18n.T("form.invalid")
	}
	fields := []gg.View{
		pick(KeySideID, i18n.T("rules.form.keys_label"), i18n.T("rules.keys_hint"), n.keys, n.p.keyOptions(), wide[0], func(v string) { n.keys = v }),
		pick(AccSideID, i18n.T("rules.form.accounts_label"), i18n.T("rules.accounts_hint"), n.accounts, n.p.accountOptions(), wide[1], func(v string) { n.accounts = v }),
		s.Labelled(i18n.T("rules.form.expires_at_label"), s.Input(stage.Input{ID: ExpiresID, Value: n.until, Placeholder: i18n.T("rules.date_placeholder"), Label: i18n.T("rules.form.expires_at_label"),
			Width: wide[2], Date: true, Clear: true, Bad: !dated, Change: change, Enter: n.save,
			Quick: []stage.Option{
				{Label: i18n.T("gui.in_30_days"), Value: now.AddDate(0, 0, 30).Format(time.DateOnly)},
				{Label: i18n.T("gui.in_90_days"), Value: now.AddDate(0, 0, 90).Format(time.DateOnly)},
				{Label: i18n.T("gui.in_1_year"), Value: now.AddDate(1, 0, 0).Format(time.DateOnly)},
			}}), i18n.T("rules.expires_hint"), wrong, wide[2]),
	}
	form := gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: fields}))
	if narrow {
		form = stage.Column(width, 12, fields...)
	}

	// the matches of a picked side, to tell a rule that reaches nobody
	nothing := n.keys != "" && len(keys) == 0 || n.accounts != "" && len(accounts) == 0
	refused := n.refused()
	save := stage.Button{ID: crud.SaveID, Label: i18n.T("rules.add_rule"), Kind: stage.Primary, Busy: n.saving, Do: n.save}
	if nothing {
		save.ID, save.Label = crud.SaveAnywayID, i18n.T("rules.add_anyway")
	}
	var note gg.View
	switch {
	case n.err != "" || refused != "":
		note = s.Banner(width, stage.ToneBad, stage.IconWarn, cmp.Or(n.err, refused), "")
	case nothing:
		note = gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 44, Sizing: gg.FixedFixed, Color: s.WarnArea, Radius: gg.RadiusPx(8), Padding: gg.PadVH(0, 16), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle,
			Content: []gg.View{s.Icon(stage.IconWarn, 18, s.Warn), s.Text(i18n.T("rules.nothing"), s.Warn, stage.SizeText, true)}}))
	default:
		note = gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 44, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
			Content: []gg.View{s.Text(s.Short(i18n.T("rules.effect"), stage.SizeSmall, false, width), s.Muted, stage.SizeSmall, false)}}))
	}
	f.Content = []gg.View{preview(s, width, keys, accounts, n.phase, badge), title, form, note}
	f.Foot = s.Foot(cancel, "", s.Button(save))
	return s.Frame(f)
}

// sentence says how many keys come to how many accounts.
func (n *newRule) sentence(s *stage.Stage, keys, accounts []string) gg.View {
	if n.keys == "" || n.accounts == "" {
		return s.Text(i18n.T("rules.preview_pick"), s.Muted, stage.SizeText, false)
	}
	of := func(n int, one, many string) string {
		if n == 1 {
			return i18n.T(one, n)
		}
		return i18n.T(many, n)
	}
	verb := i18n.T("rules.preview_many")
	if len(keys) == 1 {
		verb = i18n.T("rules.preview_one")
	}
	return stage.Row(0, 4,
		s.Text(of(len(keys), "rules.keys_one", "rules.keys_many"), s.Colors.Text, stage.SizeText, true),
		s.Text(verb, s.Muted, stage.SizeText, false),
		s.Text(of(len(accounts), "rules.accounts_one", "rules.accounts_many"), s.Colors.Text, stage.SizeText, true))
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the details of a public key, with its tags, rules and the
// accounts it reaches.

package publickey

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// IDs of the controls of the details.
const (
	DetailDeployID = "publickeys_detail_deploy"
	DetailVerifyID = "publickeys_detail_verify"
	DetailEditID   = "publickeys_detail_edit"
	DetailTagsID   = "publickeys_detail_tags"
	detailID       = "publickeys_detail"
	// FingerprintID is the fingerprint, with "_copy" its button.
	FingerprintID = "publickeys_detail_fingerprint"
)

// accountID and ruleID are the rows of the details and of the accounts dialog.
func accountID(a client.Account) string { return "publickeys_account_" + strconv.Itoa(int(a.Id)) }

func ruleID(r client.Rule) string { return "publickeys_rule_" + strconv.Itoa(int(r.Id)) }

// fingerprint is that of the key as ssh-keygen writes it, "" if the data
// cannot be read.
func fingerprint(k client.PublicKey) string {
	return sshkey.Fingerprint(k.Data)
}

// iconsFrom is the width from which the buttons of the details have icons.
const iconsFrom = 290

// detail is the card beside the table for one key. It fills the height and
// scrolls, so another key moves nothing around it.
func (p *Page) detail(s *stage.Stage, r record, width float32) gg.View {
	k := r.key
	// less than the card, or it scrolls sideways
	room := width - 4
	inner := room - 2*stage.Pad
	heading := func(title string, n int) gg.View {
		return s.SheetHead(room, title, s.Text(strconv.Itoa(n), s.Colors.Text, stage.SizeText, true))
	}
	fact := func(label string, value gg.View) gg.View {
		return stage.Column(inner, 4, s.Text(label, s.Muted, stage.SizeSmall, false), value)
	}
	head := p.list.DetailHead(s, width, inner, func(inner float32) gg.View {
		head := []gg.View{s.Paragraph(k.Comment, s.Colors.Text, 17, true, inner), s.Paragraph(description(k), s.Muted, stage.SizeSmall, false, inner)}
		if !k.ExpiresAt.IsZero() {
			head = append(head, tags.ExpiryBadge(s, detailID+"_expires", k.ExpiresAt))
		}
		return stage.Column(inner, 6, head...)
	})
	up, check := stage.IconUpload, stage.IconVerify
	if inner < iconsFrom {
		up, check = "", ""
	}
	content := []gg.View{
		head,
		stage.Row(inner, 8,
			s.Button(stage.Button{ID: DetailDeployID, Label: i18n.T("menu.deploy"), Icon: up, Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, []record{r}) }}),
			s.Button(stage.Button{ID: DetailVerifyID, Label: i18n.T("menu.verify"), Icon: check, Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, []record{r}) }}),
			s.Button(stage.Button{ID: DetailEditID, Label: i18n.T("crud.btn_edit"), Icon: stage.IconEdit, Kind: stage.Symbol, Do: func(w *gg.Window) { p.list.StartEdit(w, r) }}),
		),
		fact(i18n.T("public_key.col_algorithm"), s.Paragraph(k.Algorithm, s.Colors.Text, stage.SizeText, false, inner)),
	}
	if f := fingerprint(k); f != "" {
		content = append(content, s.Fingerprint(stage.Fingerprint{ID: FingerprintID, Value: f, Label: i18n.T("gui.public_key.fingerprint"), Copy: i18n.T("gui.copy_fingerprint"), Copied: i18n.T("gui.flow.copied")}, inner))
	}
	content = append(content, fact(i18n.T("tags.col"), p.editTags(r).View(s, inner)))
	none := func(text string) gg.View {
		return stage.ListLine(room, 44, s.Paragraph(text, s.Muted, stage.SizeText, false, inner))
	}
	parts := []gg.View{stage.Inset(room, 16, content...), heading(i18n.T("gui.public_key.reached"), len(r.reached))}
	if len(r.reached) == 0 {
		parts = append(parts, none(i18n.T("gui.public_key.reached_none")))
	}
	for _, a := range r.reached {
		row := accountRow(s, a, room, r.behind(a), func(w *gg.Window) { goToAccount(w, a) },
			s.Button(stage.Button{ID: whyID(a), Label: i18n.T("gui.why.title"), Icon: stage.IconHelp, Kind: stage.Symbol, Do: func(w *gg.Window) { tags.Why(w, k, a, r.behind(a)) }}))
		parts = append(parts, row)
	}
	parts = append(parts, heading(i18n.T("public_key.col_rules"), len(r.rules)))
	if len(r.rules) == 0 {
		parts = append(parts, none(i18n.T("gui.public_key.no_rules")))
	}
	for _, x := range r.rules {
		label := tags.Sentence(x.rule, i18n.T("gui.public_key.rule_this"), x.accounts)
		text := s.Paragraph(label, s.Colors.Text, stage.SizeText, false, inner)
		if !x.rule.ExpiresAt.IsZero() {
			text = stage.Column(inner, 4, text, tags.ExpiryBadge(s, ruleID(x.rule)+"_expires", x.rule.ExpiresAt))
		}
		parts = append(parts, s.ListRow(ruleID(x.rule), label, room, 44, func(w *gg.Window) { goToRules(w, x.rule) }, text))
	}
	scroll := gg.Column(stage.Bare(gg.ContainerCfg{ID: detailID + "_" + strconv.Itoa(int(k.Id)), Sizing: gg.FillFill,
		Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(), Clip: true, Spacing: gg.NoSpacing, Content: s.Divided(parts...)}))
	c := s.Card(width, scroll)
	c.Sizing = gg.FixedFill
	return gg.Column(c)
}

// editTags are the tags of the key of r, to add and remove in place.
func (p *Page) editTags(r record) tags.Editable {
	return tags.Editable{ID: DetailTagsID, Of: r.key.Tags, Meta: &p.tags,
		ShowLabel: i18n.T("gui.tags.show_keys"),
		Show: func(w *gg.Window, tag string) {
			kit.GoTo(w, kit.Place{Page: "publickeys", Filters: map[string][]string{"tag": {tag}}})
		},
		Busy: p.list.Loading,
		Risk: func(tag string) string {
			n := 0
			for _, a := range r.reached {
				if !slices.ContainsFunc(r.behind(a), func(x client.Rule) bool { return x.PublicKeyTag != tag }) {
					n++
				}
			}
			switch n {
			case 0:
				return ""
			case 1:
				return i18n.T("gui.public_key.tag_risk_one")
			}
			return i18n.T("gui.public_key.tag_risk_many", n)
		},
		Save: func(ctx context.Context, add, remove []string) error {
			return p.cl.ChangeKeyTags(ctx, []client.PublicKeyId{r.key.Id}, add, remove)
		},
		Done: p.list.Reload,
	}
}

// whyID is the ID of the button that tells why the key reaches a.
func whyID(a client.Account) string { return accountID(a) + "_why" }

// behind are the rules that let the key of r in to a.
func (r record) behind(a client.Account) []client.Rule {
	var out []client.Rule
	for _, x := range r.rules {
		if !client.Expired(x.rule.ExpiresAt, time.Now()) && x.rule.MatchesAccount(a.Id, a.Tags) {
			out = append(out, x.rule)
		}
	}
	return out
}

// accountRow is an account the key reaches over rules, with more, such as a
// button, at its end.
func accountRow(s *stage.Stage, a client.Account, width float32, rules []client.Rule, do func(*gg.Window), more ...gg.View) gg.View {
	// what padding, icons and spacing leave
	room := width - 2*stage.Pad - 2*14 - 3*12
	if len(more) > 0 {
		room -= 32 + 12
	}
	name := s.Short(a.Address(), stage.SizeText, false, room)
	words := []gg.View{s.Text(name, s.Colors.Text, stage.SizeText, false)}
	if len(rules) > 0 {
		key, account := tags.Because(rules[0])
		why := key + " → " + account
		if len(rules) > 1 {
			why += " (+" + strconv.Itoa(len(rules)-1) + ")"
		}
		words = append(words, s.Text(s.Short(why, stage.SizeSmall, false, room), s.Muted, stage.SizeSmall, false))
	}
	views := append([]gg.View{s.Icon(stage.IconAccount, 14, s.Muted), stage.Column(room, 1, words...), stage.Gap()}, more...)
	row := s.ListRow(accountID(a), a.Address(), width, 44, do, append(views, s.Icon(stage.IconRight, 14, s.Muted))...)
	if name != a.Address() {
		return s.Hint(accountID(a)+"_tip", a.Address(), row)
	}
	return row
}

func goToAccount(w *gg.Window, a client.Account) {
	kit.GoTo(w, kit.Place{Page: "accounts", Key: fmt.Sprint(a.Id)})
}

// goToRules shows the rules, narrowed to the tag of r if it has one.
func goToRules(w *gg.Window, r client.Rule) {
	pl := kit.Place{Page: "rules"}
	for _, tag := range []string{r.PublicKeyTag, r.AccountTag} {
		if tag != "" {
			pl.Filters = map[string][]string{"tag": {tag}}
			break
		}
	}
	kit.GoTo(w, pl)
}

// showAccounts leads to the accounts the key reaches, over a list if there
// are several.
func (p *Page) showAccounts(w *gg.Window, rs []record) {
	r := rs[0]
	switch len(r.reached) {
	case 0:
		kit.Message(w, i18n.T("gui.public_key.reached"), i18n.T("public_key.no_accounts_reached", subject(rs)))
		return
	case 1:
		goToAccount(w, r.reached[0])
		return
	}
	kit.Dialog(w, gg.DialogCfg{Title: i18n.T("gui.public_key.reached") + " · " + subject(rs), Width: 440, FocusID: CloseID, CustomView: func(w *gg.Window) gg.View {
		s, room := stage.New(w), kit.Room(w)
		var rows []gg.View
		for _, a := range r.reached {
			rows = append(rows, accountRow(s, a, room-kit.ScrollRoom, r.behind(a), func(w *gg.Window) { w.DialogDismiss(); goToAccount(w, a) }))
		}
		return kit.DialogBody(w,
			kit.Scroll(w, "publickeys_reached", 220, gg.Column(s.Sheet(room-kit.ScrollRoom, "", nil, rows...))),
			kit.Buttons(kit.Button(CloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() })),
		)
	}}, kit.ClickAway)
}

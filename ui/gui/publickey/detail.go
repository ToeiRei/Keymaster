// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the controls of the details.
const (
	DetailDeployID = "publickeys_detail_deploy"
	DetailVerifyID = "publickeys_detail_verify"
	DetailEditID   = "publickeys_detail_edit"
	detailID       = "publickeys_detail"
)

// accountID and ruleID are the rows of the details and of the accounts dialog.
func accountID(a client.Account) string { return "publickeys_account_" + strconv.Itoa(int(a.Id)) }

func ruleID(r client.Rule) string { return "publickeys_rule_" + strconv.Itoa(int(r.Id)) }

// fingerprint is that of the key as ssh-keygen writes it, "" if the data
// cannot be read.
func fingerprint(k client.PublicKey) string {
	blob, err := base64.StdEncoding.DecodeString(k.Data)
	if err != nil || len(blob) == 0 {
		return ""
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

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
			text, tone, _ := tags.ExpiryText(k.ExpiresAt)
			head = append(head, s.Badge(i18n.T("public_key.col_expires_at")+" "+text, tone))
		}
		return stage.Column(inner, 6, head...)
	})
	content := []gg.View{
		head,
		stage.Row(inner, 8,
			s.Button(stage.Button{ID: DetailDeployID, Label: i18n.T("menu.deploy"), Icon: stage.IconUpload, Kind: stage.Primary, Do: func(w *gg.Window) { p.runOn(deploy.Deploy)(w, []record{r}) }}),
			s.Button(stage.Button{ID: DetailVerifyID, Label: i18n.T("menu.verify"), Icon: stage.IconVerify, Do: func(w *gg.Window) { p.runOn(deploy.Verify)(w, []record{r}) }}),
			s.Button(stage.Button{ID: DetailEditID, Label: i18n.T("crud.btn_edit"), Icon: stage.IconEdit, Kind: stage.Symbol, Do: func(w *gg.Window) { p.list.StartEdit(w, r) }}),
		),
		fact(i18n.T("public_key.col_algorithm"), s.Paragraph(k.Algorithm, s.Colors.Text, stage.SizeText, false, inner)),
	}
	if f := fingerprint(k); f != "" {
		content = append(content, fact(i18n.T("public_key.fingerprint"), mono(s, f)))
	}
	if len(k.Tags) > 0 {
		chips := p.tags.Chips(k.Tags)
		ts := make([]stage.Tag, len(chips))
		for i, c := range chips {
			hue, _ := kit.Hue(c.Color)
			ts[i] = stage.Tag{Text: c.Text, Color: hue}
		}
		content = append(content, fact(i18n.T("tags.col"), s.AllTags(ts, inner)))
	}
	none := func(text string) gg.View {
		return stage.ListLine(room, 44, s.Paragraph(text, s.Muted, stage.SizeText, false, inner))
	}
	parts := []gg.View{stage.Inset(room, 16, content...), heading(i18n.T("public_key.reached"), len(r.reached))}
	if len(r.reached) == 0 {
		parts = append(parts, none(i18n.T("public_key.reached_none")))
	}
	for _, a := range r.reached {
		parts = append(parts, accountRow(s, a, room, func(w *gg.Window) { goToAccount(w, a) }))
	}
	parts = append(parts, heading(i18n.T("public_key.col_rules"), len(r.rules)))
	if len(r.rules) == 0 {
		parts = append(parts, none(i18n.T("public_key.no_rules")))
	}
	for _, x := range r.rules {
		label := x.keys + " → " + x.accounts
		text := s.Paragraph(label, s.Colors.Text, stage.SizeText, false, inner)
		if !x.rule.ExpiresAt.IsZero() {
			text = stage.Column(inner, 4, text, tags.ExpiryView(s, x.rule.ExpiresAt))
		}
		parts = append(parts, s.ListRow(ruleID(x.rule), label, room, 44, func(w *gg.Window) { goToRules(w, x.rule) }, text))
	}
	scroll := gg.Column(stage.Bare(gg.ContainerCfg{ID: detailID + "_" + strconv.Itoa(int(k.Id)), Sizing: gg.FillFill,
		Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(), Clip: true, Spacing: gg.NoSpacing, Content: s.Divided(parts...)}))
	c := s.Card(width, scroll)
	c.Sizing = gg.FixedFill
	return gg.Column(c)
}

// mono breaks a word such as a fingerprint into lines of the fixed font.
func mono(s *stage.Stage, text string) gg.View {
	const line = 30
	st := gg.CurrentTheme().TextStyleDef
	st.Family, st.Size, st.Color = gg.CurrentTheme().Cfg.MonoFontFamily, stage.SizeSmall, s.Colors.Text
	var lines []gg.View
	for len(text) > 0 {
		n := min(line, len(text))
		lines = append(lines, gg.Text(gg.TextCfg{Text: text[:n], TextStyle: st, Mode: gg.TextModeSingleLine}))
		text = text[n:]
	}
	return stage.Column(0, 2, lines...)
}

func accountRow(s *stage.Stage, a client.Account, width float32, do func(*gg.Window)) gg.View {
	// what padding, icons and spacing leave
	name := s.Short(a.Address(), stage.SizeText, false, width-88)
	row := s.ListRow(accountID(a), a.Address(), width, 44, do,
		s.Icon(stage.IconAccount, 14, s.Muted), s.Text(name, s.Colors.Text, stage.SizeText, false), stage.Gap(), s.Icon(stage.IconRight, 14, s.Muted))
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
		kit.Message(w, i18n.T("public_key.reached"), i18n.T("public_key.no_accounts_reached", subject(rs)))
		return
	case 1:
		goToAccount(w, r.reached[0])
		return
	}
	kit.Dialog(w, gg.DialogCfg{Title: i18n.T("public_key.reached") + " · " + subject(rs), Width: 440, FocusID: CloseID, CustomView: func(w *gg.Window) gg.View {
		s, room := stage.New(w), kit.Room(w)
		var rows []gg.View
		for _, a := range r.reached {
			rows = append(rows, accountRow(s, a, room-kit.ScrollRoom, func(w *gg.Window) { w.DialogDismiss(); goToAccount(w, a) }))
		}
		return kit.DialogBody(w,
			kit.Scroll(w, "publickeys_reached", 220, gg.Column(s.Sheet(room-kit.ScrollRoom, "", nil, rows...))),
			kit.Buttons(kit.Button(CloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() })),
		)
	}}, kit.ClickAway)
}

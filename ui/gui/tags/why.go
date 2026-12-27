// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows the dialog that explains through which rules a key may log
// in to an account.

package tags

import (
	"cmp"
	"slices"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// WhyID is the ID of the way from a key to an account; its links and
// [WhyCloseID] are below it.
const (
	WhyID      = "why"
	WhyCloseID = WhyID + "_close"
)

// Behind are those of rules that let access in.
func Behind(access client.Access, rules []client.Rule) []client.Rule {
	var out []client.Rule
	for _, r := range rules {
		if slices.ContainsFunc(access.Via, func(v client.AccessSource) bool { return v.Rule == r.Id }) {
			out = append(out, r)
		}
	}
	return out
}

// Why tells in a dialog why key may log in to account: the way over each of
// rules, which are those that allow it.
func Why(w *gg.Window, key client.PublicKey, account client.Account, rules []client.Rule) {
	keyName := cmp.Or(key.Comment, key.Algorithm)
	kit.Dialog(w, gg.DialogCfg{Title: i18n.T("gui.why.title"), Width: 520, FocusID: WhyCloseID, CustomView: func(w *gg.Window) gg.View {
		s, room := stage.New(w), kit.Room(w)
		leave := func(to kit.Place) func(*gg.Window) {
			return func(w *gg.Window) { w.DialogDismiss(); kit.GoTo(w, to) }
		}
		width := room
		if len(rules) > 2 {
			width -= kit.ScrollRoom
		}
		const tile = 32
		text := width - tile - 12
		// an end of the way: the key or the account
		end := func(id, icon, name string, to kit.Place) gg.View {
			return s.RowButton(WhyID+"_"+id, name, width, 48, false, leave(to), s.Tile(icon, tile, s.Accent, s.Selected),
				s.Text(s.Short(name, stage.SizeText, true, text-60), s.Colors.Text, stage.SizeText, true), stage.Gap(), s.Icon(stage.IconRight, 16, s.Muted))
		}
		// a step of the way, beside the line that joins the ends
		step := func(reason string) gg.View {
			line := gg.Row(stage.Bare(gg.ContainerCfg{Width: 2, Height: 28, Sizing: gg.FixedFixed, Color: s.Mark, Radius: gg.RadiusPx(1)}))
			return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 28, Sizing: gg.FixedFixed, Padding: gg.NewPadding(0, 0, 0, 8+tile/2-1), Spacing: gg.SpacingPx(tile/2 + 11), VAlign: gg.VAlignMiddle,
				Content: []gg.View{line, s.Text(s.Short(reason, stage.SizeSmall, false, text-16), s.Muted, stage.SizeSmall, false)}}))
		}
		way := func(r client.Rule) gg.View {
			id := strconv.Itoa(int(r.Id))
			fromKey, toAccount := Because(r)
			sentence := Sentence(r, keyName, account.Address())
			words := []gg.View{s.Paragraph(sentence, s.Colors.Text, stage.SizeText, false, text-60)}
			if !r.ExpiresAt.IsZero() {
				words = append(words, ExpiryBadge(s, WhyID+"_expires_"+id, r.ExpiresAt))
			}
			return stage.Column(width, 0, step(fromKey),
				s.RowButton(WhyID+"_rule_"+id, sentence, width, 48, false, leave(kit.Place{Page: "rules", Key: id}),
					s.Tile(stage.IconRule, tile, s.Muted, s.Soft), stage.Column(text-60, 4, words...), stage.Gap(), s.Icon(stage.IconRight, 16, s.Muted)),
				step(toAccount))
		}
		ways := make([]gg.View, len(rules))
		for i, r := range rules {
			ways[i] = way(r)
		}
		between := stage.Column(width, 0, ways...)
		if len(rules) > 2 {
			between = kit.Scroll(w, WhyID+"_rules", 260, between)
		}
		parts := []gg.View{stage.Column(room, 0,
			end("key", stage.IconKey, keyName, kit.Place{Page: "publickeys", Key: strconv.Itoa(int(key.Id))}),
			between,
			end("account", stage.IconAccount, account.Address(), kit.Place{Page: "accounts", Key: strconv.Itoa(int(account.Id))}))}
		if len(rules) > 1 {
			parts = append(parts, s.Paragraph(i18n.T("gui.why.several", len(rules)), s.Muted, stage.SizeSmall, false, room))
		}
		return kit.DialogBody(w, append(parts, kit.Buttons(kit.Button(WhyCloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() })))...)
	}}, kit.ClickAway)
}

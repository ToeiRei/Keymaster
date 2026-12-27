// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file offers to take unknown keys on hosts into Keymaster before a
// deploy would remove them.
package deploy

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the dialog that keeps unknown keys.
const (
	KeepAddID    = "keep_add"
	KeepCancelID = "keep_cancel"
	keepListID   = "keep_list"
)

// KeepKeyID is the ID of the checkbox of the i-th key.
func KeepKeyID(i int) string { return "keep_key_" + strconv.Itoa(i) }

// unknownKey is a key on hosts that Keymaster does not have.
type unknownKey struct {
	client.KeyDifference
	on []host
}

// host is where a key is, and until when.
type host struct {
	account   client.Account
	expiresAt time.Time
}

// unknownKeys are the keys of the selected accounts a deploy would remove
// without Keymaster ever having had them.
func (f *flow) unknownKeys() []unknownKey {
	var keys []unknownKey
	for _, a := range f.selected() {
		for _, k := range f.differences[a.Id].Keys {
			if k.Reason != client.ReasonUnknown {
				continue
			}
			i := slices.IndexFunc(keys, func(u unknownKey) bool { return u.Algorithm == k.Algorithm && u.Data == k.Data })
			if i < 0 {
				i, keys = len(keys), append(keys, unknownKey{KeyDifference: k})
			}
			if k.HostOptions != "" {
				keys[i].HostOptions = k.HostOptions
			}
			keys[i].on = append(keys[i].on, host{a, k.HostExpiresAt})
		}
	}
	return keys
}

// accounts are the names of the accounts the key is on.
func (u unknownKey) accounts() string {
	accounts := make([]client.Account, len(u.on))
	for i, h := range u.on {
		accounts[i] = h.account
	}
	return names(accounts)
}

func (f *flow) unknownNotice(s *stage.Stage, width float32, keys []unknownKey) gg.View {
	const most = 3
	var parts []string
	for _, k := range keys[:min(most, len(keys))] {
		parts = append(parts, i18n.T("gui.flow.key_on", keyName(k.KeyDifference), k.accounts()))
	}
	if more := len(keys) - most; more > 0 {
		parts = append(parts, "+"+strconv.Itoa(more))
	}
	text := strings.Join(parts, ", ") + ". " + f.text("unknown_hint")
	keep := stage.Button{ID: KeepID, Label: i18n.T("gui.flow.keep"), Busy: f.keeping}
	if !f.keeping {
		keep.Do = func(w *gg.Window) { f.keep(w, keys) }
	}
	return s.Notice(width, stage.IconKey, count("gui.flow.unknown", len(keys)), text, keep)
}

// keep asks which of the unknown keys to take into Keymaster, with a rule
// for the accounts they are on, so that a deploy leaves them there. None is
// ticked: whoever has such a key keeps the access.
func (f *flow) keep(w *gg.Window, keys []unknownKey) {
	ticked := make([]bool, len(keys))
	restricted := slices.ContainsFunc(keys, func(k unknownKey) bool { return k.HostOptions != "" })
	add := func(w *gg.Window) {
		var chosen []unknownKey
		for i, k := range keys {
			if ticked[i] {
				chosen = append(chosen, k)
			}
		}
		w.DialogDismiss()
		f.keeping = true
		kit.Go(w, func(ctx context.Context) error { return adopt(ctx, f.cl, chosen) }, func(w *gg.Window, err error) {
			f.keeping = false
			if err != nil {
				kit.Error(w, i18n.T("gui.flow.keep"), err)
			}
			if kit.Covered(w) != kit.Page(f) {
				return
			}
			// what was read, or is being read, does not know the keys yet
			switch f.step {
			case reviewing:
				f.giveUp()
				f.reread(w)
			case comparing:
				f.compare(w, f.targets)
			}
		})
	}
	width, _ := w.WindowSize()
	kit.Dialog(w, gg.DialogCfg{
		Title:   i18n.T("gui.flow.keep"),
		Width:   min(560, float32(width)-40),
		FocusID: KeepCancelID,
		CustomView: func(w *gg.Window) gg.View {
			s := stage.New(w)
			// the dialog pads its content
			inner := min(560, s.Width-40) - 48
			rows := []gg.View{s.Paragraph(i18n.T("gui.flow.keep_text"), s.Muted, stage.SizeText, false, inner)}
			room, scrolls := inner, len(keys) > 4
			if scrolls {
				room -= stage.BarRoom
			}
			for i, k := range keys {
				name := keyName(k.KeyDifference)
				toggle := func(*gg.Window) { ticked[i] = !ticked[i] }
				rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignTop,
					OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() },
					Content: []gg.View{s.Checkbox(KeepKeyID(i), name, ticked[i], toggle), stage.Column(room-32, 2,
						s.Paragraph(name, s.Colors.Text, stage.SizeText, true, room-32),
						s.Paragraph(k.Algorithm+" · "+k.accounts()+expiry(k), s.Muted, stage.SizeSmall, false, room-32))}})))
			}
			if restricted {
				rows = append(rows, s.Paragraph(i18n.T("gui.flow.keep_options"), s.Warn, stage.SizeSmall, false, room))
			}
			ok := stage.Button{ID: KeepAddID, Label: i18n.T("gui.flow.keep_add"), Kind: stage.Primary}
			if slices.Contains(ticked, true) {
				ok.Do = add
			}
			list := stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: rows})
			if scrolls {
				list = s.ScrollList(list, keepListID, 320)
			}
			return stage.Column(inner, 24, gg.Column(list), stage.Row(inner, 8, stage.Gap(),
				s.Button(stage.Button{ID: KeepCancelID, Label: i18n.T("crud.btn_cancel"), Do: func(w *gg.Window) { w.DialogDismiss() }}), s.Button(ok)))
		},
	}, func() bool { return !slices.Contains(ticked, true) })
}

// expiry tells when the host stops accepting the key, if it does.
func expiry(k unknownKey) string {
	if at := form.FormatTime(k.HostExpiresAt); at != "" {
		return " · " + i18n.T("gui.flow.until", at)
	}
	return ""
}

// adopt stores keys, each with a rule per account that ends when the host
// would have stopped accepting it. A key without its rules is of no harm;
// the next comparison shows it as what a deploy removes.
func adopt(ctx context.Context, cl client.Client, keys []unknownKey) error {
	for _, k := range keys {
		pk, err := cl.CreatePublicKey(ctx, k.Algorithm+" "+k.Data, keyName(k.KeyDifference), "", time.Time{})
		if err != nil {
			return err
		}
		for _, h := range k.on {
			if _, err := cl.CreateRule(ctx, client.Rule{PublicKeyId: pk.Id, AccountId: h.account.Id, ExpiresAt: h.expiresAt}); err != nil {
				return err
			}
		}
	}
	return nil
}

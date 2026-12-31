// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file offers to take unknown keys on hosts into Keymaster before a
// deploy would remove them.

package deploy

import (
	"context"
	"regexp"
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
	// restricted is set if a host restricts the key beyond an end
	restricted bool
}

// host is where a key is, and until when.
type host struct {
	account   client.Account
	expiresAt time.Time
	// local is set if the host has that in its own time zone: expiresAt is
	// the earliest it can mean then
	local bool
}

// over tells whether the host stopped accepting the key by now, or may have.
// A rule until then would keep nothing.
func (h host) over(now time.Time) bool { return !h.expiresAt.IsZero() && !h.expiresAt.After(now) }

// localExpiry is an end in the options of a key, which is there only if it is
// not known exactly.
var localExpiry = regexp.MustCompile(`(?i)(^|,)expiry-time="?[^",]*"?`)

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
			if rest := strings.TrimPrefix(localExpiry.ReplaceAllString(k.HostOptions, ""), ","); rest != "" {
				keys[i].restricted = true
			}
			keys[i].on = append(keys[i].on, host{a, k.HostExpiresAt, localExpiry.MatchString(k.HostOptions)})
		}
	}
	return keys
}

// accounts are the names of the accounts the key is on.
func (u unknownKey) accounts() string { return on(u.on) }

func on(hosts []host) string {
	accounts := make([]client.Account, len(hosts))
	for i, h := range hosts {
		accounts[i] = h.account
	}
	return names(accounts)
}

// lost says where the key cannot be kept and why, "" if it can everywhere.
// It leaves out the accounts in regained.
func (u unknownKey) lost(now time.Time, regained []client.Account) string {
	var ended, unsure []host
	for _, h := range u.on {
		switch {
		case !h.over(now), hasAccount(regained, h.account.Id):
		case h.local:
			unsure = append(unsure, h)
		default:
			ended = append(ended, h)
		}
	}
	var said []string
	if len(ended) > 0 {
		said = append(said, i18n.T("gui.flow.keep_ended", on(ended)))
	}
	if len(unsure) > 0 {
		said = append(said, i18n.T("gui.flow.keep_unsure", on(unsure)))
	}
	return strings.Join(said, " ")
}

// kept is where the key can be kept.
func (u unknownKey) kept(now time.Time) []host {
	return slices.DeleteFunc(slices.Clone(u.on), func(h host) bool { return h.over(now) })
}

// spreads are the other accounts u gets into once Keymaster has it, as the
// rules for all keys give it to them.
func (u unknownKey) spreads(d data, now time.Time) []client.Account {
	return slices.DeleteFunc(slices.Clone(d.accounts), func(a client.Account) bool {
		return slices.ContainsFunc(u.on, func(h host) bool { return h.account.Id == a.Id }) || !d.opens(a, time.Time{}, now)
	})
}

// longer are the accounts u is on that let it in longer than their hosts do
// once Keymaster has it, also where it is over already, as the rules for all
// keys give it to them.
func (u unknownKey) longer(d data, now time.Time) []client.Account {
	var accounts []client.Account
	for _, h := range u.on {
		if !h.expiresAt.IsZero() && d.opens(h.account, h.expiresAt, now) {
			accounts = append(accounts, h.account)
		}
	}
	return accounts
}

// opens tells whether a rule for all keys gives a to a new key, for longer
// than until.
func (d data) opens(a client.Account, until, now time.Time) bool {
	return a.IsActive && slices.ContainsFunc(d.rules, func(r client.Rule) bool {
		return r.AllKeys() && !client.Expired(r.ExpiresAt, now) && r.MatchesAccount(a.Id, a.Tags) &&
			(r.ExpiresAt.IsZero() || r.ExpiresAt.After(until))
	})
}

func hasAccount(accounts []client.Account, id client.AccountId) bool {
	return slices.ContainsFunc(accounts, func(a client.Account) bool { return a.Id == id })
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
	restricted := slices.ContainsFunc(keys, func(k unknownKey) bool { return k.restricted })
	local := slices.ContainsFunc(keys, func(k unknownKey) bool {
		return slices.ContainsFunc(k.on, func(h host) bool { return h.local })
	})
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
				now := time.Now()
				can := len(k.kept(now)) > 0
				// a key that cannot be ticked gets nowhere
				var others, longer []client.Account
				if can {
					others, longer = k.spreads(f.data, now), k.longer(f.data, now)
				}
				lost := k.lost(now, longer)
				toggle := func(*gg.Window) { ticked[i] = can && !ticked[i] }
				about := []gg.View{
					s.Paragraph(name, s.Colors.Text, stage.SizeText, true, room-32),
					s.Paragraph(k.Algorithm+" · "+k.accounts()+expiry(k), s.Muted, stage.SizeSmall, false, room-32),
				}
				if lost != "" {
					about = append(about, s.Paragraph(lost, s.Warn, stage.SizeSmall, false, room-32))
				}
				if len(longer) > 0 {
					about = append(about, s.Paragraph(i18n.T("gui.flow.keep_longer", names(longer)), s.Warn, stage.SizeSmall, false, room-32))
				}
				if len(others) > 0 {
					about = append(about, s.Paragraph(i18n.T("gui.flow.keep_spreads", names(others)), s.Warn, stage.SizeSmall, false, room-32))
				}
				// what cannot be kept has room there, but no box to tick
				box := stage.Row(24, 0)
				if can {
					box = s.Checkbox(KeepKeyID(i), name, ticked[i], toggle)
				}
				rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignTop,
					OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() },
					Content: []gg.View{box, stage.Column(room-32, 2, about...)}})))
			}
			if restricted {
				rows = append(rows, s.Paragraph(i18n.T("gui.flow.keep_options"), s.Warn, stage.SizeSmall, false, room))
			}
			if local {
				rows = append(rows, s.Paragraph(i18n.T("gui.flow.keep_local"), s.Muted, stage.SizeSmall, false, room))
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

// expiry tells when the first host stops accepting the key, if one does.
func expiry(k unknownKey) string {
	var first time.Time
	for _, h := range k.kept(time.Now()) {
		if !h.expiresAt.IsZero() && (first.IsZero() || h.expiresAt.Before(first)) {
			first = h.expiresAt
		}
	}
	if at := form.FormatTime(first); at != "" {
		return " · " + i18n.T("gui.flow.until", at)
	}
	return ""
}

// adopt stores keys, each with a rule per account that ends when the host
// would have stopped accepting it. A key without its rules is of no harm;
// the next comparison shows it as what a deploy removes.
func adopt(ctx context.Context, cl client.Client, keys []unknownKey) error {
	for _, k := range keys {
		hosts := k.kept(time.Now())
		if len(hosts) == 0 {
			continue
		}
		pk, err := cl.CreatePublicKey(ctx, k.Algorithm+" "+k.Data, keyName(k.KeyDifference), "", time.Time{})
		if err != nil {
			return err
		}
		for _, h := range hosts {
			if _, err := cl.CreateRule(ctx, client.Rule{PublicKeyId: pk.Id, AccountId: h.account.Id, ExpiresAt: h.expiresAt}); err != nil {
				return err
			}
		}
	}
	return nil
}

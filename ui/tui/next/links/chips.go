// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package links

import (
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// Chip is a link in a form: the record on the other side and when the link
// expires.
type Chip[ID comparable] struct {
	ID      ID
	Label   string
	Expires time.Time
}

// Active reports whether the link has not expired at now.
func (ch Chip[ID]) Active(now time.Time) bool { return !Expired(ch.Expires, now) }

// Expired reports whether an expiry has passed at now, as the client decides
// it: the zero time never expires.
func Expired(expires, now time.Time) bool { return !expires.IsZero() && now.After(expires) }

// String is the chip text: the record and, if set, the expiry.
func (ch Chip[ID]) String() string {
	switch {
	case ch.Expires.IsZero():
		return ch.Label
	case ch.Active(time.Now()):
		return i18n.T("links.until", ch.Label, FormatTime(ch.Expires))
	}
	return i18n.T("links.expired", ch.Label, FormatTime(ch.Expires))
}

// FormatTime shows a time in the local zone; the zero time is never.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}

// ChipTexts are the texts of a chips element.
type ChipTexts struct {
	// Add titles the list of candidates.
	Add fmt.Stringer
	// None says there is nothing that could be linked at all.
	None fmt.Stringer
	// AllLinked says every candidate is linked already.
	AllLinked fmt.Stringer
}

// NewChips edits links as chips: [+] picks one of candidates not linked yet,
// enter sets a chip's expiry.
func NewChips[ID comparable](id string, label fmt.Stringer, texts ChipTexts, candidates func() []Chip[ID]) *form.Chips[Chip[ID]] {
	add := func(c *kit.Ctx, current []Chip[ID], add func(Chip[ID]) tea.Cmd) tea.Cmd {
		all := candidates()
		free := slices.DeleteFunc(slices.Clone(all), func(ch Chip[ID]) bool {
			return slices.ContainsFunc(current, func(cur Chip[ID]) bool { return cur.ID == ch.ID })
		})
		switch {
		case len(all) == 0:
			message.Open(c, message.Info, texts.None, nil)
		case len(free) == 0:
			message.Open(c, message.Info, texts.AllLinked, nil)
		default:
			choose.New(texts.Add, free, func(ch Chip[ID]) string { return ch.Label }).Open(c, add)
		}
		return nil
	}
	return form.NewChips(id, label, Chip[ID].String, add).Edit(editExpiry[ID])
}

type expiry struct {
	ExpiresAt time.Time `form:"expires_at"`
}

func editExpiry[ID comparable](c *kit.Ctx, ch Chip[ID], set func(Chip[ID]) tea.Cmd) tea.Cmd {
	f := form.New[expiry](
		form.NewDateTime("expires_at", i18n.Text("link.form.expires_at_label")),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		),
	).SetInitial(expiry{ch.Expires})
	f.WindowTitle(i18n.RawText(ch.Label)).
		Compact().
		DiscardGuard(crud.DiscardGuard).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d expiry, err error) tea.Cmd {
			if err != nil {
				return nil
			}
			c.Close()
			ch.Expires = d.ExpiresAt
			return set(ch)
		})
	c.Open(f)
	return nil
}

// Change is one step of Changes: what happens to the link to ID. Expires is
// zero on delete.
type Change[ID comparable] struct {
	Kind    client.LinkChangeKind
	ID      ID
	Expires time.Time
}

// Changes are the changes that turn the links old into want: creates and expiry
// updates in the order of want, then deletes in the order of old.
func Changes[ID comparable](old, want []Chip[ID]) []Change[ID] {
	had := make(map[ID]time.Time, len(old))
	for _, ch := range old {
		had[ch.ID] = ch.Expires
	}
	var changes []Change[ID]
	for _, ch := range want {
		expires, ok := had[ch.ID]
		delete(had, ch.ID)
		switch {
		case !ok:
			changes = append(changes, Change[ID]{client.LinkCreate, ch.ID, ch.Expires})
		case !expires.Equal(ch.Expires):
			changes = append(changes, Change[ID]{client.LinkUpdate, ch.ID, ch.Expires})
		}
	}
	for _, ch := range old {
		if _, ok := had[ch.ID]; ok {
			delete(had, ch.ID)
			changes = append(changes, Change[ID]{client.LinkDelete, ch.ID, time.Time{}})
		}
	}
	return changes
}

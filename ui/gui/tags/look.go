// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Day writes the day of t the way the language does.
func Day(t time.Time) string {
	if strings.HasPrefix(i18n.GetLang(), "de") {
		return t.Local().Format("02.01.2006")
	}
	return t.Local().Format(time.DateOnly)
}

// ExpiryText is how lists show when a key or rule expires: the day, as a
// pill that is red once past and yellow when it is soon, or a quiet "never".
func ExpiryText(at time.Time) (text string, tone kit.Tone, pill bool) {
	switch client.KeyExpiry(client.PublicKey{ExpiresAt: at}, time.Now()) {
	case client.ExpiryNever:
		return i18n.T("crud.never"), kit.ToneMuted, false
	case client.ExpiryPast:
		return Day(at), kit.ToneBad, true
	case client.ExpirySoon:
		return Day(at), kit.ToneWarn, true
	}
	return Day(at), kit.ToneMuted, true
}

// ExpiryView draws [ExpiryText].
func ExpiryView(s *stage.Stage, at time.Time) gg.View {
	text, tone, pill := ExpiryText(at)
	if pill {
		return s.Badge(text, tone)
	}
	return s.Text(text, s.Muted, stage.SizeText, false)
}

// Sketch is the picture of a page that has nothing to show yet: a small
// window with the page's icon, and in it drawing, which uses the colors of
// ink. It is 320 by 208 units.
func Sketch(s *stage.Stage, icon string, drawing func(ink Ink) string) gg.View {
	ink := Ink{
		Card: s.Hex(s.Colors.Card), Line: s.Hex(s.Colors.Line), Control: s.Hex(s.Control),
		Mark: s.Hex(s.Mark), Selected: s.Hex(s.Selected),
	}
	var b strings.Builder
	b.WriteString(ink.Rect(16, 48, 288, 112, 56, ink.Selected, ""))
	b.WriteString(ink.Rect(40, 20, 240, 168, 12, ink.Card, `stroke="`+ink.Control+`" stroke-width="1.5"`))
	fmt.Fprintf(&b, `<path d="M88 20V188" stroke="%s" stroke-width="1.5"/><circle cx="58" cy="36" r="4" fill="%s"/>`, ink.Line, ink.Mark)
	for i := range 5 {
		c := ink.Line
		if i == 0 {
			c = ink.Mark
		}
		b.WriteString(ink.Rect(52, 52+float32(i)*16, 24, 6, 3, c, ""))
	}
	b.WriteString(ink.Rect(104, 40, 56, 8, 4, ink.Control, ""))
	b.WriteString(drawing(ink))
	fmt.Fprintf(&b, `<circle cx="272" cy="160" r="26" fill="%s"/><circle cx="272" cy="160" r="22" fill="%s"/>`, ink.Card, s.Hex(s.Fill))
	fmt.Fprintf(&b, `<g transform="translate(261 149) scale(.917)"><path d="%s" fill="none" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></g>`, icon)
	return stage.Picture(b.String(), 320, 208, 320)
}

// Ink are the colors of a [Sketch], as SVG writes them.
type Ink struct {
	Card, Line, Control, Mark, Selected string
}

// Rect is a rounded rectangle; extra are more attributes.
func (Ink) Rect(x, y, w, h, r float32, fill, extra string) string {
	return fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s" %s/>`, x, y, w, h, r, fill, extra)
}

// KeySide names the key side of r for people: all keys, a tag or the key's
// comment.
func KeySide(r client.Rule, pks []client.PublicKey) string {
	if i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Id == r.PublicKeyId }); r.PublicKeyId != 0 && i >= 0 {
		return cmp.Or(pks[i].Comment, pks[i].Algorithm)
	}
	return ruleset.KeyText(r, pks)
}

// AccountSide names the account side of r: all accounts, a tag or the
// account's address.
func AccountSide(r client.Rule, accounts []client.Account) string {
	if i := slices.IndexFunc(accounts, func(a client.Account) bool { return a.Id == r.AccountId }); r.AccountId != 0 && i >= 0 {
		return accounts[i].Address()
	}
	return ruleset.AccountText(r, accounts)
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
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

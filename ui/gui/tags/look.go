// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file writes dates, expiry times and the two sides of a rule the way
// lists show them.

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

// Moment writes t to the minute, "" for none. At midnight it is a day.
func Moment(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if l := t.Local(); l.Hour() != 0 || l.Minute() != 0 {
		return Day(t) + ", " + l.Format("15:04")
	}
	return Day(t)
}

// Away is how far at is from now in the largest unit that says enough, such
// as "4 days" to come and "4 days ago". What is on the same day is today.
func Away(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	date := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	days, key := int(date(at).Sub(date(now)).Hours()/24), "gui.away.in_"
	if days == 0 {
		return i18n.T("gui.away.today")
	}
	if days < 0 {
		days, key = -days, "gui.away.ago_"
	}
	n, unit := days, "day"
	switch {
	case days >= 2*365:
		n, unit = int(float64(days)/365.25+.5), "year"
	case days >= 60:
		n, unit = int(float64(days)/30.44+.5), "month"
	}
	if n != 1 {
		unit += "s"
	}
	return i18n.T(key+unit, n)
}

// Ago is how long at is past: [Away], but to the minute on the first day.
func Ago(at, now time.Time) string {
	past := now.Sub(at)
	n, unit := int(past.Hours()), "hour"
	switch {
	case past < time.Minute:
		return i18n.T("gui.away.now")
	case past >= 24*time.Hour:
		return Away(at, now)
	case past < time.Hour:
		n, unit = int(past.Minutes()), "minute"
	}
	if n != 1 {
		unit += "s"
	}
	return i18n.T("gui.away.ago_"+unit, n)
}

// ExpiryText is how lists show when a key or rule expires: how far that is
// away, as a pill that is red once past and yellow when it is soon, or a quiet
// "never". [Moment] is the exact time, for a tooltip.
func ExpiryText(at time.Time) (text string, tone kit.Tone, pill bool) {
	now := time.Now()
	switch client.KeyExpiry(client.PublicKey{ExpiresAt: at}, now) {
	case client.ExpiryNever:
		return i18n.T("crud.never"), kit.ToneMuted, false
	case client.ExpiryPast:
		return Away(at, now), kit.ToneBad, true
	case client.ExpirySoon:
		return Away(at, now), kit.ToneWarn, true
	}
	return Away(at, now), kit.ToneMuted, true
}

// ExpirySentence is [ExpiryText] where no title says what it is.
func ExpirySentence(at time.Time) string {
	now := time.Now()
	switch today := Away(at, now) == i18n.T("gui.away.today"); {
	case at.IsZero():
		return i18n.T("gui.expires.never")
	case client.Expired(at, now):
		return i18n.T("gui.expires.past", Away(at, now))
	case today:
		return i18n.T("gui.expires.today")
	}
	return i18n.T("gui.expires.in", Away(at, now))
}

// ExpiryView draws [ExpiryText], with the exact time as the tooltip id.
func ExpiryView(s *stage.Stage, id string, at time.Time) gg.View {
	text, tone, pill := ExpiryText(at)
	if pill {
		return s.Hint(id, Moment(at), s.Badge(text, tone))
	}
	return s.Text(text, s.Muted, stage.SizeText, false)
}

// ExpiryBadge draws [ExpirySentence], with the exact time as the tooltip id.
func ExpiryBadge(s *stage.Stage, id string, at time.Time) gg.View {
	_, tone, _ := ExpiryText(at)
	return s.Hint(id, Moment(at), s.Badge(ExpirySentence(at), tone))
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

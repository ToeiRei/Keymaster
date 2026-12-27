// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package insight holds what the dashboard and the analytics page share: the
// state of each account, the history of deploys and verifies from the audit
// log, and the charts that show them.
package insight

import (
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Palette are the colors of charts. They mark areas only, never text.
type Palette struct {
	Series1, Series2, Good, Warn, Bad, Light, Inactive gg.Color
}

func rgb(v uint32) gg.Color { return gg.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }

// Colors is the palette of the theme s draws in.
func Colors(s *stage.Stage) Palette {
	if s.Dark {
		return Palette{rgb(0x5b8cf0), rgb(0xcf6d17), rgb(0x2f9e6e), rgb(0xf3c56b), rgb(0xe06058), rgb(0x97b8ff), rgb(0x7d8796)}
	}
	return Palette{rgb(0x2857c5), rgb(0xd9730d), rgb(0x1c6b47), rgb(0xb47d00), rgb(0xb3261e), rgb(0x5b84dc), rgb(0x828c9c)}
}

// State is where an account stands, as last known; each account has one.
// Whether its host answers now is not part of it, see [NotReached].
type State int

// The states, in the order shown.
const (
	StateOK State = iota
	StateDirty
	StateNever
	StateInactive
	States
)

// Filter is the value of the account list's "state" filter for st.
func (st State) Filter() string {
	return [States]string{"ok", "dirty", "never", "inactive"}[st]
}

// Name is the state's name for a user.
func (st State) Name() string {
	return i18n.T("gui.insight.state." + st.Filter())
}

// Color is the state's color in p.
func (st State) Color(p Palette) gg.Color {
	return [States]gg.Color{p.Good, p.Warn, p.Light, p.Inactive}[st]
}

// Classify gives every account its state. A host that did not answer keeps
// the last known one: it may just be behind a VPN.
func Classify(accounts, dirty []client.Account, health []client.AccountHealth) map[client.AccountId]State {
	states := make(map[client.AccountId]State, len(accounts))
	for _, a := range accounts {
		states[a.Id] = StateOK
	}
	for _, a := range dirty {
		states[a.Id] = StateDirty
	}
	for _, h := range health {
		// nothing is known of it yet
		if Never(h) && states[h.Account] == StateOK {
			states[h.Account] = StateNever
		}
	}
	for _, a := range accounts {
		if !a.IsActive {
			states[a.Id] = StateInactive
		}
	}
	return states
}

// Has tells whether h has the finding code.
func Has(h client.AccountHealth, code string) bool {
	for _, f := range h.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// The values of the account list's "contact" filter.
const (
	ContactFailing = client.FindingFailing
	ContactStale   = client.FindingStale
)

// NotReached names the hint on a host that did not answer lately or for
// long, "" for others.
func NotReached(h client.AccountHealth) string {
	for _, code := range []string{ContactFailing, ContactStale} {
		if Has(h, code) {
			return ContactName(code)
		}
	}
	return ""
}

// Never tells whether Keymaster never reached the host, so that nothing is
// known of it.
func Never(h client.AccountHealth) bool {
	return Has(h, client.FindingNeverReached) || Has(h, client.FindingFailing) && h.LastContact.IsZero()
}

// ContactName is the name of a value of the "contact" filter.
func ContactName(code string) string { return i18n.T("gui.insight.contact." + code) }

// CountStates counts the accounts per state.
func CountStates(accounts []client.Account, states map[client.AccountId]State) (n [States]int) {
	for _, a := range accounts {
		n[states[a.Id]]++
	}
	return n
}

// Date is t as a day with its year, in local time.
func Date(t time.Time) string { return t.Local().Format(i18n.T("gui.insight.date")) }

// Day is t as a day without its year.
func Day(t time.Time) string { return t.Local().Format(i18n.T("gui.insight.day")) }

// Moment is t as a day with the time.
func Moment(t time.Time) string { return t.Local().Format(i18n.T("gui.insight.moment")) }

// Midnight is the start of t's day in local time.
func Midnight(t time.Time) time.Time {
	y, m, d := t.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// Monday is the start of t's week.
func Monday(t time.Time) time.Time {
	d := Midnight(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// Count is the text of key+"_one" for 1, else of key+"_many" with n.
func Count(key string, n int) string {
	if n == 1 {
		return i18n.T(key + "_one")
	}
	return i18n.T(key+"_many", n)
}

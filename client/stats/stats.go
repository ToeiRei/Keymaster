// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package stats gathers what the dashboard and analytics pages show, so
// every frontend counts alike.
package stats

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Tone says how a row should look: kinds of findings, unusual or unknown values.
type Tone int

const (
	Plain Tone = iota
	Good
	Muted
	Warn
	Bad
)

// Match picks the accounts of a row and tells why, "" if obvious.
type Match func(client.AccountHealth) (detail string, ok bool)

// Entry is one row of a section. Accounts or Keys pick what it counts, nil
// when there is nothing to list; Detail says the accounts list wants the
// detail column.
type Entry struct {
	Label    string
	Tone     Tone
	Count    int
	Weak     int
	Explain  string
	Accounts Match
	Detail   bool
	Keys     func(client.PublicKey) bool
}

// Section is a group of rows under a title.
type Section struct {
	Title   string
	Entries []Entry
}

// FindingName is the finding's name for a user.
func FindingName(code string) string { return i18n.T("analytics.finding." + code) }

// ServerName is "OpenSSH 10.0p2", or "unknown".
func ServerName(name, version string) string {
	if name == "" {
		return i18n.T("analytics.unknown")
	}
	return strings.TrimSpace(name + " " + version)
}

// OrUnknown is s, or "unknown" when it is empty.
func OrUnknown(s string) string {
	if s == "" {
		return i18n.T("analytics.unknown")
	}
	return s
}

// LoadSections reads the analytics sections.
func LoadSections(ctx context.Context, cl client.Client, now time.Time) ([]Section, error) {
	health, err := cl.ListAccountHealth(ctx)
	if err != nil {
		return nil, err
	}
	servers, err := cl.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	return Sections(health, servers, keys, now), nil
}

// Sections groups the data, most important first.
func Sections(health []client.AccountHealth, servers []client.Server, keys []client.PublicKey, now time.Time) []Section {
	return []Section{
		attention(health),
		serverSection(servers),
		systemKeys(health),
		userKeys(keys),
		expiry(keys, now),
	}
}

func attention(health []client.AccountHealth) Section {
	s := Section{Title: i18n.T("analytics.attention.title")}
	counts := map[string]int{}
	for _, h := range health {
		for _, f := range h.Findings {
			counts[f.Code]++
		}
	}
	for i, code := range client.FindingCodes {
		if counts[code] == 0 {
			continue
		}
		t := Warn
		if i < client.SeriousFindings {
			t = Bad
		}
		s.Entries = append(s.Entries, Entry{FindingName(code), t, counts[code], 0, i18n.T("analytics.explain." + code),
			func(h client.AccountHealth) (string, bool) {
				for _, f := range h.Findings {
					if f.Code == code {
						return f.Detail, true
					}
				}
				return "", false
			}, true, nil})
	}
	if len(s.Entries) == 0 {
		s.Entries = []Entry{{i18n.T("dashboard.all_good"), Good, 0, 0, i18n.T("analytics.explain.all_good"), nil, false, nil}}
	}
	return s
}

func serverSection(servers []client.Server) Section {
	s := Section{Title: i18n.T("analytics.servers.title")}
	for _, srv := range servers {
		t, explain := Plain, i18n.T("analytics.explain.server")
		switch {
		case srv.Name == "":
			t, explain = Muted, i18n.T("analytics.explain.server_unknown")
		case srv.Unusual:
			t, explain = Warn, i18n.T("analytics.explain.server_unusual")
		}
		s.Entries = append(s.Entries, Entry{ServerName(srv.Name, srv.Version), t, len(srv.Accounts), 0, explain,
			func(h client.AccountHealth) (string, bool) {
				return "", h.Server == srv.Name && (srv.Name == "" || h.Version == srv.Version)
			}, false, nil})
	}
	if len(s.Entries) == 0 {
		s.Entries = []Entry{{i18n.T("dashboard.no_servers"), Muted, 0, 0, i18n.T("analytics.explain.server_unknown"), nil, false, nil}}
	}
	return s
}

func systemKeys(health []client.AccountHealth) Section {
	s := Section{Title: i18n.T("analytics.system_keys.title")}
	counts := map[string]int{}
	for _, h := range health {
		counts[h.SystemKeyType]++
	}
	for keyType, n := range counts {
		t, explain := Plain, i18n.T("analytics.explain.system_key", keyType)
		if keyType == "" {
			t, explain = Muted, i18n.T("analytics.explain.system_key_unknown")
		}
		s.Entries = append(s.Entries, Entry{OrUnknown(keyType), t, n, 0, explain,
			func(h client.AccountHealth) (string, bool) { return "", h.SystemKeyType == keyType }, false, nil})
	}
	sortEntries(s.Entries)
	if len(s.Entries) == 0 {
		s.Entries = []Entry{{i18n.T("analytics.none"), Muted, 0, 0, "", nil, false, nil}}
	}
	return s
}

func userKeys(keys []client.PublicKey) Section {
	s := Section{Title: i18n.T("analytics.user_keys.title")}
	index := map[string]int{}
	for _, k := range keys {
		i, ok := index[k.Algorithm]
		if !ok {
			algorithm := k.Algorithm
			i = len(s.Entries)
			index[algorithm] = i
			s.Entries = append(s.Entries, Entry{algorithm, Plain, 0, 0, i18n.T("analytics.explain.user_key"), nil, false,
				func(k client.PublicKey) bool { return k.Algorithm == algorithm }})
		}
		e := &s.Entries[i]
		e.Count++
		if client.WeakKey(k) {
			e.Weak++
			e.Tone, e.Explain = Warn, i18n.T("analytics.explain.user_key_weak")
		}
	}
	sortEntries(s.Entries)
	if len(s.Entries) == 0 {
		s.Entries = []Entry{{i18n.T("analytics.none"), Muted, 0, 0, "", nil, false, nil}}
	}
	return s
}

// expiries are the expiry groups in the order shown, with their names.
var expiries = []struct {
	expiry client.Expiry
	key    string
	tone   Tone
}{
	{client.ExpiryPast, "past", Bad},
	{client.ExpirySoon, "soon", Warn},
	{client.ExpiryLater, "later", Plain},
	{client.ExpiryNever, "never", Plain},
}

func expiry(keys []client.PublicKey, now time.Time) Section {
	s := Section{Title: i18n.T("analytics.expiry.title")}
	for _, e := range expiries {
		n := 0
		for _, k := range keys {
			if client.KeyExpiry(k, now) == e.expiry {
				n++
			}
		}
		t := e.tone
		if n == 0 {
			t = Muted
		}
		var pick func(client.PublicKey) bool
		if n > 0 {
			want := e.expiry
			pick = func(k client.PublicKey) bool { return client.KeyExpiry(k, now) == want }
		}
		s.Entries = append(s.Entries, Entry{i18n.T("analytics.expiry." + e.key), t, n, 0, i18n.T("analytics.explain.expiry_" + e.key), nil, false, pick})
	}
	return s
}

// sortEntries puts the largest counts first, muted ones last.
func sortEntries(es []Entry) {
	slices.SortStableFunc(es, func(a, b Entry) int {
		if (a.Tone == Muted) != (b.Tone == Muted) {
			if a.Tone == Muted {
				return 1
			}
			return -1
		}
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
}

// AccountRow is one account of a row's list; Detail is what put it there.
type AccountRow struct {
	Account client.Account
	Health  client.AccountHealth
	Dirty   bool
	Detail  string
}

// Accounts lists the accounts m picks, in health order.
func Accounts(ctx context.Context, cl client.Client, m Match) ([]AccountRow, error) {
	accounts, err := cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	health, err := cl.ListAccountHealth(ctx)
	if err != nil {
		return nil, err
	}
	dirty, err := cl.ListAccountsDirty(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[client.AccountId]client.Account{}
	for _, a := range accounts {
		byID[a.Id] = a
	}
	isDirty := map[client.AccountId]bool{}
	for _, a := range dirty {
		isDirty[a.Id] = true
	}
	var rows []AccountRow
	for _, h := range health {
		a, known := byID[h.Account]
		if detail, ok := m(h); ok && known {
			rows = append(rows, AccountRow{a, h, isDirty[a.Id], detail})
		}
	}
	return rows, nil
}

// Keys lists the keys pick selects.
func Keys(ctx context.Context, cl client.Client, pick func(client.PublicKey) bool) ([]client.PublicKey, error) {
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(keys, func(k client.PublicKey) bool { return !pick(k) }), nil
}

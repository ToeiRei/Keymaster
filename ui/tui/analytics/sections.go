// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// timeNow is the clock, a seam for tests.
var timeNow = time.Now

// FindingName is the finding's name for a user.
func FindingName(code string) string { return i18n.T("analytics.finding." + code) }

// buildSections turns the data into the tiles, most important first.
func buildSections(health []client.AccountHealth, servers []client.Server, keys []client.PublicKey, now time.Time) []section {
	return []section{
		attention(health),
		serverSection(servers),
		systemKeys(health),
		userKeys(keys),
		expiry(keys, now),
	}
}

func attention(health []client.AccountHealth) section {
	s := section{title: i18n.T("analytics.attention.title")}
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
		name, t := FindingName(code), warn
		if i < client.SeriousFindings {
			t = bad
		}
		s.entries = append(s.entries, entry{name, t, counts[code], 0, i18n.T("analytics.explain." + code),
			func(c *kit.Ctx, cl client.Client) tea.Cmd {
				return openAccounts(c, cl, name, func(h client.AccountHealth) (string, bool) {
					for _, f := range h.Findings {
						if f.Code == code {
							return f.Detail, true
						}
					}
					return "", false
				}, true)
			}})
	}
	if len(s.entries) == 0 {
		s.entries = []entry{{i18n.T("dashboard.all_good"), good, 0, 0, i18n.T("analytics.explain.all_good"), nil}}
	}
	return s
}

func serverSection(servers []client.Server) section {
	s := section{title: i18n.T("analytics.servers.title")}
	for _, srv := range servers {
		label, t, explain := serverName(srv.Name, srv.Version), plain, i18n.T("analytics.explain.server")
		switch {
		case srv.Name == "":
			t, explain = muted, i18n.T("analytics.explain.server_unknown")
		case srv.Unusual:
			t, explain = warn, i18n.T("analytics.explain.server_unusual")
		}
		s.entries = append(s.entries, entry{label, t, len(srv.Accounts), 0, explain,
			func(c *kit.Ctx, cl client.Client) tea.Cmd {
				return openAccounts(c, cl, label, func(h client.AccountHealth) (string, bool) {
					return "", h.Server == srv.Name && (srv.Name == "" || h.Version == srv.Version)
				}, false)
			}})
	}
	if len(s.entries) == 0 {
		s.entries = []entry{{i18n.T("dashboard.no_servers"), muted, 0, 0, i18n.T("analytics.explain.server_unknown"), nil}}
	}
	return s
}

func systemKeys(health []client.AccountHealth) section {
	s := section{title: i18n.T("analytics.system_keys.title")}
	counts := map[string]int{}
	for _, h := range health {
		counts[h.SystemKeyType]++
	}
	for keyType, n := range counts {
		label, t, explain := orUnknown(keyType), plain, i18n.T("analytics.explain.system_key", keyType)
		if keyType == "" {
			t, explain = muted, i18n.T("analytics.explain.system_key_unknown")
		}
		s.entries = append(s.entries, entry{label, t, n, 0, explain,
			func(c *kit.Ctx, cl client.Client) tea.Cmd {
				return openAccounts(c, cl, label, func(h client.AccountHealth) (string, bool) {
					return "", h.SystemKeyType == keyType
				}, false)
			}})
	}
	sortEntries(s.entries)
	if len(s.entries) == 0 {
		s.entries = []entry{{i18n.T("analytics.none"), muted, 0, 0, "", nil}}
	}
	return s
}

func userKeys(keys []client.PublicKey) section {
	s := section{title: i18n.T("analytics.user_keys.title")}
	index := map[string]int{}
	for _, k := range keys {
		i, ok := index[k.Algorithm]
		if !ok {
			algorithm := k.Algorithm
			i = len(s.entries)
			index[algorithm] = i
			s.entries = append(s.entries, entry{algorithm, plain, 0, 0, i18n.T("analytics.explain.user_key"),
				func(c *kit.Ctx, cl client.Client) tea.Cmd {
					return openKeys(c, cl, algorithm, func(k client.PublicKey) bool { return k.Algorithm == algorithm })
				}})
		}
		e := &s.entries[i]
		e.count++
		if client.WeakKey(k) {
			e.weak++
			e.tone, e.explain = warn, i18n.T("analytics.explain.user_key_weak")
		}
	}
	sortEntries(s.entries)
	if len(s.entries) == 0 {
		s.entries = []entry{{i18n.T("analytics.none"), muted, 0, 0, "", nil}}
	}
	return s
}

// expiries are the expiry groups in the order shown, with their names.
var expiries = []struct {
	expiry client.Expiry
	key    string
	tone   tone
}{
	{client.ExpiryPast, "past", bad},
	{client.ExpirySoon, "soon", warn},
	{client.ExpiryLater, "later", plain},
	{client.ExpiryNever, "never", plain},
}

func expiry(keys []client.PublicKey, now time.Time) section {
	s := section{title: i18n.T("analytics.expiry.title")}
	for _, e := range expiries {
		n := 0
		for _, k := range keys {
			if client.KeyExpiry(k, now) == e.expiry {
				n++
			}
		}
		t := e.tone
		if n == 0 {
			t = muted
		}
		label, want := i18n.T("analytics.expiry."+e.key), e.expiry
		var open func(c *kit.Ctx, cl client.Client) tea.Cmd
		if n > 0 {
			open = func(c *kit.Ctx, cl client.Client) tea.Cmd {
				return openKeys(c, cl, label, func(k client.PublicKey) bool { return client.KeyExpiry(k, timeNow()) == want })
			}
		}
		s.entries = append(s.entries, entry{label, t, n, 0, i18n.T("analytics.explain.expiry_" + e.key), open})
	}
	return s
}

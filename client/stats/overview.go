// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stats

import (
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/ruleset"
)

// Overview is what the dashboard shows.
type Overview struct {
	Accounts, ActiveAccounts            int
	PublicKeys, AllAccountsKeys         int
	ExpiredKeys, ExpiringKeys, WeakKeys int
	UpToDate, Outdated                  int
	// Findings count the accounts per finding, most serious first.
	Findings []Count
	// Releases are the known server releases, most accounts first;
	// UnknownServers counts the accounts whose server is not known.
	Releases       []Release
	UnknownServers int
	// AuditLogs are the newest entries of the activity filter, newest first.
	AuditLogs []client.AuditLog
	Formatter auditdisplay.Formatter
}

// Count is how many accounts have a finding.
type Count struct {
	Code string
	N    int
}

// Release is how many accounts run a server release.
type Release struct {
	Name, Version string
	Unusual       bool
	Accounts      int
}

// recentLogs is how many entries an overview reads.
const recentLogs = 25

// LoadOverview gathers the dashboard data with the recent activity filter selects.
func LoadOverview(ctx context.Context, c client.Client, filter client.AuditFilter) (Overview, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return Overview{}, err
	}
	publicKeys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return Overview{}, err
	}
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		return Overview{}, err
	}
	rules, err := c.ListRules(ctx, false)
	if err != nil {
		return Overview{}, err
	}
	logs, err := client.ListFilteredAuditLogs(ctx, c, filter, 0, recentLogs)
	if err != nil {
		return Overview{}, err
	}
	servers, err := c.ListServers(ctx)
	if err != nil {
		return Overview{}, err
	}
	health, err := c.ListAccountHealth(ctx)
	if err != nil {
		return Overview{}, err
	}

	d := Overview{
		Accounts:   len(accounts),
		PublicKeys: len(publicKeys),
		UpToDate:   len(accounts) - len(dirty),
		Outdated:   len(dirty),
		AuditLogs:  logs,
		Formatter:  auditdisplay.New(accounts, publicKeys),
	}
	for _, a := range accounts {
		if a.IsActive {
			d.ActiveAccounts++
		}
	}
	now := time.Now()
	for _, k := range publicKeys {
		if ruleset.AllAccounts(rules, k, now) {
			d.AllAccountsKeys++
		}
		switch client.KeyExpiry(k, now) {
		case client.ExpiryPast:
			d.ExpiredKeys++
		case client.ExpirySoon:
			d.ExpiringKeys++
		}
		if client.WeakKey(k) {
			d.WeakKeys++
		}
	}
	for _, s := range servers {
		if s.Name == "" {
			d.UnknownServers += len(s.Accounts)
			continue
		}
		d.Releases = append(d.Releases, Release{s.Name, s.Version, s.Unusual, len(s.Accounts)})
	}
	d.Findings = CountFindings(health)
	return d, nil
}

// CountFindings counts the accounts per finding, ordered as
// client.FindingCodes.
func CountFindings(health []client.AccountHealth) []Count {
	n := map[string]int{}
	for _, h := range health {
		for _, f := range h.Findings {
			n[f.Code]++
		}
	}
	var counts []Count
	for _, code := range client.FindingCodes {
		if n[code] > 0 {
			counts = append(counts, Count{code, n[code]})
		}
	}
	return counts
}

// Serious tells whether a finding needs action soon.
func Serious(code string) bool {
	return slices.Contains(client.FindingCodes[:client.SeriousFindings], code)
}

// Recent returns the newest n of logs (newest first), oldest first.
func Recent(logs []client.AuditLog, n int) []client.AuditLog {
	out := slices.Clone(logs[:min(n, len(logs))])
	slices.Reverse(out)
	return out
}

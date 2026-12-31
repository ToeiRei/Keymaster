// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests reading the history, sorting accounts into states and
// sizing the parts of bars.

package insight

import (
	"context"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

func TestClassify(t *testing.T) {
	accounts := []client.Account{{Id: 1, IsActive: true}, {Id: 2, IsActive: true}, {Id: 3, IsActive: true}, {Id: 4, IsActive: true}, {Id: 5}, {Id: 6, IsActive: true}}
	dirty := []client.Account{{Id: 2}, {Id: 3}, {Id: 5}}
	health := []client.AccountHealth{
		{Account: 3, Findings: []client.Finding{{client.FindingFailing, ""}, {client.FindingStale, ""}}},
		{Account: 4, Findings: []client.Finding{{client.FindingStale, ""}}},
		{Account: 6, Findings: []client.Finding{{client.FindingNeverReached, ""}}},
	}
	states := Classify(accounts, dirty, health)
	for id, want := range map[client.AccountId]State{1: StateOK, 2: StateDirty, 3: StateDirty, 4: StateOK, 5: StateInactive, 6: StateNever} {
		if states[id] != want {
			t.Errorf("account %d: %v, want %v", id, states[id], want)
		}
	}
	if n := CountStates(accounts, states); n != [States]int{2, 2, 1, 1} {
		t.Errorf("counts %v", n)
	}
	if NotReached(health[0]) != ContactName(ContactFailing) || NotReached(health[1]) != ContactName(ContactStale) || NotReached(health[2]) != "" {
		t.Error("a host that did not answer gets a hint")
	}
}

func TestSharesKeepSmallPartsVisible(t *testing.T) {
	got := Shares([]int{99, 0, 1}, 200, 6)
	if got[1] != 0 || got[2] != 6 || math.Abs(float64(got[0]-194)) > .01 {
		t.Fatalf("shares %v", got)
	}
}

// days serves one entry per day back from now, newest first, and counts the
// pages read.
func days(now time.Time, n int, pages *int) client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			*pages++
			id := n
			if after > 0 {
				id = int(after) - 1
			}
			var out []client.AuditLog
			for ; id > 0 && len(out) < limit; id-- {
				result := "success"
				if id%2 == 0 {
					result = "error"
				}
				out = append(out, client.AuditLog{Id: client.AuditLogId(id), Timestamp: now.AddDate(0, 0, id-n), Action: "account.verify",
					Details: client.AuditLogDetails{{Key: "accountId", Value: strconv.Itoa(id % 3)}, {Key: "result", Value: result}}})
			}
			return out, nil
		},
	}))
}

func TestReadHistory(t *testing.T) {
	defer func(p, m int) { pageSize, maxEntries = p, m }(pageSize, maxEntries)
	pageSize, maxEntries = 10, 50
	now := time.Now()
	pages := 0
	cl := days(now, 200, &pages)

	h, err := ReadHistory(t.Context(), cl, History{}, now.AddDate(0, 0, -15))
	if err != nil || h.Complete || h.Capped || !h.Covers(now.AddDate(0, 0, -15)) || pages != 3 || len(h.Ops) != 30 {
		t.Fatalf("first read: %v pages %d ops %d %+v", err, pages, len(h.Ops), h.Capped)
	}
	// covered already: nothing is read
	if h, _ = ReadHistory(t.Context(), cl, h, now.AddDate(0, 0, -5)); pages != 3 {
		t.Fatalf("read again: %d pages", pages)
	}
	// further back than the bound
	h, _ = ReadHistory(t.Context(), cl, h, now.AddDate(-1, 0, 0))
	if !h.Capped || h.Complete || len(h.Ops) != 50 || !h.Missing(h.Since.AddDate(0, 0, -1)) || h.Missing(h.Since) {
		t.Fatalf("capped: %+v ops %d", h.Capped, len(h.Ops))
	}

	pages = 0
	h, _ = ReadHistory(t.Context(), days(now, 7, &pages), History{}, now.AddDate(-1, 0, 0))
	if !h.Complete || h.Capped || pages != 1 || len(h.Ops) != 7 || h.Missing(now.AddDate(-1, 0, 0)) {
		t.Fatalf("complete: %+v", h)
	}
	if !h.Ops[1].Failed || h.Ops[0].Failed || h.Ops[0].Account != "1" || h.Ops[0].Deploy {
		t.Fatalf("ops %+v", h.Ops[:2])
	}
}

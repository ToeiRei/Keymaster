// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// today is the day the tests play on.
var today = time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local)

// fake logs the calls that touch hosts.
type fake struct {
	mu   sync.Mutex
	log  []string
	logs []client.AuditLog
}

func (f *fake) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

// entry is a log entry days ago.
func entry(id int, action string, days int, account int, result string) client.AuditLog {
	return client.AuditLog{Id: client.AuditLogId(id), Action: action, Timestamp: today.AddDate(0, 0, -days),
		Details: client.AuditLogDetails{{Key: "accountId", Value: strconv.Itoa(account)}, {Key: "result", Value: result}}}
}

// history has, newest first, a failed verify today, a deploy yesterday and
// a deploy in November.
func history() []client.AuditLog {
	return []client.AuditLog{
		entry(3, "account.verify", 0, 2, "error"),
		entry(2, "account.deploy", 1, 1, "success"),
		entry(1, "account.deploy", 40, 1, "success"),
	}
}

func (f *fake) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{
				{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true},
				{Id: 2, Username: "admin", Host: "router", Port: 22, IsActive: true},
			}, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return []client.Account{{Id: 2}}, nil },
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{
				{Account: 1, Server: "OpenSSH", Version: "10.0p2", SystemKeyType: "ed25519"},
				{Account: 2, Server: "Dropbear", Version: "2025.89", Unusual: true, SystemKeyType: "rsa",
					Findings: []client.Finding{{Code: "unusual_server", Detail: "dropbear_2025.89"}}},
			}, nil
		},
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{{"OpenSSH", "10.0p2", false, []client.AccountId{1}}, {"Dropbear", "2025.89", true, []client.AccountId{2}}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{
				{Id: 1, Algorithm: "ssh-ed25519", Comment: "alice"},
				{Id: 2, Algorithm: "ssh-dss", Comment: "museum", ExpiresAt: today.Add(-time.Hour)},
			}, nil
		},
		ListTags:  func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListRules: func(context.Context, bool) ([]client.Rule, error) { return nil, nil },
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, _ int) ([]client.AuditLog, error) {
			if after > 0 {
				return nil, nil
			}
			return f.logs, nil
		},
		AccountHostInfo: func(context.Context, client.AccountId) ([]client.HostInfo, error) {
			return []client.HostInfo{{Label: i18n.RawText("SSH server"), Value: i18n.RawText("SSH-2.0-dropbear_2025.89")}}, nil
		},
		CompareAccounts: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, ids ...client.AccountId) ([]client.Difference, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.log = append(f.log, fmt.Sprintf("compare %v", ids))
			return nil, nil
		},
	}))
}

// shown is the loaded page with the header the app would show for it, and
// where it went last.
func shown(t *testing.T, f *fake) (*Page, *gg.Window, *kit.Place) {
	t.Helper()
	timeNow = func() time.Time { return today }
	t.Cleanup(func() { timeNow = time.Now })
	p := New(f.client())
	page := kittest.Page(p)
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		if head := p.Header(w); head != nil {
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Content: []gg.View{head, page(w)}})
		}
		return page(w)
	})
	went := &kit.Place{}
	kit.OnGoTo(w, func(_ *gg.Window, place kit.Place) { *went = place })
	kittest.Pump(t, w, func() bool { return p.data != nil && !p.histLoading && p.history.Complete })
	w.TestRender(nil)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	return p, w, went
}

// reach scrolls to the control called leaf and clicks it.
func reach(t *testing.T, w *gg.Window, leaf string) {
	t.Helper()
	w.ScrollToView(kittest.ID(t, w, leaf))
	w.TestRender(nil)
	kittest.Click(t, w, leaf)
	w.TestRender(nil)
}

func has(t *testing.T, w *gg.Window, wants ...string) {
	t.Helper()
	s := kittest.Texts(w)
	for _, want := range wants {
		if !strings.Contains(s, want) {
			t.Errorf("page misses %q:\n%s", want, s)
		}
	}
}

func TestShowsTheAnalysis(t *testing.T) {
	_, w, went := shown(t, &fake{logs: history()})
	has(t, w, "2 accounts", "Hosts that stand out", "router", "Activity", "YTD", "2026-01-01 to 2026-12-26",
		"3 operations", "Operations per account", "root@web", "admin@router", "Inventory today", "Next expiries", "museum",
		"SSH servers", "Dropbear 2025.89", "OpenSSH 10.0p2", "User keys", "ssh-dss (1 weak)", "expired", "without expiry",
		"Last active on 2026-12-26, today.")
	for leaf, place := range map[string]kit.Place{
		insight.LegendID(insight.StateDirty): {Page: "accounts", Filters: map[string][]string{"state": {"dirty"}}},
		AllKeysID:                            {Page: "publickeys"},
		RowID(secExpiry, 0):                  {Page: "publickeys", Filters: map[string][]string{"expiry": {"expired"}}},
		"expiry_2":                           {Page: "publickeys", Key: "2"},
	} {
		reach(t, w, leaf)
		if !reflect.DeepEqual(*went, place) {
			t.Errorf("%s went to %+v, want %+v", leaf, *went, place)
		}
	}
}

func TestOpensAFinding(t *testing.T) {
	f := &fake{logs: history()}
	p, w, went := shown(t, f)
	reach(t, w, RowID(secHosts, 0))
	has(t, w, "dropbear_2025.89", "Never reached")

	reach(t, w, "host_2")
	if want := (kit.Place{Page: "accounts", Key: "2"}); !reflect.DeepEqual(*went, want) {
		t.Errorf("went to %+v, want %+v", *went, want)
	}
	reach(t, w, InfoID+"_2")
	kittest.Pump(t, w, func() bool {
		texts := kittest.Texts(w)
		return strings.Contains(texts, "SSH server") && strings.Contains(texts, "SSH-2.0-")
	})
	w.DialogDismiss()
	w.TestRender(nil)

	reach(t, w, DeployID)
	if kit.Covered(w) == nil {
		t.Fatal("a deploy does not cover the window")
	}
	kit.Wait()
	kit.Uncover(w)
	w.TestRender(nil)
	if got := f.calls(); !slices.Equal(got, []string{"compare [2]"}) {
		t.Fatalf("calls %v", got)
	}

	reach(t, w, OpenID)
	l, ok := p.list.(interface {
		head() (string, func(*gg.Window))
	})
	if !ok {
		t.Fatalf("list %T", p.list)
	}
	title, _ := l.head()
	has(t, w, title)
	if p.Actions(w) != nil {
		t.Error("the open list keeps the reload button of the analysis")
	}
	kittest.Click(t, w, BackID)
	w.TestRender(nil)
	if p.list != nil || p.Header(w) != nil {
		t.Fatal("back does not return to the analysis")
	}
}

func TestPlaceOpensTheFinding(t *testing.T) {
	p, w, _ := shown(t, &fake{logs: history()})
	p.Place(w, kit.Place{Page: "analytics", Key: "unusual_server"})
	w.TestRender(nil)
	if !kittest.Shown(w, "host_2") {
		t.Fatal("the finding is not open")
	}
}

func TestListsKeys(t *testing.T) {
	p, w, _ := shown(t, &fake{logs: history()})
	i := slices.IndexFunc(p.data.sections[secUserKeys].Entries, func(e stats.Entry) bool { return e.Label == "ssh-dss" })
	reach(t, w, RowID(secUserKeys, i))
	l, ok := p.list.(*sublist[client.PublicKey])
	if !ok {
		t.Fatalf("list %T", p.list)
	}
	kittest.Pump(t, w, func() bool { return len(l.list.Table().Items()) > 0 })
	if items := l.list.Table().Items(); len(items) != 1 || items[0].Comment != "museum" {
		t.Fatalf("ssh-dss keys %+v", items)
	}
	has(t, w, "ssh-dss: keys")
}

func TestActivityFollowsTheChoices(t *testing.T) {
	p, w, _ := shown(t, &fake{logs: history()})
	span := func(from, to string) {
		t.Helper()
		f, last := p.span(today)
		if f.Format(dateLayout) != from || last.Format(dateLayout) != to {
			t.Errorf("period %s to %s, want %s to %s", f.Format(dateLayout), last.Format(dateLayout), from, to)
		}
	}
	span("2026-01-01", "2026-12-26")
	reach(t, w, stage.SegmentID(PeriodID, periodMonth))
	span("2026-11-01", "2026-11-30")
	has(t, w, "1 operation")
	reach(t, w, stage.SegmentID(PeriodID, period30))
	span("2026-11-27", "2026-12-26")
	has(t, w, "2 operations")

	reach(t, w, stage.SegmentID(KindID, kindFailed))
	has(t, w, "1 operation")
	reach(t, w, stage.SegmentID(KindID, kindAll))

	// a row chooses its account, again all of them
	reach(t, w, "per_1")
	has(t, w, "1 operation", "root@web, ")
	reach(t, w, "per_1")
	if p.account != 0 {
		t.Error("the account stays chosen")
	}
	// the picker's first option is all accounts, then by address
	w.ScrollToView(kittest.ID(t, w, AccountID))
	w.TestRender(nil)
	kittest.Pick(t, w, AccountID, 1)
	if p.account != 2 {
		t.Errorf("account %d, want 2", p.account)
	}

	// one's own is chosen with two presses, whichever is earlier
	day := func(m time.Month, d int) string { return stage.DayID(time.Date(2026, m, d, 0, 0, 0, 0, time.Local)) }
	custom := stage.SegmentID(PeriodID, periodCustom)
	reach(t, w, custom)
	if p.period != period30 {
		t.Error("opening the calendar changes the period")
	}
	kittest.Click(t, w, day(12, 10))
	w.TestRender(nil)
	kittest.Click(t, w, day(12, 1))
	w.TestRender(nil)
	span("2026-12-01", "2026-12-10")
	has(t, w, "Nothing happened in this period", "2026-12-26")
	reach(t, w, LastID)
	span("2026-11-27", "2026-12-26")
	reach(t, w, custom)
	kittest.Click(t, w, stage.QuickID(4))
	span("2025-01-01", "2025-12-31")
}

func TestNothingEverDone(t *testing.T) {
	_, w, _ := shown(t, &fake{})
	has(t, w, "No activity yet")
	if kittest.Shown(w, stage.SegmentID(PeriodID, period30)) {
		t.Error("periods are offered without anything to show")
	}
	reach(t, w, FirstDeployID)
	if kit.Covered(w) == nil {
		t.Error("the deploy did not open")
	}
}

func TestCalendarFits(t *testing.T) {
	for width, want := range map[float32]int{2400: 70, 1500: 53, 980: 53, 624: 53, 400: 36} {
		weeks, pitch := weeksFor(width)
		if weeks != want || calLabels+float32(weeks)*pitch > width+.1 || width > 600 && calLabels+float32(weeks)*pitch < width-.1 {
			t.Errorf("%g: %d weeks of %g, want %d", width, weeks, pitch, want)
		}
	}
	for _, c := range [][3]int{{0, 9, 0}, {1, 1, 1}, {3, 4, 3}, {1, 40, 1}, {40, 40, 4}} {
		if got := level(c[0], c[1]); got != c[2] {
			t.Errorf("level(%d, %d) = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// AuditList is a part of the audit log, oldest first unless paged.
type AuditList struct {
	km    *Keymaster
	what  string
	fetch func() []client.AuditLog
}

// Audit is the audit log since the last [Keymaster.Given], oldest first.
func (km *Keymaster) Audit() *AuditList { return km.auditSince(km.mark) }

func (km *Keymaster) auditSince(m Mark) *AuditList {
	return &AuditList{km, "the audit log", func() []client.AuditLog {
		km.t.Helper()
		logs, err := km.call().ListAuditLogs(0, 0)
		if err != nil {
			km.fatalf("read the audit log:\n%s", describeError(err))
		}
		slices.Reverse(logs)
		return slices.DeleteFunc(logs, func(l client.AuditLog) bool { return l.Id <= m.audit })
	}}
}

// Since is the audit log since m.
func (l *AuditList) Since(m Mark) *AuditList { return l.km.auditSince(m) }

// All is the whole audit log, setup included.
func (l *AuditList) All() *AuditList { return l.km.auditSince(Mark{}) }

// AuditPage is a page of the audit log as the client pages it: newest
// first, below the entry after.
func (km *Keymaster) AuditPage(after client.AuditLogId, limit int) *AuditList {
	return &AuditList{km, fmt.Sprintf("audit page below %d, limit %d", after, limit), func() []client.AuditLog {
		km.t.Helper()
		logs, err := km.call().ListAuditLogs(after, limit)
		if err != nil {
			km.fatalf("read the audit log:\n%s", describeError(err))
		}
		return logs
	}}
}

// Entries are the raw entries, for what the matchers do not cover.
func (l *AuditList) Entries() []client.AuditLog { return l.fetch() }

// EntrySpec describes an audit entry: its action and some or all of its
// details.
type EntrySpec struct {
	action  string
	details []detailSpec
	exact   bool
}

type detailSpec struct {
	key   string
	value any
}

// Entry describes an audit entry of action, whatever its details.
func Entry(action string) EntrySpec { return EntrySpec{action: action} }

// With adds details the entry has, as key, value pairs. Values are strings,
// ints, bools, times, keys and accounts (their ids), [Ids], [Redacted],
// [AnyValue] or [Containing].
func (e EntrySpec) With(keyValues ...any) EntrySpec {
	if len(keyValues)%2 != 0 {
		panic("clienttest: With takes key, value pairs")
	}
	e.details = slices.Clone(e.details)
	for i := 0; i < len(keyValues); i += 2 {
		e.details = append(e.details, detailSpec{keyValues[i].(string), keyValues[i+1]})
	}
	return e
}

// Exactly is [EntrySpec.With] for all of the entry's details, in order.
func (e EntrySpec) Exactly(keyValues ...any) EntrySpec {
	e = e.With(keyValues...)
	e.exact = true
	return e
}

// Ids are the ids of keys, accounts or rules as the audit log lists them, in
// any order.
func Ids(specs ...any) idsValue { return idsValue(specs) }

// Former is the id spec had before it was created again or merged away: a
// key, account or rule spec renders its current id, or its last one if it
// is gone.
func Former(spec Fact) formerValue { return formerValue{spec} }

type formerValue struct{ spec Fact }

func (f formerValue) String() string { return fmt.Sprintf("former %v", f.spec) }

type idsValue []any

// Redacted is a redacted connector secret with these fields.
func Redacted(fields ...string) redactedValue { return redactedValue(fields) }

type redactedValue []string

// AnyValue matches any value of a detail that is present.
var AnyValue = anyValue{}

type anyValue struct{}

// detailMatches renders a detail value as the client would write it, and whether
// got matches it.
func (km *Keymaster) detailMatches(want any, got string) (string, bool) {
	km.t.Helper()
	switch w := want.(type) {
	case anyValue:
		return "*", true
	case Containing:
		return fmt.Sprintf("*%s*", string(w)), strings.Contains(got, string(w))
	case redactedValue:
		fields := make([]string, len(w))
		for i, field := range w {
			fields[i] = field + ":<redacted>"
		}
		gotFields := strings.Split(got, ",")
		if got == "" {
			gotFields = nil
		}
		return strings.Join(fields, ","), setDiff(fields, gotFields) == ""
	case idsValue:
		ids := make([]string, len(w))
		for i, spec := range w {
			ids[i] = km.detailText(spec)
		}
		var gotIds []string
		if got != "" {
			gotIds = strings.Split(got, ", ")
		}
		return strings.Join(ids, ", "), setDiff(ids, gotIds) == ""
	}
	text := km.detailText(want)
	return text, text == got
}

// detailText renders a single detail value.
func (km *Keymaster) detailText(value any) string {
	km.t.Helper()
	switch v := value.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case bool:
		return strconv.FormatBool(v)
	case time.Time:
		return formatTime(v)
	case KeySpec:
		return strconv.Itoa(int(km.keyIdOrMissing(v)))
	case AccountSpec:
		return strconv.Itoa(int(km.accountIdOrMissing(v)))
	case RuleSpec:
		return strconv.Itoa(int(km.ruleIdOrMissing(v)))
	case formerValue:
		return km.formerText(v.spec)
	}
	panic(fmt.Sprintf("clienttest: cannot render %T as an audit detail", value))
}

func (km *Keymaster) entryMatches(e EntrySpec, got client.AuditLog) bool {
	km.t.Helper()
	if e.action != got.Action {
		return false
	}
	if e.exact && len(e.details) != len(got.Details) {
		return false
	}
	for i, want := range e.details {
		index := slices.IndexFunc(got.Details, func(d client.AuditLogDetail) bool { return d.Key == want.key })
		if index < 0 || (e.exact && index != i) {
			return false
		}
		if _, ok := km.detailMatches(want.value, got.Details[index].Value); !ok {
			return false
		}
	}
	return true
}

func (km *Keymaster) describeEntrySpec(e EntrySpec) string {
	parts := []string{e.action}
	for _, d := range e.details {
		text, _ := km.detailMatches(d.value, "")
		if spec, ok := d.value.(fmt.Stringer); ok {
			text += "(" + spec.String() + ")"
		}
		parts = append(parts, fmt.Sprintf("%s=%q", d.key, text))
	}
	if !e.exact && len(e.details) > 0 {
		parts = append(parts, "…")
	}
	return strings.Join(parts, " ")
}

// describeEntry renders an entry with the aliases of the ids it names.
func (km *Keymaster) describeEntry(entry client.AuditLog) string {
	parts := []string{entry.Action}
	for _, d := range entry.Details {
		value := d.Value
		if id, err := strconv.Atoi(d.Value); err == nil {
			switch {
			case d.Key == "accountId" || (d.Key == "id" && strings.HasPrefix(entry.Action, "account.")):
				value += "(" + km.accountName(client.AccountId(id)) + ")"
			case d.Key == "publicKeyId" || (d.Key == "id" && strings.HasPrefix(entry.Action, "public_key.")):
				value += "(" + km.keyName(client.PublicKeyId(id)) + ")"
			case d.Key == "ruleId" || (d.Key == "id" && strings.HasPrefix(entry.Action, "rule.")):
				value += "(" + km.ruleName(client.RuleId(id)) + ")"
			}
		}
		parts = append(parts, fmt.Sprintf("%s=%q", d.Key, value))
	}
	return strings.Join(parts, " ")
}

func (l *AuditList) described(entries []client.AuditLog) []string {
	described := make([]string, len(entries))
	for i, entry := range entries {
		described[i] = l.km.describeEntry(entry)
	}
	return described
}

// ShouldBe checks the entries are exactly these, in order.
func (l *AuditList) ShouldBe(entries ...EntrySpec) {
	l.km.t.Helper()
	got := l.fetch()
	ok := len(got) == len(entries)
	for i := 0; ok && i < len(entries); i++ {
		ok = l.km.entryMatches(entries[i], got[i])
	}
	if !ok {
		want := make([]string, len(entries))
		for i, e := range entries {
			want[i] = l.km.describeEntrySpec(e)
		}
		l.km.errorf("%s differs:\nwant:\n  %s\ngot:\n  %s", l.what, strings.Join(want, "\n  "), strings.Join(l.described(got), "\n  "))
	}
}

// ShouldContain checks the entries include these, in this order, with
// others in between. Entries written concurrently, as by bulk deploys, need
// one call each.
func (l *AuditList) ShouldContain(entries ...EntrySpec) {
	l.km.t.Helper()
	got := l.fetch()
	next := 0
	for _, entry := range got {
		if next < len(entries) && l.km.entryMatches(entries[next], entry) {
			next++
		}
	}
	if next < len(entries) {
		l.km.errorf("%s lacks %s (after %d matched in order):\n  %s", l.what, l.km.describeEntrySpec(entries[next]), next, strings.Join(l.described(got), "\n  "))
	}
}

// ShouldNotContain checks no entry matches any of entries.
func (l *AuditList) ShouldNotContain(entries ...EntrySpec) {
	l.km.t.Helper()
	for _, entry := range l.fetch() {
		for _, e := range entries {
			if l.km.entryMatches(e, entry) {
				l.km.errorf("%s has %s", l.what, l.km.describeEntry(entry))
			}
		}
	}
}

// ShouldBeEmpty checks there are no entries.
func (l *AuditList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// ShouldEqual checks both lists hold the same entries: ids, actions and
// details, as after restoring an audit log.
func (l *AuditList) ShouldEqual(other *AuditList) {
	l.km.t.Helper()
	render := func(entries []client.AuditLog) []string {
		rendered := make([]string, len(entries))
		for i, e := range entries {
			rendered[i] = fmt.Sprintf("%d %s %s", e.Id, e.Action, e.Details.String())
		}
		return rendered
	}
	if diff := sequenceDiff(render(other.fetch()), render(l.fetch())); diff != "" {
		l.km.errorf("%s differs from the other:\n%s", l.what, diff)
	}
}

// checkAuditInvariants checks every entry names its origin and keeps
// secrets out.
func (km *Keymaster) checkAuditInvariants() {
	logs, err := km.call().ListAuditLogs(0, 0)
	if err != nil {
		km.errorf("read the audit log:\n%s", describeError(err))
		return
	}
	secrets := []string{km.scene.world.Id()}
	for _, entry := range logs {
		if entry.Metadata.Referer != Referer || entry.Metadata.Hostuser == "" || entry.Metadata.Hostname == "" {
			km.errorf("audit entry %d does not name its origin: %+v", entry.Id, entry.Metadata)
		}
		for _, detail := range entry.Details {
			for _, secret := range secrets {
				if strings.Contains(detail.Value, secret) {
					km.errorf("audit entry %s leaks a secret in %s", km.describeEntry(entry), detail.Key)
				}
			}
		}
	}
}

// formerText renders the id spec had before its current one.
func (km *Keymaster) formerText(spec Fact) string {
	km.t.Helper()
	var name string
	switch s := spec.(type) {
	case KeySpec:
		km.lookupKey(s)
		name = "key " + s.alias
	case AccountSpec:
		km.lookupAccount(s)
		name = "account " + s.alias
	case RuleSpec:
		km.lookupRule(s)
		name = "rule " + s.name()
	default:
		km.fatalf("%T has no id", spec)
	}
	if id, ok := km.pastId(name); ok {
		return strconv.Itoa(id)
	}
	return km.detailText(spec)
}

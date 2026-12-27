// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file turns an audit log entry into what the page shows, with its name,
// outcome and links.

package auditlog

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// record is an entry as the page shows it.
type record struct {
	entry client.AuditLog
	// subject is what it was about, details everything in one line
	subject, details string
	sections         auditdisplay.Sections
	// account and key are the IDs the entry surely means, "" if unsure
	account, key string
}

// formatter resolves names and links with the current accounts and keys.
type formatter struct {
	names    auditdisplay.Formatter
	accounts map[string][2]string
	keys     map[string]string
}

func newFormatter(accounts []client.Account, keys []client.PublicKey) formatter {
	f := formatter{names: auditdisplay.New(accounts, keys), accounts: map[string][2]string{}, keys: map[string]string{}}
	for _, a := range accounts {
		f.accounts[strconv.Itoa(int(a.Id))] = [2]string{
			a.Username + "@" + net.JoinHostPort(a.Host, strconv.Itoa(a.Port)),
			fmt.Sprintf("%s@%s:%d", a.Username, a.Host, a.Port),
		}
	}
	for _, k := range keys {
		f.keys[strconv.Itoa(int(k.Id))] = k.Comment
	}
	return f
}

func (f formatter) record(l client.AuditLog) record {
	s := f.names.Sections(l)
	d := fields(l)
	r := record{entry: l, sections: s, details: s.Summary(), account: f.linkAccount(l.Action, d), key: f.linkKey(l.Action, d)}
	r.subject = subject(d, r.details)
	return r
}

// fields are the details of l by key.
func fields(l client.AuditLog) map[string]string {
	out := make(map[string]string, len(l.Details))
	for _, d := range l.Details {
		out[d.Key] = d.Value
	}
	return out
}

// connection is the address the entry recorded, "" without one.
func connection(d map[string]string) string {
	if c := d["connection"]; c != "" {
		return c
	}
	if d["username"] == "" || d["host"] == "" {
		return ""
	}
	if d["port"] == "" {
		return d["username"] + "@" + d["host"]
	}
	return d["username"] + "@" + net.JoinHostPort(d["host"], d["port"])
}

// linkAccount is the ID of the one account the entry is about, "" if it has
// none, several, or the ID now has another address than recorded.
func (f formatter) linkAccount(action string, d map[string]string) string {
	id := d["accountId"]
	if id == "" && strings.HasPrefix(action, "account.") {
		id = d["id"]
	}
	now, ok := f.accounts[id]
	if !ok {
		return ""
	}
	if then := connection(d); then != "" && then != now[0] && then != now[1] {
		return ""
	}
	return id
}

// linkKey is [formatter.linkAccount] for keys, checked by the comment.
func (f formatter) linkKey(action string, d map[string]string) string {
	id := d["publicKeyId"]
	if id == "" && strings.HasPrefix(action, "public_key.") {
		id = d["id"]
	}
	comment, ok := f.keys[id]
	if !ok || d["comment"] != "" && d["comment"] != comment {
		return ""
	}
	return id
}

// subject is the short name of what an entry was about, or else summary.
func subject(d map[string]string, summary string) string {
	switch {
	case connection(d) != "":
		// the default port says nothing
		return strings.TrimSuffix(connection(d), ":22")
	case strings.Contains(d["accountIds"], ","):
		return i18n.T("gui.flow.accounts_many", strings.Count(d["accountIds"], ",")+1)
	case d["comment"] != "":
		return d["comment"]
	case d["tag"] != "":
		return d["tag"]
	case d["from"] != "" && d["to"] != "":
		return d["from"] + " → " + d["to"]
	}
	return summary
}

// actionName names what happened.
func actionName(l client.AuditLog) string {
	code, requested := strings.CutSuffix(l.Action, ".requested")
	name := i18n.TAuditAction(code)
	if code == "account.set_active" {
		switch fields(l)["active"] {
		case "true":
			name = i18n.T("gui.auditlog.activated")
		case "false":
			name = i18n.T("gui.auditlog.deactivated")
		}
	}
	if requested {
		return i18n.T("gui.auditlog.requested", name)
	}
	return name
}

// outcome is how the action of l ended; a dash if the log does not tell.
func outcome(l client.AuditLog) (string, kit.Tone) {
	switch result := fields(l)["result"]; result {
	case "success":
		return i18n.T("gui.auditlog.result_success"), kit.ToneGood
	case "error", "failed":
		return i18n.T("gui.auditlog.result_failed"), kit.ToneBad
	case "partial":
		return i18n.T("gui.auditlog.result_partial"), kit.ToneWarn
	case "":
		return "–", kit.ToneMuted
	default:
		return result, kit.ToneMuted
	}
}

// when is t as short as it can be: without the year if it is this one.
func when(t time.Time) string {
	t = t.Local()
	if t.Year() == time.Now().Year() {
		return t.Format(i18n.T("gui.auditlog.time_short"))
	}
	return t.Format(i18n.T("gui.auditlog.time_long"))
}

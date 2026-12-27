// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Formatter holds current display names without retaining account credentials.
type Formatter struct {
	accounts map[string]accountDisplay
	keyNames map[string]string
}

type accountDisplay struct {
	connection       string
	legacyConnection string
	description      string
}

// New builds a formatter from the current account and key lists.
func New(accounts []client.Account, keys []client.PublicKey) Formatter {
	f := Formatter{
		accounts: make(map[string]accountDisplay, len(accounts)),
		keyNames: make(map[string]string, len(keys)),
	}
	for _, account := range accounts {
		f.accounts[strconv.Itoa(int(account.Id))] = accountDisplay{
			connection:       account.Username + "@" + net.JoinHostPort(account.Host, strconv.Itoa(account.Port)),
			legacyConnection: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port),
			description:      strings.TrimSpace(account.Description),
		}
	}
	for _, key := range keys {
		name := key.Comment
		if name == "" {
			name = key.Algorithm
		}
		if name != "" {
			f.keyNames[strconv.Itoa(int(key.Id))] = name
		}
	}
	return f
}

// Sections are the details of an entry with names resolved, in three
// groups: what it was about, how it ended, and the rest.
type Sections struct {
	Subject, Outcome, Other []client.AuditLogDetail
}

// String joins the sections into one line, e.g. for a table column.
func (s Sections) String() string {
	parts := make([]string, 0, len(s.Subject)+len(s.Outcome)+len(s.Other))
	for _, group := range [][]client.AuditLogDetail{s.Subject, s.Outcome, s.Other} {
		for _, d := range group {
			parts = append(parts, d.String())
		}
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// Details formats an entry for a single-line table, see [Sections.Summary],
// preferring recorded names and identifying names resolved from the current
// account and key lists.
func (f Formatter) Details(entry client.AuditLog) string { return f.Sections(entry).Summary() }

// Sections groups the details of an entry like [Formatter.Details].
func (f Formatter) Sections(entry client.AuditLog) Sections {
	fields := make(map[string]string, len(entry.Details))
	for _, detail := range entry.Details {
		fields[detail.Key] = detail.Value
	}
	accountSnapshot := fields["connection"]
	if accountSnapshot == "" && fields["username"] != "" && fields["host"] != "" {
		host := fields["host"]
		if fields["port"] != "" {
			host = net.JoinHostPort(host, fields["port"])
		}
		accountSnapshot = fields["username"] + "@" + host
	}

	resolveKeys := func(value string) string {
		ids := strings.Split(value, ",")
		for i, id := range ids {
			id = strings.TrimSpace(id)
			if name, ok := f.keyNames[id]; ok {
				ids[i] = fmt.Sprintf("%s (#%s, %s)", name, id, i18n.T("auditlog.current"))
			} else {
				ids[i] = id
			}
		}
		return strings.Join(ids, ", ")
	}

	isAccountID := func(key string) bool {
		return key == "accountId" || key == "accountIds" ||
			((key == "id" || key == "ids") && strings.HasPrefix(entry.Action, "account."))
	}
	var snapshotUsed, descriptionUsed, connectionNeeded bool
	resolveAccounts := func(value string) string {
		ids := strings.Split(value, ",")
		for i, id := range ids {
			id = strings.TrimSpace(id)
			account, found := f.accounts[id]
			if len(ids) == 1 && accountSnapshot != "" {
				snapshotUsed = true
				if description := strings.TrimSpace(fields["description"]); description != "" {
					ids[i] = description
					descriptionUsed = true
				} else if _, recorded := fields["description"]; !recorded && found &&
					(accountSnapshot == account.connection || accountSnapshot == account.legacyConnection) && account.description != "" {
					ids[i] = fmt.Sprintf("%s (%s)", account.description, i18n.T("auditlog.current"))
				} else {
					ids[i] = accountSnapshot
				}
				connectionNeeded = connectionNeeded || ids[i] != accountSnapshot
			} else if found {
				name := account.description
				if name == "" {
					name = account.connection
				}
				ids[i] = fmt.Sprintf("%s (%s)", name, i18n.T("auditlog.current"))
			} else {
				ids[i] = id
			}
		}
		return strings.Join(ids, ", ")
	}

	// Resolve references before processing other fields, regardless of their
	// order in the stored entry.
	resolvedAccounts := make(map[int]string)
	for i, detail := range entry.Details {
		if isAccountID(detail.Key) {
			resolvedAccounts[i] = resolveAccounts(detail.Value)
		}
	}

	var primary, outcome, other, bulky []client.AuditLogDetail
	for i, detail := range entry.Details {
		switch {
		case isAccountID(detail.Key):
			detail.Value = resolvedAccounts[i]
			if detail.Key == "accountIds" || detail.Key == "ids" {
				detail.Key = "accounts"
			} else {
				detail.Key = "account"
			}
			primary = append(primary, detail)
		case detail.Key == "publicKeyId" || detail.Key == "importedKeys" ||
			((detail.Key == "id" || detail.Key == "ids") && strings.HasPrefix(entry.Action, "public_key.")):
			if detail.Key == "id" && fields["comment"] != "" {
				detail.Value = fmt.Sprintf("%s (#%s)", fields["comment"], detail.Value)
			} else {
				detail.Value = resolveKeys(detail.Value)
			}
			primary = append(primary, detail)
		case detail.Key == "result" || detail.Key == "error" || detail.Key == "keyCount":
			outcome = append(outcome, detail)
		case snapshotUsed && (detail.Key == "connection" || detail.Key == "username" || detail.Key == "host" || detail.Key == "port"):
			continue
		case descriptionUsed && detail.Key == "description":
			continue
		case detail.Key == "data":
			bulky = append(bulky, detail)
		default:
			other = append(other, detail)
		}
	}
	if connectionNeeded {
		other = append([]client.AuditLogDetail{{"connection", accountSnapshot}}, other...)
	}
	return Sections{primary, outcome, append(other, bulky...)}
}

// summaryLeftOut are details too bulky or too technical for one line; the
// entry popup still shows them.
var summaryLeftOut = map[string]bool{"data": true, "connectorSecret": true}

// Summary is a short line for tables: the subject's names (with the
// connection next to them), the outcome, then the other details as label
// and value, a " · " apart. Empty values and bulky ones are left out, and
// so are the "(current)" marks; the entry popup shows everything.
func (s Sections) Summary() string {
	var parts []string
	add := func(p string) {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			parts = append(parts, p)
		}
	}
	current := i18n.T("auditlog.current")
	uncurrent := strings.NewReplacer(" ("+current+")", "", ", "+current+")", ")")
	for _, d := range s.Subject {
		add(uncurrent.Replace(d.Value))
	}
	for _, d := range s.Other {
		if d.Key == "connection" {
			add(d.Value)
		}
	}
	for _, d := range s.Outcome {
		if d.Key == "result" || d.Key == "error" {
			add(d.Value)
		} else {
			add(labeled(d))
		}
	}
	for _, d := range s.Other {
		if d.Key != "connection" && !summaryLeftOut[d.Key] {
			add(labeled(d))
		}
	}
	return strings.Join(parts, " · ")
}

// labeled is "label value" for a detail: the label translated where the
// locale has one, booleans as yes or no, times in local time to the
// minute; "" for an empty value.
func labeled(d client.AuditLogDetail) string {
	value := strings.TrimSpace(d.Value)
	switch value {
	case "":
		return ""
	case "true":
		value = i18n.T("auditlog.yes")
	case "false":
		value = i18n.T("auditlog.no")
	default:
		if t, err := time.Parse(time.RFC3339, value); err == nil {
			value = t.Local().Format("2006-01-02 15:04")
		}
	}
	return detailLabel(d.Key) + " " + value
}

// detailLabel is the key of a detail, translated where the locale has it.
func detailLabel(key string) string {
	if id := "auditlog.detail." + key; i18n.T(id) != id {
		return i18n.T(id)
	}
	return key
}

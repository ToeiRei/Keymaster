// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditdisplay

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Outcome is how an audited action ended.
type Outcome int

const (
	// Succeeded is a completed action, also one without a recorded result.
	Succeeded Outcome = iota
	// Requested is the start of an operation; its outcome is a later entry.
	Requested
	// Partial is an operation that completed only in part.
	Partial
	// Failed is an operation that ended with an error.
	Failed
)

// Mark is a one-cell sign for o.
func (o Outcome) Mark() string {
	switch o {
	case Requested:
		return "→"
	case Partial:
		return "!"
	case Failed:
		return "✗"
	default:
		return "✓"
	}
}

// Summary is an entry reduced to table columns.
type Summary struct {
	// Target is what the action was about: an account, a key, a link.
	Target  string
	Outcome Outcome
	// Note is a short addition to the outcome: a count, the first error line.
	Note string
}

// Result is the outcome mark followed by the note.
func (s Summary) Result() string {
	if s.Note == "" {
		return s.Outcome.Mark()
	}
	return s.Outcome.Mark() + " " + s.Note
}

// Summarize reduces an entry to a target, an outcome and a short note,
// preferring recorded names over the current account and key lists.
func (f Formatter) Summarize(entry client.AuditLog) Summary {
	fields := make(map[string]string, len(entry.Details))
	for _, detail := range entry.Details {
		fields[detail.Key] = detail.Value
	}
	return Summary{f.target(entry.Action, fields), outcome(entry.Action, fields), note(entry.Action, fields)}
}

func (f Formatter) target(action string, fields map[string]string) string {
	accountIDs, keyIDs := fields["accountId"], fields["publicKeyId"]
	switch {
	case strings.HasPrefix(action, "account."):
		accountIDs = first(fields, "accountIds", "accountId", "ids", "id")
	case strings.HasPrefix(action, "public_key."):
		keyIDs = first(fields, "ids", "id")
	case accountIDs == "":
		accountIDs = fields["accountIds"]
	}
	var parts []string
	if keyIDs != "" {
		parts = append(parts, f.keyName(keyIDs, fields))
	}
	if accountIDs != "" {
		parts = append(parts, f.accountName(accountIDs, fields))
	}
	return strings.Join(parts, " → ")
}

// first is the value of the first of keys that is present.
func first(fields map[string]string, keys ...string) string {
	for _, k := range keys {
		if v, ok := fields[k]; ok {
			return v
		}
	}
	return ""
}

func split(ids string) []string {
	parts := strings.Split(ids, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (f Formatter) accountName(ids string, fields map[string]string) string {
	list := split(ids)
	if len(list) > 1 {
		return fmt.Sprintf(i18n.T("auditlog.n_accounts"), len(list))
	}
	id := list[0]
	if description := strings.TrimSpace(fields["description"]); description != "" {
		return description
	}
	snapshot := fields["connection"]
	if snapshot == "" && fields["username"] != "" && fields["host"] != "" {
		host := fields["host"]
		if fields["port"] != "" {
			host = net.JoinHostPort(host, fields["port"])
		}
		snapshot = fields["username"] + "@" + host
	}
	account, found := f.accounts[id]
	switch {
	case snapshot != "":
		_, recorded := fields["description"]
		if !recorded && found && account.description != "" &&
			(snapshot == account.connection || snapshot == account.legacyConnection) {
			return account.description
		}
		return snapshot
	case found && account.description != "":
		return account.description
	case found:
		return account.connection
	}
	return "#" + id
}

func (f Formatter) keyName(ids string, fields map[string]string) string {
	list := split(ids)
	if len(list) > 1 {
		return fmt.Sprintf(i18n.T("auditlog.n_keys"), len(list))
	}
	if name := first(fields, "comment", "algorithm"); name != "" {
		return name
	}
	if name, ok := f.keyNames[list[0]]; ok {
		return name
	}
	return "#" + list[0]
}

func outcome(action string, fields map[string]string) Outcome {
	switch fields["result"] {
	case "error", "failed":
		return Failed
	case "partial":
		return Partial
	}
	if strings.HasSuffix(action, ".requested") {
		return Requested
	}
	return Succeeded
}

func note(action string, fields map[string]string) string {
	if msg := fields["error"]; msg != "" {
		msg, _, _ = strings.Cut(strings.TrimSpace(msg), "\n")
		return msg
	}
	if n := fields["keyCount"]; n != "" {
		if count, err := strconv.Atoi(n); err == nil {
			return keyCount(count)
		}
	}
	if ids := fields["importedKeys"]; action == "account.onboard" {
		n := 0
		if ids != "" {
			n = len(split(ids))
		}
		return keyCount(n)
	}
	if active, ok := fields["active"]; ok {
		if active == "true" {
			return i18n.T("auditlog.note_activated")
		}
		return i18n.T("auditlog.note_deactivated")
	}
	if fields["force"] == "true" {
		return i18n.T("auditlog.note_forced")
	}
	return ""
}

func keyCount(n int) string {
	if n == 1 {
		return i18n.T("auditlog.one_key")
	}
	return fmt.Sprintf(i18n.T("auditlog.n_keys"), n)
}

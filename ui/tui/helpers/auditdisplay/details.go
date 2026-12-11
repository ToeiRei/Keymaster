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

// Details formats an entry for a single-line table, preferring recorded names
// and identifying names resolved from the current account and key lists.
func (f Formatter) Details(entry client.AuditLog) string {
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

	var primary, outcome, other, bulky []string
	for i, detail := range entry.Details {
		switch {
		case isAccountID(detail.Key):
			detail.Value = resolvedAccounts[i]
			if detail.Key == "accountIds" || detail.Key == "ids" {
				detail.Key = "accounts"
			} else {
				detail.Key = "account"
			}
			primary = append(primary, detail.String())
		case detail.Key == "publicKeyId" || detail.Key == "importedKeys" ||
			((detail.Key == "id" || detail.Key == "ids") && strings.HasPrefix(entry.Action, "public_key.")):
			if detail.Key == "id" && fields["comment"] != "" {
				detail.Value = fmt.Sprintf("%s (#%s)", fields["comment"], detail.Value)
			} else {
				detail.Value = resolveKeys(detail.Value)
			}
			primary = append(primary, detail.String())
		case detail.Key == "result" || detail.Key == "error" || detail.Key == "keyCount":
			outcome = append(outcome, detail.String())
		case snapshotUsed && (detail.Key == "connection" || detail.Key == "username" || detail.Key == "host" || detail.Key == "port"):
			continue
		case descriptionUsed && detail.Key == "description":
			continue
		case detail.Key == "data":
			bulky = append(bulky, detail.String())
		default:
			other = append(other, detail.String())
		}
	}
	if connectionNeeded {
		connection := client.AuditLogDetail{Key: "connection", Value: accountSnapshot}
		other = append([]string{connection.String()}, other...)
	}
	parts := append(primary, outcome...)
	parts = append(parts, other...)
	parts = append(parts, bulky...)
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
)

// accountChanges holds the account fields an update changes; nil fields and an
// empty Secret stay as they are.
type accountChanges struct {
	Username    *string
	Host        *string
	Port        *int
	Description *string
	Secret      map[string]string
}

func statusName(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

// listAccounts prints all accounts, optionally filtered by status ("active" or
// "inactive"), a username/host/description search and tags (accounts with all
// of them).
func listAccounts(ctx context.Context, c client.Client, out io.Writer, statusFilter, searchTerm string, tags ...string) error {
	statusFilter = strings.ToLower(statusFilter)
	if statusFilter != "" && statusFilter != "active" && statusFilter != "inactive" {
		return fmt.Errorf("invalid status %q (use active or inactive)", statusFilter)
	}

	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return fmt.Errorf("failed to list accounts: %w", err)
	}

	search := strings.ToLower(searchTerm)
	var shown []client.Account
	for _, acc := range accounts {
		if statusFilter != "" && statusName(acc.IsActive) != statusFilter {
			continue
		}
		if !client.HasTags(acc.Tags, tags) {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(acc.Username), search) &&
			!strings.Contains(strings.ToLower(acc.Host), search) &&
			!strings.Contains(strings.ToLower(acc.Description), search) {
			continue
		}
		shown = append(shown, acc)
	}

	if len(shown) == 0 {
		_, _ = fmt.Fprintln(out, "No accounts found.")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tUSERNAME\tHOSTNAME\tPORT\tDESCRIPTION\tCONNECTOR\tSTATUS\tTAGS\tSERVER")
	for _, acc := range shown {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\n",
			acc.Id, acc.Username, acc.Host, acc.Port, acc.Description, acc.Connector, statusName(acc.IsActive), formatTags(acc.Tags), acc.UnusualServer)
	}
	return w.Flush()
}

// listServers prints the server software of the hosts with the accounts
// that run it.
func listServers(ctx context.Context, c client.Client, out io.Writer) error {
	servers, err := c.ListServers(ctx)
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		_, _ = fmt.Fprintln(out, "No accounts found.")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "SERVER\tVERSION\tACCOUNTS\tIDS")
	for _, s := range servers {
		name := s.Name
		if name == "" {
			name = "unknown"
		}
		ids := make([]string, len(s.Accounts))
		for i, id := range s.Accounts {
			ids[i] = strconv.Itoa(int(id))
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", name, s.Version, len(s.Accounts), strings.Join(ids, ","))
	}
	return w.Flush()
}

// listHealth prints the findings, most serious first, then by account.
func listHealth(ctx context.Context, c client.Client, out io.Writer) error {
	health, err := c.ListAccountHealth(ctx)
	if err != nil {
		return err
	}
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return err
	}
	names := make(map[client.AccountId]string, len(accounts))
	for _, a := range accounts {
		names[a.Id] = a.Address()
	}
	type row struct {
		id      client.AccountId
		finding client.Finding
	}
	var rows []row
	for _, h := range health {
		for _, f := range h.Findings {
			rows = append(rows, row{h.Account, f})
		}
	}
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(out, "No findings.")
		return nil
	}
	rank := func(code string) int {
		if i := slices.Index(client.FindingCodes, code); i >= 0 {
			return i
		}
		return len(client.FindingCodes)
	}
	slices.SortStableFunc(rows, func(a, b row) int { return rank(a.finding.Code) - rank(b.finding.Code) })
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tACCOUNT\tFINDING\tDETAIL")
	for _, r := range rows {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", r.id, names[r.id], r.finding.Code, r.finding.Detail)
	}
	return w.Flush()
}

// findAccount resolves an account by numeric ID, host, user@host or
// user@host:port.
func findAccount(ctx context.Context, c client.Client, identifier string) (client.Account, error) {
	if id, err := strconv.Atoi(identifier); err == nil {
		return c.GetAccount(ctx, client.AccountId(id))
	}

	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return client.Account{}, err
	}
	var matches []client.Account
	for _, acc := range accounts {
		withPort := acc.Username + "@" + net.JoinHostPort(acc.Host, strconv.Itoa(acc.Port))
		if strings.EqualFold(acc.Host, identifier) || strings.EqualFold(acc.Username+"@"+acc.Host, identifier) || strings.EqualFold(withPort, identifier) {
			matches = append(matches, acc)
		}
	}
	switch len(matches) {
	case 0:
		return client.Account{}, fmt.Errorf("account not found: %s", identifier)
	case 1:
		return matches[0], nil
	}
	return client.Account{}, fmt.Errorf("%q matches %d accounts, use the ID or user@host:port", identifier, len(matches))
}

// showAccount prints the details of one account and the keys that reach it,
// with the rules that give them.
func showAccount(ctx context.Context, c client.Client, out io.Writer, identifier string) error {
	acc, err := findAccount(ctx, c, identifier)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "ID:           %d\n", acc.Id)
	_, _ = fmt.Fprintf(out, "Username:     %s\n", acc.Username)
	_, _ = fmt.Fprintf(out, "Hostname:     %s\n", acc.Host)
	_, _ = fmt.Fprintf(out, "Port:         %d\n", acc.Port)
	_, _ = fmt.Fprintf(out, "Description:  %s\n", acc.Description)
	_, _ = fmt.Fprintf(out, "Connector:    %s\n", acc.Connector)
	_, _ = fmt.Fprintf(out, "Status:       %s\n", statusName(acc.IsActive))
	_, _ = fmt.Fprintf(out, "Serial:       %d\n", acc.Serial)
	_, _ = fmt.Fprintf(out, "Tags:         %s\n", formatTags(acc.Tags))

	if err := showHostInfo(ctx, c, out, acc.Id); err != nil {
		return err
	}

	access, err := c.ListAccountAccess(ctx, acc.Id)
	if err != nil || len(access) == 0 {
		return err
	}
	_, _ = fmt.Fprintln(out, "\nKeys:")
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "KEY_ID\tALGORITHM\tCOMMENT\tDESCRIPTION\tALL_ACCOUNTS\tEXPIRES\tVIA")
	for _, a := range access {
		key := a.PublicKey
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", key.Id, key.Algorithm, key.Comment, key.Description,
			yesNo(a.AllAccounts), formatExpiry(a.ExpiresAt, "2006-01-02"), accessVia(a.Via))
	}
	return w.Flush()
}

// showHostInfo prints what the account's connector recorded about the target.
func showHostInfo(ctx context.Context, c client.Client, out io.Writer, id client.AccountId) error {
	info, err := c.AccountHostInfo(ctx, id)
	if err != nil || len(info) == 0 {
		return err
	}
	_, _ = fmt.Fprintln(out, "\nHost:")
	return printHostInfo(out, info)
}

// printHostInfo prints host facts as aligned "label: value" lines.
func printHostInfo(out io.Writer, info []client.HostInfo) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, i := range info {
		_, _ = fmt.Fprintf(w, "%s:\t%s\n", i.Label, i.Value)
	}
	return w.Flush()
}

// accessVia renders the rules that give a key to an account.
func accessVia(via []client.AccessSource) string {
	parts := make([]string, len(via))
	for i, v := range via {
		parts[i] = fmt.Sprintf("rule %d", v.Rule)
	}
	return strings.Join(parts, ",")
}

// createAccount stores a new account with its tags; either all of it is
// stored or nothing.
func createAccount(ctx context.Context, c client.Client, out io.Writer, username, host string, port int, description, connectorKey string, secret map[string]string, tags ...string) error {
	var acc client.Account
	err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
		var err error
		if acc, err = c.CreateAccount(ctx, username, host, port, description, connectorKey, secret); err != nil {
			return err
		}
		if len(tags) > 0 {
			return c.SetAccountTags(ctx, acc.Id, tags)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to create account: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Account created successfully with ID: %d\n", acc.Id)
	return nil
}

// updateAccount applies changes to an account, keeping every field and secret
// value that is not part of them.
func updateAccount(ctx context.Context, c client.Client, out io.Writer, id client.AccountId, changes accountChanges) error {
	acc, err := c.GetAccount(ctx, id)
	if err != nil {
		return err
	}

	secret := map[string]string{}
	if acc.ConnectorSecret != nil {
		for _, field := range acc.ConnectorSecret.Fields() {
			secret[field.Key] = field.Value
		}
	}
	maps.Copy(secret, changes.Secret)

	var done []string
	if changes.Username != nil {
		acc.Username = *changes.Username
		done = append(done, "Username updated to: "+acc.Username)
	}
	if changes.Host != nil {
		acc.Host = *changes.Host
		done = append(done, "Hostname updated to: "+acc.Host)
	}
	if changes.Port != nil {
		acc.Port = *changes.Port
		done = append(done, fmt.Sprintf("Port updated to: %d", acc.Port))
	}
	if changes.Description != nil {
		acc.Description = *changes.Description
		done = append(done, "Description updated to: "+acc.Description)
	}
	if len(changes.Secret) > 0 {
		done = append(done, "Connector secret updated")
	}
	if len(done) == 0 {
		_, _ = fmt.Fprintln(out, "No fields to update. Use --username, --hostname, --port, --description or --secret flags.")
		return nil
	}

	if _, err := c.UpdateAccount(ctx, id, acc.Username, acc.Host, acc.Port, acc.Description, acc.Connector, secret); err != nil {
		return fmt.Errorf("failed to update account: %w", err)
	}
	for _, line := range done {
		_, _ = fmt.Fprintln(out, line)
	}
	return nil
}

// setAccountActive enables or disables an account; bulk deploys skip inactive ones.
func setAccountActive(ctx context.Context, c client.Client, out io.Writer, id client.AccountId, active bool) error {
	if _, err := c.SetAccountActive(ctx, id, active); err != nil {
		return err
	}
	if active {
		_, _ = fmt.Fprintf(out, "Account %d enabled\n", id)
	} else {
		_, _ = fmt.Fprintf(out, "Account %d disabled\n", id)
	}
	return nil
}

// keyRule returns the rule that gives exactly this key to exactly this
// account, expired or not.
func keyRule(ctx context.Context, c client.Client, accountID client.AccountId, keyID client.PublicKeyId) (client.Rule, bool, error) {
	rules, err := c.ListRules(ctx, true)
	if err != nil {
		return client.Rule{}, false, err
	}
	r, ok := ruleset.Find(rules, client.Rule{PublicKeyId: keyID, AccountId: accountID})
	return r, ok, nil
}

// assignKey gives a key to an account with a rule. An existing rule is
// reported, not an error.
func assignKey(ctx context.Context, c client.Client, out io.Writer, accountID client.AccountId, keyID client.PublicKeyId) error {
	if _, err := c.GetAccount(ctx, accountID); err != nil {
		return err
	}
	if _, err := c.GetPublicKey(ctx, keyID); err != nil {
		return err
	}
	if r, ok, err := keyRule(ctx, c, accountID, keyID); err != nil {
		return err
	} else if ok {
		_, _ = fmt.Fprintf(out, "Key %d is already assigned to account %d (rule %d)\n", keyID, accountID, r.Id)
		return nil
	}
	r, err := c.CreateRule(ctx, client.Rule{PublicKeyId: keyID, AccountId: accountID})
	if err != nil {
		return fmt.Errorf("failed to assign key: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Key %d assigned to account %d (rule %d)\n", keyID, accountID, r.Id)
	return nil
}

// unassignKey deletes the rule that gives a key to an account.
func unassignKey(ctx context.Context, c client.Client, out io.Writer, accountID client.AccountId, keyID client.PublicKeyId) error {
	r, ok, err := keyRule(ctx, c, accountID, keyID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("key %d is not assigned to account %d", keyID, accountID)
	}
	if err := c.DeleteRule(ctx, r.Id); err != nil {
		return fmt.Errorf("failed to unassign key: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Key %d unassigned from account %d\n", keyID, accountID)
	return nil
}

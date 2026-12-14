// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
)

// keySide is the key side of a rule: one key or a key tag.
type keySide struct {
	id  client.PublicKeyId
	tag string
}

// accountSide is the account side of a rule: one account, an account tag,
// or neither for all accounts.
type accountSide struct {
	id  client.AccountId
	tag string
}

type ruleRecord struct {
	rule client.Rule
	// the keys and the active accounts the rule matches now
	keys, accounts int
}

type ruleData struct {
	Key       keySide     `form:"key"`
	Account   accountSide `form:"account"`
	ExpiresAt time.Time   `form:"expires_at"`
}

type expiryData struct {
	ExpiresAt time.Time `form:"expires_at"`
}

// ruleStore loads and saves rules. It keeps the keys, accounts and tags of
// the last load for the labels and the form.
type ruleStore struct {
	cl client.Client

	mu       sync.Mutex
	keys     []client.PublicKey
	accounts []client.Account
	tags     []client.Tag
}

// Rules is the rule list: which keys (one, or by tag) go to which accounts
// (one, by tag, or all).
func Rules(cl client.Client) *crud.List[ruleRecord, client.RuleId] {
	s := &ruleStore{cl: cl}
	return crud.New(i18n.Text("rules.entity_singular"), i18n.Text("rules.entity_plural"),
		func(r ruleRecord) client.RuleId { return r.rule.Id }, s.list).
		Columns(s.columns()...).
		Create(crud.CreateForm(s.createRows, s.create).Confirm(s.confirm)).
		Update(crud.UpdateForm(expiryRows, func(r ruleRecord) expiryData { return expiryData{r.rule.ExpiresAt} }, s.update)).
		Delete(func(ctx context.Context, id client.RuleId) error { return cl.DeleteRule(ctx, id) }).
		Search().
		Filters(crud.FlagFilter(i18n.Text("rules.expired"), func(r ruleRecord) bool {
			return client.Expired(r.rule.ExpiresAt, time.Now())
		})).
		ReloadAfterChange()
}

func (s *ruleStore) cached() ([]client.PublicKey, []client.Account, []client.Tag) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys, s.accounts, s.tags
}

func (s *ruleStore) list(ctx context.Context) ([]ruleRecord, error) {
	pks, err := s.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := s.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := s.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := s.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.keys, s.accounts, s.tags = pks, accounts, tags
	s.mu.Unlock()
	records := make([]ruleRecord, len(rules))
	for i, r := range rules {
		records[i] = ruleRecord{r, matchedKeys(pks, r), matchedAccounts(accounts, r)}
	}
	return records, nil
}

// matchedKeys counts the unexpired keys a rule names, as deploys see them.
func matchedKeys(pks []client.PublicKey, r client.Rule) int {
	n, now := 0, time.Now()
	for _, k := range pks {
		if client.Expired(k.ExpiresAt, now) {
			continue
		}
		if k.Id == r.PublicKeyId || r.PublicKeyTag != "" && slices.Contains(k.Tags, r.PublicKeyTag) {
			n++
		}
	}
	return n
}

// matchedAccounts counts the active accounts a rule names.
func matchedAccounts(accounts []client.Account, r client.Rule) int {
	n := 0
	for _, a := range accounts {
		if a.IsActive && (r.AllAccounts() || a.Id == r.AccountId || r.AccountTag != "" && slices.Contains(a.Tags, r.AccountTag)) {
			n++
		}
	}
	return n
}

func (s *ruleStore) keyText(r client.Rule) string {
	if r.PublicKeyTag != "" {
		return i18n.T("rules.tag", r.PublicKeyTag)
	}
	pks, _, _ := s.cached()
	if i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Id == r.PublicKeyId }); i >= 0 {
		return keyLabel(pks[i])
	}
	return fmt.Sprintf("#%d", r.PublicKeyId)
}

func (s *ruleStore) accountText(r client.Rule) string {
	switch {
	case r.AllAccounts():
		return i18n.T("rules.all_accounts")
	case r.AccountTag != "":
		return i18n.T("rules.tag", r.AccountTag)
	}
	_, accounts, _ := s.cached()
	if i := slices.IndexFunc(accounts, func(a client.Account) bool { return a.Id == r.AccountId }); i >= 0 {
		return accounts[i].String()
	}
	return fmt.Sprintf("#%d", r.AccountId)
}

func keyLabel(k client.PublicKey) string {
	if k.Description != "" {
		return fmt.Sprintf("%s - %s (%s)", k.Comment, k.Description, k.Algorithm)
	}
	return fmt.Sprintf("%s (%s)", k.Comment, k.Algorithm)
}

func (s *ruleStore) columns() []widget.Column[ruleRecord] {
	text := func(title string, width int, value func(ruleRecord) string) widget.Column[ruleRecord] {
		return widget.Column[ruleRecord]{i18n.Text(title), width, value, widget.CompareText(value)}
	}
	count := func(title string, n func(ruleRecord) int) widget.Column[ruleRecord] {
		return widget.Column[ruleRecord]{i18n.Text(title), 0, func(r ruleRecord) string { return fmt.Sprint(n(r)) }, widget.CompareBy(n)}
	}
	return []widget.Column[ruleRecord]{
		{i18n.Text("rules.col_id"), 5, func(r ruleRecord) string { return fmt.Sprint(r.rule.Id) },
			widget.CompareBy(func(r ruleRecord) client.RuleId { return r.rule.Id })},
		text("rules.col_keys", 0, func(r ruleRecord) string { return s.keyText(r.rule) }),
		text("rules.col_accounts", 0, func(r ruleRecord) string { return s.accountText(r.rule) }),
		count("rules.col_matched_keys", func(r ruleRecord) int { return r.keys }),
		count("rules.col_matched_accounts", func(r ruleRecord) int { return r.accounts }),
		text("rules.col_expires_at", 17, func(r ruleRecord) string { return links.FormatTime(r.rule.ExpiresAt) }),
	}
}

// keyOptions are the known tags, then the keys.
func (s *ruleStore) keyOptions() []keySide {
	pks, _, tags := s.cached()
	var opts []keySide
	for _, t := range tags {
		opts = append(opts, keySide{0, t.Name})
	}
	for _, k := range pks {
		opts = append(opts, keySide{k.Id, ""})
	}
	return opts
}

// accountOptions are all accounts, the known tags, then the accounts.
func (s *ruleStore) accountOptions() []accountSide {
	_, accounts, tags := s.cached()
	opts := []accountSide{{}}
	for _, t := range tags {
		opts = append(opts, accountSide{0, t.Name})
	}
	for _, a := range accounts {
		opts = append(opts, accountSide{a.Id, ""})
	}
	return opts
}

func (s *ruleStore) createRows() []form.Part {
	keyText := func(k keySide) string { return s.keyText(client.Rule{0, k.id, k.tag, 0, "", time.Time{}}) }
	accountText := func(a accountSide) string { return s.accountText(client.Rule{0, 0, "", a.id, a.tag, time.Time{}}) }
	return append([]form.Part{
		form.NewSelect("key", i18n.Text("rules.form.keys_label"), s.keyOptions(), keyText).Required(),
		form.NewSelect("account", i18n.Text("rules.form.accounts_label"), s.accountOptions(), accountText).Required(),
	}, expiryRows()...)
}

func expiryRows() []form.Part {
	return []form.Part{form.NewDateTime("expires_at", i18n.Text("rules.form.expires_at_label"))}
}

func (d ruleData) rule() client.Rule {
	return client.Rule{0, d.Key.id, d.Key.tag, d.Account.id, d.Account.tag, d.ExpiresAt}
}

// confirm warns about a rule that reaches nobody now.
func (s *ruleStore) confirm(d ruleData) fmt.Stringer {
	pks, accounts, _ := s.cached()
	if r := d.rule(); matchedKeys(pks, r) == 0 || matchedAccounts(accounts, r) == 0 {
		return i18n.Text("rules.matches_nothing")
	}
	return nil
}

func (s *ruleStore) create(ctx context.Context, d ruleData) (ruleRecord, error) {
	r, err := s.cl.CreateRule(ctx, d.rule())
	return ruleRecord{r, 0, 0}, err
}

func (s *ruleStore) update(ctx context.Context, id client.RuleId, d expiryData) (ruleRecord, error) {
	r, err := s.cl.UpdateRule(ctx, id, d.ExpiresAt)
	return ruleRecord{r, 0, 0}, err
}

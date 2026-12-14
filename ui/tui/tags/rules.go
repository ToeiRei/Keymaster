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

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
)

// keySide is the key side of a rule: all keys, a key tag or one key. The
// zero value is not picked yet.
type keySide struct {
	all bool
	id  client.PublicKeyId
	tag string
}

// accountSide is the account side of a rule: all accounts, an account tag
// or one account. The zero value is not picked yet.
type accountSide struct {
	all bool
	id  client.AccountId
	tag string
}

// CountRules counts the rules that match, unexpired at now and all.
func CountRules(rules []client.Rule, now time.Time, match func(client.Rule) bool) (int, int) {
	active, total := 0, 0
	for _, r := range rules {
		if match(r) {
			total++
			if !client.Expired(r.ExpiresAt, now) {
				active++
			}
		}
	}
	return active, total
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

// Rules is the rule list: which keys (one, by tag, or all) go to which
// accounts (one, by tag, or all).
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
		if r.MatchesKey(k) {
			n++
		}
	}
	return n
}

// matchedAccounts counts the active accounts a rule names.
func matchedAccounts(accounts []client.Account, r client.Rule) int {
	n := 0
	for _, a := range accounts {
		if a.IsActive && r.MatchesAccount(a.Id, a.Tags) {
			n++
		}
	}
	return n
}

func (s *ruleStore) keyText(r client.Rule) string {
	switch {
	case r.AllKeys():
		return i18n.T("rules.all_keys")
	case r.PublicKeyTag != "":
		return i18n.T("rules.tag", r.PublicKeyTag)
	}
	pks, _, _ := s.cached()
	if i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Id == r.PublicKeyId }); i >= 0 {
		return pks[i].String()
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

func (s *ruleStore) columns() []widget.Column[ruleRecord] {
	return []widget.Column[ruleRecord]{
		{i18n.Text("rules.col_id"), 5, func(r ruleRecord) string { return fmt.Sprint(r.rule.Id) },
			widget.CompareBy(func(r ruleRecord) client.RuleId { return r.rule.Id })},
		widget.TextColumn(i18n.Text("rules.col_keys"), 0, func(r ruleRecord) string { return s.keyText(r.rule) }),
		widget.TextColumn(i18n.Text("rules.col_accounts"), 0, func(r ruleRecord) string { return s.accountText(r.rule) }),
		widget.CountColumn(i18n.Text("rules.col_matched_keys"), func(r ruleRecord) int { return r.keys }),
		widget.CountColumn(i18n.Text("rules.col_matched_accounts"), func(r ruleRecord) int { return r.accounts }),
		widget.TextColumn(i18n.Text("rules.col_expires_at"), 17, func(r ruleRecord) string { return widget.FormatTime(r.rule.ExpiresAt) }),
	}
}

// keyOptions are all keys, the known tags, then the keys.
func (s *ruleStore) keyOptions() []keySide {
	pks, _, tags := s.cached()
	opts := []keySide{{all: true}}
	for _, t := range tags {
		opts = append(opts, keySide{tag: t.Name})
	}
	for _, k := range pks {
		opts = append(opts, keySide{id: k.Id})
	}
	return opts
}

// accountOptions are all accounts, the known tags, then the accounts.
func (s *ruleStore) accountOptions() []accountSide {
	_, accounts, tags := s.cached()
	opts := []accountSide{{all: true}}
	for _, t := range tags {
		opts = append(opts, accountSide{tag: t.Name})
	}
	for _, a := range accounts {
		opts = append(opts, accountSide{id: a.Id})
	}
	return opts
}

// sideGroup puts an option under everything, the tags or the entities.
func sideGroup(all bool, tag string, entities fmt.Stringer) widget.GroupKey {
	switch {
	case all:
		return widget.GroupKey{Key: "all", Title: i18n.Text("rules.group_all")}
	case tag != "":
		return widget.GroupKey{Key: "tags", Title: i18n.Text("rules.group_tags")}
	}
	return widget.GroupKey{Key: "entities", Title: entities}
}

// pickSide opens a grouped, searchable popup of options.
func pickSide[S comparable](title fmt.Stringer, options func() []S, text func(S) string, group func(S) widget.GroupKey) func(*kit.Ctx, S, func(S) tea.Cmd) tea.Cmd {
	return func(c *kit.Ctx, current S, set func(S) tea.Cmd) tea.Cmd {
		opts := options()
		choose.New(title, opts, text).
			Groups(func(o S) []widget.GroupKey { return []widget.GroupKey{group(o)} }).
			Search().
			Current(max(0, slices.Index(opts, current))).
			Open(c, set)
		return nil
	}
}

func (s *ruleStore) createRows() []form.Part {
	keyText := func(k keySide) string {
		if k == (keySide{}) {
			return i18n.T("rules.form.pick")
		}
		return s.keyText(client.Rule{0, k.id, k.tag, 0, "", time.Time{}})
	}
	accountText := func(a accountSide) string {
		if a == (accountSide{}) {
			return i18n.T("rules.form.pick")
		}
		return s.accountText(client.Rule{0, 0, "", a.id, a.tag, time.Time{}})
	}
	keyGroup := func(k keySide) widget.GroupKey { return sideGroup(k.all, k.tag, i18n.Text("rules.group_keys")) }
	accountGroup := func(a accountSide) widget.GroupKey { return sideGroup(a.all, a.tag, i18n.Text("rules.group_accounts")) }
	return append([]form.Part{
		form.NewPicker("key", i18n.Text("rules.form.keys_label"),
			pickSide(i18n.Text("rules.form.pick_keys"), s.keyOptions, keyText, keyGroup), keyText).Required(),
		form.NewPicker("account", i18n.Text("rules.form.accounts_label"),
			pickSide(i18n.Text("rules.form.pick_accounts"), s.accountOptions, accountText, accountGroup), accountText).Required(),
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

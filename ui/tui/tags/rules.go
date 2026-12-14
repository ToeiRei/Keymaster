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
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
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
	cl   client.Client
	meta Meta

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
	s.meta.Set(tags)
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
			widget.CompareBy(func(r ruleRecord) client.RuleId { return r.rule.Id }), nil},
		cellColumn(widget.TextColumn(i18n.Text("rules.col_keys"), 0, func(r ruleRecord) string { return s.keyText(r.rule) }),
			func(st *theme.Styles, r ruleRecord) string { return s.keyCell(st, keyOf(r.rule)) }),
		cellColumn(widget.TextColumn(i18n.Text("rules.col_accounts"), 0, func(r ruleRecord) string { return s.accountText(r.rule) }),
			func(st *theme.Styles, r ruleRecord) string { return s.accountCell(st, accountOf(r.rule)) }),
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

// cellColumn is col drawn by cell.
func cellColumn[R any](col widget.Column[R], cell func(st *theme.Styles, r R) string) widget.Column[R] {
	col.Cell = cell
	return col
}

func keyOf(r client.Rule) keySide { return keySide{r.AllKeys(), r.PublicKeyId, r.PublicKeyTag} }

func accountOf(r client.Rule) accountSide {
	return accountSide{r.AllAccounts(), r.AccountId, r.AccountTag}
}

func (k keySide) rule() client.Rule     { return client.Rule{0, k.id, k.tag, 0, "", time.Time{}} }
func (a accountSide) rule() client.Rule { return client.Rule{0, 0, "", a.id, a.tag, time.Time{}} }

// tagCell is a tag side: the tag as a chip in its color, which says it is
// a tag.
func (s *ruleStore) tagCell(st *theme.Styles, tag string) string { return s.meta.Chip(st, tag, tag) }

func (s *ruleStore) keyCell(st *theme.Styles, k keySide) string {
	if k.tag != "" {
		return s.tagCell(st, k.tag)
	}
	return s.keyText(k.rule())
}

func (s *ruleStore) accountCell(st *theme.Styles, a accountSide) string {
	if a.tag != "" {
		return s.tagCell(st, a.tag)
	}
	return s.accountText(a.rule())
}

// keyDescription is the description of the tag or key.
func (s *ruleStore) keyDescription(k keySide) string {
	if k.tag != "" {
		return s.meta.Get(k.tag).Description
	}
	pks, _, _ := s.cached()
	if i := slices.IndexFunc(pks, func(p client.PublicKey) bool { return p.Id == k.id }); i >= 0 && !k.all {
		return pks[i].Description
	}
	return ""
}

func (s *ruleStore) accountDescription(a accountSide) string {
	if a.tag != "" {
		return s.meta.Get(a.tag).Description
	}
	_, accounts, _ := s.cached()
	if i := slices.IndexFunc(accounts, func(acc client.Account) bool { return acc.Id == a.id }); i >= 0 && !a.all {
		return accounts[i].Description
	}
	return ""
}

// keyCount is how many keys all keys or a tag names; nothing for one key.
func (s *ruleStore) keyCount(k keySide) string {
	pks, _, _ := s.cached()
	switch {
	case k.all:
		return fmt.Sprint(len(pks))
	case k.tag != "":
		return fmt.Sprint(s.meta.Get(k.tag).PublicKeys)
	}
	return ""
}

func (s *ruleStore) accountCount(a accountSide) string {
	_, accounts, _ := s.cached()
	switch {
	case a.all:
		return fmt.Sprint(len(accounts))
	case a.tag != "":
		return fmt.Sprint(s.meta.Get(a.tag).Accounts)
	}
	return ""
}

// side is how the picker of one rule side shows its options.
type side[S comparable] struct {
	title, entities, name, count fmt.Stringer
	options                      func() []S
	text, description, number    func(S) string
	cell                         func(st *theme.Styles, o S) string
	group                        func(S) widget.GroupKey
}

// picker is the form field of a side: a grouped, searchable table of the
// options, the picked tag shown in its color.
func picker[S comparable](id string, sd side[S]) *form.Picker[S] {
	pick := func(c *kit.Ctx, current S, set func(S) tea.Cmd) tea.Cmd {
		opts := sd.options()
		choose.New(sd.title, opts, sd.text).
			Columns(
				widget.Column[S]{sd.name, 0, sd.text, nil, sd.cell},
				widget.Column[S]{sd.count, 0, sd.number, nil, nil},
				widget.Column[S]{i18n.Text("tags.col_description"), 0, sd.description, nil, nil},
			).
			Groups(func(o S) []widget.GroupKey { return []widget.GroupKey{sd.group(o)} }).
			Search().
			Current(max(0, slices.Index(opts, current))).
			Open(c, set)
		return nil
	}
	return form.NewPicker(id, sd.entities, pick, sd.text).Style(sd.cell).Required()
}

func (s *ruleStore) createRows() []form.Part {
	keyText := func(k keySide) string {
		if k == (keySide{}) {
			return i18n.T("rules.form.pick")
		}
		return s.keyText(k.rule())
	}
	accountText := func(a accountSide) string {
		if a == (accountSide{}) {
			return i18n.T("rules.form.pick")
		}
		return s.accountText(a.rule())
	}
	keys := side[keySide]{i18n.Text("rules.form.pick_keys"), i18n.Text("rules.form.keys_label"),
		i18n.Text("rules.col_keys"), i18n.Text("rules.col_matched_keys"),
		s.keyOptions, keyText, s.keyDescription, s.keyCount, s.keyCell,
		func(k keySide) widget.GroupKey { return sideGroup(k.all, k.tag, i18n.Text("rules.group_keys")) }}
	accounts := side[accountSide]{i18n.Text("rules.form.pick_accounts"), i18n.Text("rules.form.accounts_label"),
		i18n.Text("rules.col_accounts"), i18n.Text("rules.col_matched_accounts"),
		s.accountOptions, accountText, s.accountDescription, s.accountCount, s.accountCell,
		func(a accountSide) widget.GroupKey { return sideGroup(a.all, a.tag, i18n.Text("rules.group_accounts")) }}
	return append([]form.Part{picker("key", keys), picker("account", accounts)}, expiryRows()...)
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

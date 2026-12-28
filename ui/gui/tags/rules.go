// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the rule page's own controls.
const (
	RulesID   = "rules"
	KeySideID = "rule_keys"
	AccSideID = "rule_accounts"
	ExpiresID = "rule_expires"
)

// Values of a rule side in its picker: everything, a tag or one record.
const (
	sideAll = "all"
	sideTag = "tag:"
	sideId  = "id:"
)

type ruleRecord struct {
	rule client.Rule
	// the keys and the active accounts the rule matches now
	keys, accounts int
}

// Rules is the rule list: which keys (one, by tag, or all) go to which
// accounts (one, by tag, or all).
type Rules struct {
	cl   client.Client
	list *crud.List[ruleRecord]

	// the keys, accounts and tags of the last load, written off the frame thread
	mu       sync.Mutex
	keys     []client.PublicKey
	accounts []client.Account
	tags     []string
	meta     Meta
}

// *[Rules] implements [kit.Refresher]
var _ kit.Refresher = (*Rules)(nil)

// NewRules is the rule page.
func NewRules(cl client.Client) *Rules {
	p := &Rules{cl: cl}
	p.list = crud.New(RulesID, i18n.T("rules.entity_singular"), i18n.T("rules.entity_plural"),
		func(r ruleRecord) string { return strconv.FormatInt(int64(r.rule.Id), 10) }, p.load, p.columns()...).
		Create(p.createEditor).
		Edit(p.expiryEditor).
		Delete(p.delete).
		Filter(i18n.T("rules.expired"), func(r ruleRecord) bool { return client.Expired(r.rule.ExpiresAt, time.Now()) })
	return p
}

// View is the page.
func (p *Rules) View(w *gg.Window) gg.View { return p.list.View(w) }

// Refresh loads the list again.
func (p *Rules) Refresh(w *gg.Window) { p.list.Reload(w) }

func (p *Rules) load(ctx context.Context) ([]ruleRecord, error) {
	pks, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := p.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := p.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.keys, p.accounts, p.tags = pks, accounts, Names(tags)
	p.mu.Unlock()
	p.meta.Set(tags)
	now := time.Now()
	records := make([]ruleRecord, len(rules))
	for i, r := range rules {
		records[i] = ruleRecord{r, ruleset.MatchedKeys(pks, r, now), ruleset.MatchedAccounts(accounts, r)}
	}
	return records, nil
}

func (p *Rules) cached() ([]client.PublicKey, []client.Account, []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.keys, p.accounts, p.tags
}

func (p *Rules) columns() []table.Column[ruleRecord] {
	n := func(id, title string, v func(ruleRecord) int) table.Column[ruleRecord] {
		return table.Column[ruleRecord]{ID: id, Title: i18n.T(title), Text: func(r ruleRecord) string { return strconv.Itoa(v(r)) },
			Compare: func(a, b ruleRecord) int { return cmp.Compare(v(a), v(b)) }}
	}
	id := n("id", "rules.col_id", func(r ruleRecord) int { return int(r.rule.Id) })
	id.Width = 60
	return []table.Column[ruleRecord]{
		id,
		{ID: "keys", Title: i18n.T("rules.col_keys"), Text: func(r ruleRecord) string {
			pks, _, _ := p.cached()
			return ruleset.KeyText(r.rule, pks)
		}, Width: 260, Fill: true, Look: func(r ruleRecord) table.Look { return p.meta.Look(r.rule.PublicKeyTag) }},
		{ID: "accounts", Title: i18n.T("rules.col_accounts"), Text: func(r ruleRecord) string {
			_, accounts, _ := p.cached()
			return ruleset.AccountText(r.rule, accounts)
		}, Width: 220, Look: func(r ruleRecord) table.Look { return p.meta.Look(r.rule.AccountTag) }},
		n("matched_keys", "rules.col_matched_keys", func(r ruleRecord) int { return r.keys }),
		n("matched_accounts", "rules.col_matched_accounts", func(r ruleRecord) int { return r.accounts }),
		{ID: "expires", Title: i18n.T("rules.col_expires_at"), Width: 150, Text: func(r ruleRecord) string {
			return cmp.Or(form.FormatTime(r.rule.ExpiresAt), i18n.T("crud.never"))
		}, Look: func(r ruleRecord) table.Look {
			if client.Expired(r.rule.ExpiresAt, time.Now()) {
				return table.Look{Tone: kit.ToneBad}
			}
			return table.Look{}
		}},
	}
}

// keyOptions are all keys, the known tags, then the keys.
func (p *Rules) keyOptions() []form.Option {
	pks, _, tags := p.cached()
	opts := []form.Option{{Value: sideAll, Label: i18n.T("rules.all_keys")}}
	for _, t := range tags {
		opts = append(opts, form.Option{Value: sideTag + t, Label: i18n.T("rules.tag", t)})
	}
	for _, k := range pks {
		opts = append(opts, form.Option{Value: sideId + strconv.FormatInt(int64(k.Id), 10), Label: k.String()})
	}
	return opts
}

// accountOptions are all accounts, the known tags, then the accounts.
func (p *Rules) accountOptions() []form.Option {
	_, accounts, tags := p.cached()
	opts := []form.Option{{Value: sideAll, Label: i18n.T("rules.all_accounts")}}
	for _, t := range tags {
		opts = append(opts, form.Option{Value: sideTag + t, Label: i18n.T("rules.tag", t)})
	}
	for _, a := range accounts {
		opts = append(opts, form.Option{Value: sideId + strconv.FormatInt(int64(a.Id), 10), Label: a.String()})
	}
	return opts
}

// side reads a picked side: the tag or the id; both empty mean everything.
// An id it cannot read is an error, never everything.
func side(v string) (string, int, error) {
	if tag, ok := strings.CutPrefix(v, sideTag); ok {
		return tag, 0, nil
	}
	if s, ok := strings.CutPrefix(v, sideId); ok {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return "", 0, fmt.Errorf("unknown pick %q", v)
		}
		return "", n, nil
	}
	return "", 0, nil
}

type ruleData struct {
	keys, accounts string
	expiresAt      time.Time
}

func (d ruleData) rule() (client.Rule, error) {
	keyTag, keyID, err := side(d.keys)
	if err != nil {
		return client.Rule{}, err
	}
	accountTag, accountID, err := side(d.accounts)
	if err != nil {
		return client.Rule{}, err
	}
	return client.Rule{0, client.PublicKeyId(keyID), keyTag, client.AccountId(accountID), accountTag, d.expiresAt}, nil
}

func (p *Rules) createEditor() *crud.Editor {
	d := &ruleData{}
	return &crud.Editor{
		Title: i18n.T("crud.btn_create") + " · " + i18n.T("rules.entity_singular"),
		Form: form.New(
			form.NewSelect(KeySideID, i18n.T("rules.form.keys_label"), &d.keys, p.keyOptions).
				Placeholder(i18n.T("rules.form.pick")).Required(),
			form.NewSelect(AccSideID, i18n.T("rules.form.accounts_label"), &d.accounts, p.accountOptions).
				Placeholder(i18n.T("rules.form.pick")).Required(),
			form.Date(ExpiresID, i18n.T("rules.form.expires_at_label"), &d.expiresAt),
		),
		Warn: func() string { return p.warn(*d) },
		Save: func(ctx context.Context) error {
			r, err := d.rule()
			if err != nil {
				return err
			}
			_, err = p.cl.CreateRule(ctx, r)
			return err
		},
	}
}

// warn warns of a rule that reaches nobody now, e.g. by a typo in a tag.
func (p *Rules) warn(d ruleData) string {
	pks, accounts, _ := p.cached()
	r, err := d.rule()
	if err != nil {
		// saving reports it
		return ""
	}
	if ruleset.MatchedKeys(pks, r, time.Now()) == 0 || ruleset.MatchedAccounts(accounts, r) == 0 {
		return i18n.T("rules.matches_nothing")
	}
	return ""
}

func (p *Rules) expiryEditor(r ruleRecord) *crud.Editor {
	expiresAt := r.rule.ExpiresAt
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + i18n.T("rules.entity_singular") + " " + strconv.FormatInt(int64(r.rule.Id), 10),
		Form:  form.New(form.Date(ExpiresID, i18n.T("rules.form.expires_at_label"), &expiresAt)),
		Save: func(ctx context.Context) error {
			_, err := p.cl.UpdateRule(ctx, r.rule.Id, expiresAt)
			return err
		},
	}
}

func (p *Rules) delete(ctx context.Context, rs []ruleRecord) error {
	if web, ok := p.cl.(interface {
		DeleteWebRules(context.Context, []client.RuleId) error
	}); ok {
		ids := make([]client.RuleId, len(rs))
		for i, r := range rs {
			ids[i] = r.rule.Id
		}
		return web.DeleteWebRules(ctx, ids)
	}
	return p.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		for _, r := range rs {
			if err := cl.DeleteRule(ctx, r.rule.Id); err != nil {
				return err
			}
		}
		return nil
	})
}

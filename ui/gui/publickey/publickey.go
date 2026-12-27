// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key page: the keys with their tags, expiry
// and reach, filtered by expiry and tag, the details of one beside them;
// create from an authorized_keys line, edit, duplicate and delete, deploy to
// or verify the accounts the keys reach, and show the keys to copy them.
package publickey

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the page's own controls.
const (
	ID         = "publickeys"
	DeployID   = "publickeys_deploy"
	VerifyID   = "publickeys_verify"
	ShowID     = "publickeys_show"
	TagsID     = "publickeys_tags"
	AccountsID = "publickeys_accounts"
	KeyID      = "publickey_key"
	CopyID     = "publickey_copy"
	CloseID    = "publickey_close"
)

// values of the expiry filter, as [kit.Place] names them
const (
	expired = "expired"
	soon    = "soon"
	later   = "later"
	never   = "never"
)

type record struct {
	key client.PublicKey
	ruleset.Reach
	// reached are the accounts the key reaches now, rules naming those that
	// name the key
	reached []client.Account
	rules   []ruleLine
}

// ruleLine is a rule as the details of a key show it.
type ruleLine struct {
	rule           client.Rule
	keys, accounts string
}

// Page is the public key list.
type Page struct {
	cl   client.Client
	list *crud.List[record]

	// the accounts and tag names of the last load, written off the frame thread
	mu       sync.Mutex
	accounts []client.Account
	tags     tags.Meta
}

// New is the public key page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("public_key.entity_singular"), i18n.T("public_key.entity_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.key.Id), 10) }, p.load, p.columns()...).
		Headed().
		FilterBy("expiry", stage.IconDate, i18n.T("gui.expires.filter"), expiryOptions, func(r record, vs []string) bool {
			return slices.Contains(vs, expiryValue(r.key))
		}).
		FilterBy("tag", stage.IconTag, i18n.T("tags.entity_singular"), p.tagOptions, func(r record, vs []string) bool {
			return slices.ContainsFunc(r.key.Tags, func(t string) bool { return slices.Contains(vs, t) })
		}).
		Groupings(tags.Groupings(&p.tags, func(r record) []string { return r.key.Tags })...).
		Create(p.createEditor).
		Edit(p.editEditor).Hold(p.hold).
		Duplicate(p.duplicateEditor).
		Delete(p.delete).
		Filter(i18n.T("public_key.col_global"), func(r record) bool { return r.AllAccounts }).
		Detail(p.detail).
		Blank(crud.Blank{Picture: blankPicture, Title: i18n.T("gui.public_key.blank_title"), Text: i18n.T("gui.public_key.blank_text")}).
		Action(crud.Action[record]{ID: DeployID, Label: i18n.T("menu.deploy"), Icon: stage.IconUpload, Main: true, Many: true, Do: p.runOn(deploy.Deploy)}).
		Action(crud.Action[record]{ID: VerifyID, Label: i18n.T("menu.verify"), Icon: stage.IconVerify, Main: true, Many: true, Do: p.runOn(deploy.Verify)}).
		Action(crud.Action[record]{ID: AccountsID, Label: i18n.T("gui.public_key.btn_accounts"), Icon: stage.IconAccount, Do: p.showAccounts}).
		Action(crud.Action[record]{ID: ShowID, Label: i18n.T("public_key.btn_show"), Icon: stage.IconEye, Many: true, Do: p.show}).
		Action(tags.Change(TagsID, &p.tags, func(r record) []string { return r.key.Tags },
			func(ctx context.Context, rs []record, add, remove []string) error {
				ids := make([]client.PublicKeyId, len(rs))
				for i, r := range rs {
					ids[i] = r.key.Id
				}
				return p.cl.ChangeKeyTags(ctx, ids, add, remove)
			}))
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View {
	// the one button of an empty page says what it adds
	label := i18n.T("gui.public_key.add")
	if p.blank() {
		label = i18n.T("gui.public_key.add_key")
	}
	p.list.CreateLabel(label)
	return p.list.View(w)
}

func (p *Page) blank() bool { return p.list.Loaded() && len(p.list.All()) == 0 }

// Actions are the buttons beside the title; an empty page has its own.
func (p *Page) Actions(w *gg.Window) []gg.View {
	if p.blank() {
		return nil
	}
	return p.list.Actions(w)
}

// Place shows the keys pl asks for.
func (p *Page) Place(w *gg.Window, pl kit.Place) { p.list.Place(w, pl) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// Command does what a shortcut asks of the list.
func (p *Page) Command(w *gg.Window, c kit.Command) bool { return p.list.Command(w, c) }

var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
)

func (p *Page) load(ctx context.Context) ([]record, error) {
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	pks, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := p.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	ts, err := p.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	p.tags.Set(ts)
	p.mu.Lock()
	p.accounts = accounts
	p.mu.Unlock()
	now, data := time.Now(), client.AccessData{Keys: pks, Rules: rules}
	reaches := ruleset.Reaches(data, accounts, now)
	reached := map[client.PublicKeyId][]client.Account{}
	access := client.ResolveAccess(data, accounts, now, false)
	for _, a := range accounts {
		for _, x := range access[a.Id] {
			reached[x.PublicKey.Id] = append(reached[x.PublicKey.Id], a)
		}
	}
	records := make([]record, len(pks))
	for i, pk := range pks {
		records[i] = record{key: pk, Reach: reaches[pk.Id], reached: reached[pk.Id]}
		for _, r := range rules {
			if r.MatchesKey(pk) {
				records[i].rules = append(records[i].rules, ruleLine{r, tags.KeySide(r, pks), tags.AccountSide(r, accounts)})
			}
		}
	}
	return records, nil
}

func (p *Page) knownTags() []string { return p.tags.Names() }

func (p *Page) knownAccounts() []client.Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.accounts
}

func expiryOptions() []stage.Option {
	var opts []stage.Option
	for _, v := range []string{expired, soon, later, never} {
		opts = append(opts, stage.Option{Value: v, Label: i18n.T("gui.public_key.expiry." + v)})
	}
	return opts
}

func expiryValue(k client.PublicKey) string {
	switch client.KeyExpiry(k, time.Now()) {
	case client.ExpiryPast:
		return expired
	case client.ExpirySoon:
		return soon
	case client.ExpiryLater:
		return later
	}
	return never
}

// tagOptions are the tags some key has.
func (p *Page) tagOptions() []stage.Option {
	var names []string
	for _, r := range p.list.All() {
		names = append(names, r.key.Tags...)
	}
	slices.Sort(names)
	var opts []stage.Option
	for _, name := range slices.Compact(names) {
		hue, _ := kit.Hue(p.tags.Color(name))
		opts = append(opts, stage.Option{Value: name, Label: name, Color: hue})
	}
	return opts
}

func description(k client.PublicKey) string {
	return cmp.Or(k.Description, i18n.T("gui.public_key.no_description"))
}

func (p *Page) columns() []table.Column[record] {
	muted := func(record) table.Look { return table.Look{Tone: kit.ToneMuted} }
	return []table.Column[record]{
		{ID: "comment", Title: i18n.T("public_key.col_comment"), Fill: true, Text: func(r record) string { return r.key.Comment },
			Sub: func(r record) string { return description(r.key) }},
		{ID: "tags", Title: i18n.T("tags.col"), Width: 164, Rank: 3, Text: func(r record) string { return strings.Join(r.key.Tags, " ") },
			Tags: func(r record) []table.Chip { return p.tags.Chips(r.key.Tags) }},
		{ID: "algorithm", Title: i18n.T("public_key.col_algorithm"), Width: 130, Rank: 4, Look: muted,
			Text: func(r record) string { return r.key.Algorithm }},
		{ID: "expires", Title: i18n.T("gui.expires.title"), Width: 112, Rank: 1, Compare: compareExpiry,
			Text: func(r record) string { text, _, _ := tags.ExpiryText(r.key.ExpiresAt); return text },
			Look: func(r record) table.Look {
				_, tone, pill := tags.ExpiryText(r.key.ExpiresAt)
				return table.Look{Tone: tone, Pill: pill}
			}, Tip: func(r record) string { return tags.Moment(r.key.ExpiresAt) }},
		{ID: "accounts", Title: i18n.T("public_key.col_accounts"), Width: 56, Icon: stage.IconAccount, Rank: 2,
			Text:    func(r record) string { return strconv.Itoa(r.ActiveAccounts) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveAccounts, b.ActiveAccounts) }},
		{ID: "rules", Title: i18n.T("public_key.col_rules"), Width: 70, Icon: stage.IconRule, Rank: 5, Hidden: true,
			Text:    func(r record) string { return fmt.Sprintf("%d/%d", r.ActiveRules, r.TotalRules) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveRules, b.ActiveRules) }},
		{ID: "global", Title: i18n.T("public_key.col_global"), Width: 100, Rank: 6, Hidden: true, Text: func(r record) string {
			if r.AllAccounts {
				return "✓"
			}
			return ""
		}},
	}
}

// compareExpiry sorts keys that never expire last.
func compareExpiry(a, b record) int {
	ta, tb := a.key.ExpiresAt, b.key.ExpiresAt
	switch {
	case ta.IsZero() && tb.IsZero():
		return 0
	case ta.IsZero():
		return 1
	case tb.IsZero():
		return -1
	}
	return ta.Compare(tb)
}

func (p *Page) delete(ctx context.Context, rs []record) error {
	ids := make([]client.PublicKeyId, len(rs))
	for i, r := range rs {
		ids[i] = r.key.Id
	}
	return p.cl.DeletePublicKeys(ctx, ids...)
}

// subject names the records in a sentence: the key, or how many.
func subject(rs []record) string {
	if len(rs) == 1 {
		return cmp.Or(rs[0].key.Comment, rs[0].key.Algorithm)
	}
	return fmt.Sprintf("%d %s", len(rs), i18n.T("public_key.entity_plural"))
}

// runOn deploys to or verifies the accounts the records reach.
func (p *Page) runOn(kind deploy.Kind) func(*gg.Window, []record) {
	return func(w *gg.Window, rs []record) {
		reaches := make([]ruleset.Reach, len(rs))
		for i, r := range rs {
			reaches[i] = r.Reach
		}
		accounts := ruleset.Targets(p.knownAccounts(), reaches...)
		if len(accounts) == 0 {
			kit.Message(w, i18n.T("public_key.entity_plural"), i18n.T("public_key.no_accounts_reached", subject(rs)))
			return
		}
		deploy.Run(w, kind, p.cl, accounts, p.list.Reload)
	}
}

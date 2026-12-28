// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package account is the account page: edit an account with its connector
// secret and tags, deploy, verify, rotate the system key, (de)activate,
// transfer, show the effective keys and test the host; deleting
// decommissions.
package account

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the page's own controls.
const (
	ID             = "accounts"
	DeleteID       = "accounts_decommission"
	DeployID       = "accounts_deploy"
	VerifyID       = "accounts_verify"
	RotateID       = "accounts_rotate"
	TagsID         = "accounts_tags"
	ActivateID     = "accounts_activate"
	DeactivateID   = "accounts_deactivate"
	TransferID     = "accounts_transfer"
	AccessID       = "accounts_access"
	ProbeID        = "accounts_probe"
	PortID         = "account_port"
	ConnectorID    = "account_connector"
	AccessCloseID  = "account_access_close"
	secretIDPrefix = "account_secret_"
)

// SecretID is the ID of the secret field with key.
func SecretID(key string) string { return secretIDPrefix + key }

type record struct {
	account client.Account
	dirty   bool
	ruleset.Coverage
}

// Page is the account list.
type Page struct {
	cl   client.Client
	list *crud.List[record]

	// the connectors and tag names of the last load, written off the frame thread
	mu         sync.Mutex
	connectors []string
	tags       tags.Meta
}

// NewReadOnly keeps the existing Accounts table and access inspection.
func NewReadOnly(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("account.entity_singular"), i18n.T("account.entity_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.account.Id), 10) }, p.load, columns()...).
		Groupings(tags.Groupings(&p.tags, func(r record) []string { return r.account.Tags })...).
		Filter(i18n.T("account.col_dirty"), func(r record) bool { return r.dirty }).
		Filter(i18n.T("account.inactive"), func(r record) bool { return !r.account.IsActive }).
		Action(crud.Action[record]{ID: AccessID, Label: i18n.T("account.btn_access"),
			Do: func(w *gg.Window, selected []record) { p.showAccess(w, selected[0]) }})
	p.list.Chips(i18n.T("gui.tag_chips"), func(r record) []table.Chip { return p.tags.Chips(r.account.Tags) })
	return p
}

// NewWeb adds one-account deploy and audit to the read-only account view.
func NewWeb(cl client.Client) *Page {
	p := NewReadOnly(cl)
	p.list.Action(crud.Action[record]{ID: DeployID, Label: i18n.T("account.btn_deploy"), Do: p.runOn(deploy.Deploy)}).
		Action(crud.Action[record]{ID: VerifyID, Label: i18n.T("account.btn_verify"), Do: p.runOn(deploy.Verify)})
	return p
}

// New is the account page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	many := func(id, label string, do func(*gg.Window, []record)) crud.Action[record] {
		return crud.Action[record]{ID: id, Label: i18n.T(label), Many: true, Do: do}
	}
	one := func(id, label string, do func(*gg.Window, record)) crud.Action[record] {
		return crud.Action[record]{ID: id, Label: i18n.T(label), Do: func(w *gg.Window, rs []record) { do(w, rs[0]) }}
	}
	p.list = crud.New(ID, i18n.T("account.entity_singular"), i18n.T("account.entity_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.account.Id), 10) }, p.load, columns()...).
		Groupings(tags.Groupings(&p.tags, func(r record) []string { return r.account.Tags })...).
		Edit(p.editor).
		Action(crud.Action[record]{ID: AddID, Label: i18n.T("account.btn_add"), Always: true, Do: p.onboard}).
		Filter(i18n.T("account.col_dirty"), func(r record) bool { return r.dirty }).
		Filter(i18n.T("account.inactive"), func(r record) bool { return !r.account.IsActive }).
		Action(many(DeleteID, "crud.delete", p.confirmDecommission)).
		Action(many(DeployID, "account.btn_deploy", p.runOn(deploy.Deploy))).
		Action(many(VerifyID, "account.btn_verify", p.runOn(deploy.Verify))).
		Action(tags.Change(TagsID, &p.tags, func(r record) []string { return r.account.Tags },
			func(ctx context.Context, rs []record, add, remove []string) error {
				ids := make([]client.AccountId, len(rs))
				for i, r := range rs {
					ids[i] = r.account.Id
				}
				return client.ChangeAccountTags(ctx, p.cl, ids, add, remove)
			})).
		Action(many(RotateID, "account.btn_rotate", p.rotate)).
		Action(many(ActivateID, "account.btn_activate", p.setActive(true))).
		Action(many(DeactivateID, "account.btn_deactivate", p.setActive(false))).
		Action(one(TransferID, "account.btn_transfer", p.confirmTransfer)).
		Action(one(AccessID, "account.btn_access", p.showAccess)).
		Action(one(ProbeID, "account.btn_probe", p.probe))
	p.list.Chips(i18n.T("gui.tag_chips"), func(r record) []table.Chip { return p.tags.Chips(r.account.Tags) })
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View { return p.list.View(w) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

func (p *Page) load(ctx context.Context) ([]record, error) {
	pks, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	connectors, err := p.cl.ListConnectorKeys(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	dirty, err := p.cl.ListAccountsDirty(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := p.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	tags, err := p.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	p.tags.Set(tags)
	p.mu.Lock()
	p.connectors = connectors
	p.mu.Unlock()
	coverages := ruleset.Coverages(client.AccessData{pks, rules}, accounts, time.Now())
	records := make([]record, len(accounts))
	for i, a := range accounts {
		isDirty := slices.ContainsFunc(dirty, func(d client.Account) bool { return d.Id == a.Id })
		records[i] = record{a, isDirty, coverages[a.Id]}
	}
	return records, nil
}

func (p *Page) knownTags() []string { return p.tags.Names() }

func (p *Page) knownConnectors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.connectors
}

func check(on bool) string {
	if on {
		return "✓"
	}
	return ""
}

func columns() []table.Column[record] {
	ratio := func(a, b int) string { return fmt.Sprintf("%d/%d", a, b) }
	flag := func(id, title string, on func(record) bool) table.Column[record] {
		return table.Column[record]{ID: id, Title: i18n.T(title), Width: 80, Text: func(r record) string { return check(on(r)) }}
	}
	dirty := flag("dirty", "account.col_dirty", func(r record) bool { return r.dirty })
	dirty.Look = func(r record) table.Look {
		if r.dirty {
			return table.Look{Tone: kit.ToneWarn}
		}
		return table.Look{}
	}
	return []table.Column[record]{
		{ID: "username", Title: i18n.T("account.col_username"), Width: 100, Text: func(r record) string { return r.account.Username }},
		{ID: "host", Title: i18n.T("account.col_host"), Width: 160, Text: func(r record) string { return r.account.Host }},
		{ID: "port", Title: i18n.T("account.col_port"), Width: 60, Text: func(r record) string { return strconv.Itoa(r.account.Port) },
			Compare: func(a, b record) int { return cmp.Compare(a.account.Port, b.account.Port) }},
		{ID: "description", Title: i18n.T("account.col_description"), Fill: true, Text: func(r record) string { return r.account.Description }},
		{ID: "connector", Title: i18n.T("account.col_connector"), Width: 110, Text: func(r record) string { return r.account.Connector }},
		{ID: "server", Title: i18n.T("account.col_server"), Width: 100, Text: func(r record) string { return r.account.UnusualServer }},
		flag("active", "account.col_active", func(r record) bool { return r.account.IsActive }),
		dirty,
		{ID: "rules", Title: i18n.T("account.col_rules"), Width: 80, Text: func(r record) string { return ratio(r.ActiveRules, r.TotalRules) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveRules, b.ActiveRules) }},
		{ID: "keys", Title: i18n.T("account.col_public_keys"), Width: 90, Text: func(r record) string { return ratio(r.ActiveKeys, r.TotalKeys) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveKeys, b.ActiveKeys) }},
	}
}

func accounts(rs []record) []client.Account {
	as := make([]client.Account, len(rs))
	for i, r := range rs {
		as[i] = r.account
	}
	return as
}

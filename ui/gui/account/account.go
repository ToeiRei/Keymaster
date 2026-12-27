// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package account is the account page: the accounts with their state, the
// details of one, the flow that connects a new host and the actions on them.
package account

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/analytics/insight"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/person"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the list of accounts, its actions, the fields of its form and the
// details.
const (
	ID           = "accounts"
	AddID        = ID + "_create"
	DeleteID     = "accounts_decommission"
	DeployID     = "accounts_deploy"
	VerifyID     = "accounts_verify"
	RotateID     = "accounts_rotate"
	TagsID       = "accounts_tags"
	ActivateID   = "accounts_activate"
	DeactivateID = "accounts_deactivate"
	TransferID   = "accounts_transfer"
	ProbeID      = "accounts_probe"
	PortID       = "account_port"
	ConnectorID  = "account_connector"

	secretIDPrefix = "account_secret_"
)

// SecretID is the ID of the form field of the connector secret field key.
func SecretID(key string) string { return secretIDPrefix + key }

// The states of an account, the values of the filter "state".
const (
	stateOK       = "ok"
	stateDirty    = "dirty"
	stateNever    = "never"
	stateInactive = "inactive"
)

var states = []string{stateOK, stateDirty, stateNever, stateInactive}

// record is an account with all the list and its details show of it.
type record struct {
	account client.Account
	dirty   bool
	ruleset.Coverage

	health client.AccountHealth
	// the keys that reach the account now
	access []client.Access
	data   *snapshot
}

// snapshot is what the records of one load share.
type snapshot struct {
	keys  []client.PublicKey
	rules []client.Rule
	// load counts the loads, for what is read on its own
	load int64
}

// Page is the account page. Only the frame thread may use it.
type Page struct {
	cl   client.Client
	list *crud.List[record]

	// the connectors and tag names of the last load, written off the frame thread
	mu         sync.Mutex
	connectors []string
	tags       tags.Meta

	loads atomic.Int64
	// empty is set by a load that found no account
	empty atomic.Bool
	// welcomed is set once it is decided whether to welcome the user
	welcomed bool
	// open is the account whose details fill the page, nil on the list
	open *details
}

// New is the account page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	many := func(id, label, icon string, do func(*gg.Window, []record)) crud.Action[record] {
		return crud.Action[record]{ID: id, Label: i18n.T(label), Icon: icon, Many: true, Do: do}
	}
	one := func(id, label, icon string, do func(*gg.Window, record)) crud.Action[record] {
		return crud.Action[record]{ID: id, Label: i18n.T(label), Icon: icon, Do: func(w *gg.Window, rs []record) { do(w, rs[0]) }}
	}
	main := func(a crud.Action[record]) crud.Action[record] { a.Main = true; return a }
	remove := many(DeleteID, "crud.delete", stage.IconTrash, p.confirmDecommission)
	remove.Danger, remove.Line, remove.Key = true, true, kit.Delete
	p.list = crud.New(ID, i18n.T("account.entity_singular"), i18n.T("account.entity_plural"),
		func(r record) string { return accountKey(r.account.Id) }, p.load, p.columns()...).
		Headed().
		CreateWith(p.onboard).
		Groupings(tags.Groupings(&p.tags, func(r record) []string { return r.account.Tags })...).
		FilterBy("state", stage.IconVerify, i18n.T("account.col_state"), stateOptions, func(r record, values []string) bool {
			return slices.Contains(values, r.state())
		}).
		FilterBy("contact", stage.IconOff, i18n.T("account.col_contact"), contactOptions, func(r record, values []string) bool {
			return slices.ContainsFunc(values, func(code string) bool { return insight.Has(r.health, code) })
		}).
		FilterBy("tag", stage.IconTag, i18n.T("account.filter_tag"), p.tagOptions, func(r record, values []string) bool {
			return slices.ContainsFunc(r.account.Tags, func(t string) bool { return slices.Contains(values, t) })
		}).
		Blank(crud.Blank{Picture: emptyPicture, Title: i18n.T("account.blank_title"), Text: i18n.T("account.blank_text")}).
		Detail(p.card).
		Open(func(w *gg.Window, r record) { p.showDetails(w, r.account.Id) }).
		Edit(p.editor).Hold(p.hold).
		Action(main(many(DeployID, "account.btn_deploy", stage.IconUpload, p.runOn(deploy.Deploy)))).
		Action(main(many(VerifyID, "account.btn_verify", stage.IconVerify, p.runOn(deploy.Verify)))).
		Action(p.tagsAction()).
		Action(many(RotateID, "account.btn_rotate", stage.IconReload, p.rotate)).
		Action(one(ProbeID, "account.btn_probe", stage.IconSearch, p.probe)).
		Action(one(TransferID, "account.btn_transfer", stage.IconMove, p.confirmTransfer)).
		Action(many(ActivateID, "account.btn_activate", stage.IconPower, p.setActive(true))).
		Action(many(DeactivateID, "account.btn_deactivate", stage.IconOff, p.setActive(false))).
		Action(remove)
	return p
}

// tagsAction changes the tags of the selected accounts.
func (p *Page) tagsAction() crud.Action[record] {
	a := tags.Change(TagsID, &p.tags, func(r record) []string { return r.account.Tags },
		func(ctx context.Context, rs []record, add, remove []string) error {
			ids := make([]client.AccountId, len(rs))
			for i, r := range rs {
				ids[i] = r.account.Id
			}
			return p.cl.ChangeAccountTags(ctx, ids, add, remove)
		})
	a.Icon = stage.IconTag
	return a
}

// View is the list, or the details of one account.
func (p *Page) View(w *gg.Window) gg.View {
	p.welcome(w)
	if r, ok := p.shown(); ok {
		return p.detailsView(w, r)
	}
	// a long list of one's own: the header offers to add one only with it
	if p.list.Loaded() && len(p.list.All()) == 0 {
		p.list.CreateLabel(i18n.T("account.blank_button"))
	} else {
		p.list.CreateLabel(i18n.T("account.btn_create"))
	}
	return p.list.View(w)
}

// Header is the head of the details; nil on the list, which keeps the
// page's own.
func (p *Page) Header(w *gg.Window) gg.View {
	if r, ok := p.shown(); ok {
		return p.detailsHeader(w, r)
	}
	return nil
}

// Actions are the buttons in the head of the list.
func (p *Page) Actions(w *gg.Window) []gg.View {
	if p.list.Loaded() && len(p.list.All()) == 0 {
		return nil
	}
	return p.list.Actions(w)
}

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// Command does what a shortcut asks of the list, or of the account whose
// details fill the page.
func (p *Page) Command(w *gg.Window, c kit.Command) bool {
	r, ok := p.shown()
	if !ok {
		return p.list.Command(w, c)
	}
	switch c {
	case kit.Edit:
		p.list.StartEdit(w, r)
	case kit.Delete:
		p.confirmDecommission(w, []record{r})
	case kit.Reload:
		p.list.Reload(w)
	case kit.Search:
		return stage.FocusOn(w, KeysID+"_search")
	case kit.Menu:
		return stage.OpenMenuOf(w, DetailMoreID, p.menu(r, detailMenu))
	default:
		return p.open.tab == tabKeys && p.open.keys.Command(w, c)
	}
	return true
}

// Place shows what pl asks for: filters, an account or the setup of one.
func (p *Page) Place(w *gg.Window, pl kit.Place) {
	p.open = nil
	if pl.New {
		p.welcomed = true
	}
	p.list.Place(w, pl)
}

// *[Page] implements [kit.Refresher], [kit.Headed], [kit.Backed] and
// [kit.Placed]
var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
	_ kit.Backed    = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
)

// welcome opens the setup, once, if the page starts without any account.
func (p *Page) welcome(w *gg.Window) {
	if p.welcomed || !p.list.Loaded() {
		return
	}
	p.welcomed = true
	if !p.empty.Load() || kit.Covered(w) != nil {
		return
	}
	w.QueueCommand(func(w *gg.Window) {
		ob := p.newOnboarding()
		ob.first, ob.step = true, welcomeStep
		st := person.Of(w)
		ob.personal = st != nil && !st.Chosen()
		ob.show(w)
	})
}

// find is the loaded record of account id.
func (p *Page) find(id client.AccountId) (record, bool) {
	all := p.list.All()
	if i := slices.IndexFunc(all, func(r record) bool { return r.account.Id == id }); i >= 0 {
		return all[i], true
	}
	return record{}, false
}

// shown is the record whose details fill the page; an account that is gone
// takes the page back to the list.
func (p *Page) shown() (record, bool) {
	if p.open == nil {
		return record{}, false
	}
	r, ok := p.find(p.open.id)
	if !ok {
		p.open = nil
	}
	return r, ok
}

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
	health, err := p.cl.ListAccountHealth(ctx)
	if err != nil {
		return nil, err
	}
	p.tags.Set(tags)
	p.mu.Lock()
	p.connectors = connectors
	p.mu.Unlock()
	p.empty.Store(len(accounts) == 0)

	now := time.Now()
	data := client.AccessData{pks, rules}
	coverages := ruleset.Coverages(data, accounts, now)
	access := client.ResolveAccess(data, accounts, now, false)
	snap := &snapshot{pks, rules, p.loads.Add(1)}
	records := make([]record, len(accounts))
	for i, a := range accounts {
		isDirty := slices.ContainsFunc(dirty, func(d client.Account) bool { return d.Id == a.Id })
		var h client.AccountHealth
		if j := slices.IndexFunc(health, func(h client.AccountHealth) bool { return h.Account == a.Id }); j >= 0 {
			h = health[j]
		}
		records[i] = record{a, isDirty, coverages[a.Id], h, access[a.Id], snap}
	}
	return records, nil
}

func (p *Page) knownTags() []string { return p.tags.Names() }

func (p *Page) knownConnectors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.connectors
}

func (p *Page) tagOptions() []stage.Option {
	var options []stage.Option
	for _, name := range p.tags.Names() {
		hue, _ := kit.Hue(p.tags.Color(name))
		options = append(options, stage.Option{Value: name, Label: name, Color: hue})
	}
	return options
}

func (p *Page) stageTags(a client.Account) []stage.Tag {
	var out []stage.Tag
	for _, c := range p.tags.Chips(a.Tags) {
		hue, _ := kit.Hue(c.Color)
		out = append(out, stage.Tag{Text: c.Text, Color: hue})
	}
	return out
}

// state is the last known state of the account. A host that did not answer
// keeps it: it may just be behind a VPN. [insight.NotReached] tells of that.
func (r record) state() string {
	switch {
	case !r.account.IsActive:
		return stateInactive
	case r.dirty:
		return stateDirty
	case insight.Never(r.health):
		return stateNever
	}
	return stateOK
}

func stateLabel(state string) string {
	if state == stateInactive {
		return i18n.T("account.inactive")
	}
	return i18n.T("account.state." + state)
}

func stateTone(state string) kit.Tone {
	switch state {
	case stateOK:
		return kit.ToneGood
	case stateDirty:
		return kit.ToneWarn
	}
	return kit.ToneMuted
}

func stateOptions() []stage.Option {
	options := make([]stage.Option, len(states))
	for i, s := range states {
		options[i] = stage.Option{Value: s, Label: stateLabel(s)}
	}
	return options
}

func contactOptions() []stage.Option {
	var options []stage.Option
	for _, code := range []string{insight.ContactFailing, insight.ContactStale} {
		options = append(options, stage.Option{Value: code, Label: insight.ContactName(code)})
	}
	return options
}

// contact is when the host was last reached.
func contact(h client.AccountHealth) string {
	return cmp.Or(form.FormatTime(h.LastContact), i18n.T("crud.never"))
}

func server(h client.AccountHealth) string { return stats.ServerName(h.Server, h.Version) }

func accountKey(id client.AccountId) string { return strconv.FormatInt(int64(id), 10) }

func (p *Page) columns() []table.Column[record] {
	ratio := func(a, b int) string { return fmt.Sprintf("%d/%d", a, b) }
	return []table.Column[record]{
		{ID: "account", Title: i18n.T("account.entity_singular"), Fill: true, Width: 180,
			Text: func(r record) string { return r.account.Address() },
			Sub:  func(r record) string { return r.account.Description },
			Compare: func(a, b record) int {
				return cmp.Or(strings.Compare(a.account.Host, b.account.Host), strings.Compare(a.account.Username, b.account.Username))
			}},
		{ID: "tags", Title: i18n.T("tags.form.label"), Width: 170, Rank: 2,
			Text: func(r record) string { return strings.Join(r.account.Tags, " ") },
			Tags: func(r record) []table.Chip { return p.tags.Chips(r.account.Tags) }},
		{ID: "state", Title: i18n.T("account.col_state"), Width: 124, Rank: 1,
			Text: func(r record) string { return stateLabel(r.state()) },
			Look: func(r record) table.Look { return table.Look{Tone: stateTone(r.state()), Pill: true} },
			Compare: func(a, b record) int {
				return cmp.Compare(slices.Index(states, a.state()), slices.Index(states, b.state()))
			}},
		{ID: "contact", Title: i18n.T("account.col_contact"), Width: 140, Rank: 3,
			Text:    func(r record) string { return contact(r.health) },
			Compare: func(a, b record) int { return a.health.LastContact.Compare(b.health.LastContact) }},
		{ID: "port", Title: i18n.T("account.col_port"), Width: 70, Rank: 4, Hidden: true,
			Text:    func(r record) string { return strconv.Itoa(r.account.Port) },
			Compare: func(a, b record) int { return cmp.Compare(a.account.Port, b.account.Port) }},
		{ID: "connector", Title: i18n.T("account.col_connector"), Width: 110, Rank: 4, Hidden: true,
			Text: func(r record) string { return r.account.Connector }},
		{ID: "server", Title: i18n.T("account.col_server"), Width: 140, Rank: 4, Hidden: true,
			Text: func(r record) string { return server(r.health) }},
		{ID: "rules", Title: i18n.T("account.col_rules"), Width: 80, Icon: stage.IconRule, Rank: 4, Hidden: true,
			Text:    func(r record) string { return ratio(r.ActiveRules, r.TotalRules) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveRules, b.ActiveRules) }},
		{ID: "keys", Title: i18n.T("account.col_public_keys"), Width: 90, Icon: stage.IconKey, Rank: 4, Hidden: true,
			Text:    func(r record) string { return ratio(r.ActiveKeys, r.TotalKeys) },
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

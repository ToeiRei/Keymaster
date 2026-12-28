// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
)

// Scopes of a run.
const (
	ScopeDirty = "dirty"
	ScopeAll   = "all"
)

func (k Kind) id() string {
	if k == Verify {
		return "verify"
	}
	return "deploy"
}

// ScopeID, TagsID and StartID are the IDs of the page's controls.
func (k Kind) ScopeID() string { return k.id() + "_scope" }
func (k Kind) TagsID() string  { return k.id() + "_tags" }
func (k Kind) StartID() string { return k.id() + "_start" }

func (k Kind) scopeLabel() string {
	if k == Verify {
		return "deploy.scope_label_verify"
	}
	return "deploy.scope_label_deploy"
}

type accounts struct {
	all, dirty []client.Account
	tags       []string
	// colors are the tags' colors by name
	colors map[string]string
}

// Page asks which accounts to run on and starts the run.
type Page struct {
	kind     Kind
	cl       client.Client
	scope    string
	targeted bool
	target   string
	tags     []string
	form     *form.Form

	data    accounts
	loaded  bool
	loading bool
	err     error
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// NewPage is the deploy or verify page.
func NewPage(kind Kind, cl client.Client) *Page {
	p := &Page{kind: kind, cl: cl, scope: ScopeDirty}
	scopes := []form.Option{
		{Value: ScopeDirty, Label: i18n.T("deploy.scope_dirty")},
		{Value: ScopeAll, Label: i18n.T("deploy.scope_all")},
	}
	p.form = form.New(
		form.NewSelect(kind.ScopeID(), i18n.T(kind.scopeLabel()), &p.scope, func() []form.Option { return scopes }),
		form.NewChoices(kind.TagsID(), i18n.T("tags.form.label"), &p.tags, func() []string { return p.data.tags }).
			Colors(func(tag string) string { return p.data.colors[tag] }),
		form.Note(func() string { return i18n.T("deploy.tags_hint") }),
	)
	return p
}

// NewTargetPage runs deploy or verify for exactly one explicitly selected account.
func NewTargetPage(kind Kind, cl client.Client) *Page {
	p := &Page{kind: kind, cl: cl, targeted: true, target: "choose"}
	p.form = form.New(
		form.NewSelect(kind.id()+"_account", i18n.T("account.entity_singular"), &p.target, func() []form.Option {
			options := []form.Option{{Value: "choose", Label: "Select one approved account"}}
			for _, a := range p.data.all {
				if a.IsActive {
					options = append(options, form.Option{Value: strconv.FormatInt(int64(a.Id), 10), Label: a.Address()})
				}
			}
			return options
		}),
		form.Note(func() string {
			return "Start is available after you select an account. The API defers work when a scheduled job is due."
		}),
	)
	return p
}

// Refresh loads the accounts again.
func (p *Page) Refresh(w *gg.Window) {
	p.loading = true
	kit.Load(w, p.load, func(_ *gg.Window, d accounts, err error) {
		p.loading, p.loaded, p.err = false, true, err
		if err == nil {
			p.data = d
		}
	})
}

func (p *Page) load(ctx context.Context) (accounts, error) {
	all, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return accounts{}, err
	}
	dirty, err := p.cl.ListAccountsDirty(ctx)
	if err != nil {
		return accounts{}, err
	}
	tags, err := p.cl.ListTags(ctx)
	if err != nil {
		return accounts{}, err
	}
	names := make([]string, len(tags))
	colors := make(map[string]string, len(tags))
	for i, t := range tags {
		names[i], colors[t.Name] = t.Name, client.TagColor(t.Name, t.Color)
	}
	return accounts{all, dirty, names, colors}, nil
}

func (p *Page) selected() []client.Account {
	if p.targeted {
		for _, a := range p.data.all {
			if a.IsActive && p.target == strconv.FormatInt(int64(a.Id), 10) {
				return []client.Account{a}
			}
		}
		return nil
	}
	return client.PickAccounts(p.data.all, p.data.dirty, p.scope == ScopeAll, p.tags)
}

// View is the form, how many accounts the run covers and the start button.
func (p *Page) View(w *gg.Window) gg.View {
	if !p.loaded && !p.loading {
		p.Refresh(w)
	}
	t := gg.CurrentTheme()
	var info gg.View
	switch {
	case p.err != nil:
		info = kit.Styled(i18n.T("deploy.op_list_accounts_failed", p.err), t.TextStyleError)
	case !p.loaded:
		info = kit.Muted(i18n.T("crud.loading", i18n.T("menu.accounts")))
	default:
		info = kit.Muted(i18n.T("deploy.affected", len(p.selected())))
	}
	start := kit.PrimaryButton(p.kind.StartID(), i18n.T("deploy.start"), p.start, kit.Disabled(!p.loaded || p.err != nil || p.targeted && len(p.selected()) != 1))
	return gg.Column(gg.ContainerCfg{
		Sizing:   gg.FillFit,
		Padding:  gg.NoPadding,
		Spacing:  gg.SpacingMedium,
		MaxWidth: 640,
		Content: []gg.View{p.form.View(w), gg.Row(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium,
			VAlign: gg.VAlignMiddle, Content: []gg.View{info, kit.Buttons(start)}})},
	})
}

func (p *Page) start(w *gg.Window) {
	if !p.form.Validate() {
		return
	}
	accounts := p.selected()
	if len(accounts) == 0 {
		key := "deploy.op_no_accounts_" + p.scope
		if len(p.tags) > 0 {
			key = "deploy.op_no_accounts_tagged"
		}
		kit.Message(w, i18n.T(p.kind.runTitle()), i18n.T(key))
		return
	}
	dirty := make(map[client.AccountId]bool, len(p.data.dirty))
	for _, a := range p.data.dirty {
		dirty[a.Id] = true
	}
	Run(w, p.kind, p.cl, accounts, func(id client.AccountId) bool { return dirty[id] }, p.Refresh)
}

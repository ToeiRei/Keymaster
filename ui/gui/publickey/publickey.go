// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key page: create from an authorized_keys
// line, edit with its tags, duplicate and delete, deploy to or verify the
// accounts the keys reach, and show the keys to copy them.
package publickey

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// IDs of the page's own controls.
const (
	ID       = "publickeys"
	DeployID = "publickeys_deploy"
	VerifyID = "publickeys_verify"
	ShowID   = "publickeys_show"
	TagsID   = "publickeys_tags"
	KeyID    = "publickey_key"
	CopyID   = "publickey_copy"
	CloseID  = "publickey_close"
)

type record struct {
	key client.PublicKey
	ruleset.Reach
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

type webKeyEditor interface {
	AddWebKey(context.Context, client.NewPublicKey) (client.PublicKey, error)
	EditWebKey(context.Context, client.PublicKeyId, client.NewPublicKey) (client.PublicKey, error)
}

// NewWeb exposes key changes with atomic API operations.
func NewWeb(cl client.Client) *Page {
	return newPage(cl, true)
}

// New is the public key page.
func New(cl client.Client) *Page { return newPage(cl, false) }

func newPage(cl client.Client, web bool) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("public_key.entity_singular"), i18n.T("public_key.entity_plural"),
		func(r record) string { return strconv.FormatInt(int64(r.key.Id), 10) }, p.load, columns()...).
		Groupings(tags.Groupings(&p.tags, func(r record) []string { return r.key.Tags })...).
		Create(p.createEditor).
		Edit(p.editEditor).
		Duplicate(p.duplicateEditor).
		Delete(p.delete).
		Filter(i18n.T("public_key.col_global"), func(r record) bool { return r.AllAccounts }).
		Action(crud.Action[record]{ID: ShowID, Label: i18n.T("public_key.btn_show"), Many: true, Do: p.show})
	if !web {
		p.list.Action(crud.Action[record]{ID: DeployID, Label: i18n.T("public_key.btn_deploy"), Many: true, Do: p.runOn(deploy.Deploy)}).
			Action(crud.Action[record]{ID: VerifyID, Label: i18n.T("public_key.btn_verify"), Many: true, Do: p.runOn(deploy.Verify)}).
			Action(tags.Change(TagsID, &p.tags, func(r record) []string { return r.key.Tags },
				func(ctx context.Context, rs []record, add, remove []string) error {
					ids := make([]client.PublicKeyId, len(rs))
					for i, r := range rs {
						ids[i] = r.key.Id
					}
					return client.ChangeKeyTags(ctx, p.cl, ids, add, remove)
				}))
	}
	p.list.Chips(i18n.T("gui.tag_chips"), func(r record) []table.Chip { return p.tags.Chips(r.key.Tags) })
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View { return p.list.View(w) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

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
	tags, err := p.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	p.tags.Set(tags)
	p.mu.Lock()
	p.accounts = accounts
	p.mu.Unlock()
	reaches := ruleset.Reaches(client.AccessData{pks, rules}, accounts, time.Now())
	records := make([]record, len(pks))
	for i, pk := range pks {
		records[i] = record{pk, reaches[pk.Id]}
	}
	return records, nil
}

func (p *Page) knownTags() []string { return p.tags.Names() }

func (p *Page) knownAccounts() []client.Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.accounts
}

func columns() []table.Column[record] {
	ratio := func(a, b int) string { return fmt.Sprintf("%d/%d", a, b) }
	return []table.Column[record]{
		{ID: "comment", Title: i18n.T("public_key.col_comment"), Width: 180, Text: func(r record) string { return r.key.Comment }},
		{ID: "description", Title: i18n.T("public_key.col_description"), Fill: true, Text: func(r record) string { return r.key.Description }},
		{ID: "global", Title: i18n.T("public_key.col_global"), Width: 110, Text: func(r record) string {
			if r.AllAccounts {
				return "✓"
			}
			return ""
		}},
		{ID: "expires", Title: i18n.T("public_key.col_expires_at"), Width: 150, Text: func(r record) string {
			return cmp.Or(form.FormatTime(r.key.ExpiresAt), i18n.T("crud.never"))
		}, Compare: compareExpiry, Look: func(r record) table.Look { return table.Look{Tone: expiryTone(r.key)} }},
		{ID: "algorithm", Title: i18n.T("public_key.col_algorithm"), Text: func(r record) string { return r.key.Algorithm }},
		{ID: "rules", Title: i18n.T("public_key.col_rules"), Width: 70, Text: func(r record) string { return ratio(r.ActiveRules, r.TotalRules) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveRules, b.ActiveRules) }},
		{ID: "accounts", Title: i18n.T("public_key.col_accounts"), Width: 90, Text: func(r record) string { return ratio(r.ActiveAccounts, r.TotalAccounts) },
			Compare: func(a, b record) int { return cmp.Compare(a.ActiveAccounts, b.ActiveAccounts) }},
	}
}

// expiryTone marks expired keys and those expiring soon.
func expiryTone(k client.PublicKey) kit.Tone {
	switch client.KeyExpiry(k, time.Now()) {
	case client.ExpiryPast:
		return kit.ToneBad
	case client.ExpirySoon:
		return kit.ToneWarn
	}
	return kit.ToneNone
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

// data is what the editors edit.
type data struct {
	Line, Comment, Description string
	ExpiresAt                  time.Time
	Tags                       []string
}

func checkKey(line string) error {
	if _, _, _, _, err := sshkey.Parse(line); err != nil {
		return errors.New(i18n.T("public_key.parse_error"))
	}
	return nil
}

// warning is what sshkey warns about line, "" for nothing.
func warning(line string) string {
	_, _, _, w, _ := sshkey.Parse(line)
	switch {
	case errors.Is(w, sshkey.ErrCertificate):
		return i18n.T("public_key.warning.certificate")
	case errors.Is(w, sshkey.ErrWeakRSA):
		return i18n.T("public_key.warning.weak_rsa")
	case w != nil:
		return w.Error()
	}
	return ""
}

func (p *Page) shared(d *data) []form.Field {
	return []form.Field{
		form.NewText("publickey_description", i18n.T("public_key.form.description_label"), &d.Description).
			Placeholder(i18n.T("public_key.form.description_placeholder")),
		form.Date("publickey_expires", i18n.T("public_key.form.expires_at_label"), &d.ExpiresAt),
		form.NewChoices("publickey_tags", i18n.T("tags.form.label"), &d.Tags, p.knownTags).Colors(p.tags.Color).
			New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")),
	}
}

func (p *Page) createEditor() *crud.Editor { return p.newKey(&data{}) }

func (p *Page) duplicateEditor(r record) *crud.Editor {
	k := r.key
	return p.newKey(&data{k.Algorithm + " " + k.Data, k.Comment, k.Description, k.ExpiresAt, k.Tags})
}

func (p *Page) newKey(d *data) *crud.Editor {
	fields := append([]form.Field{
		form.NewText(KeyID, i18n.T("public_key.form.key_label"), &d.Line).
			Placeholder(i18n.T("public_key.form.key_placeholder")).Required().Check(checkKey),
		form.NewText("publickey_comment", i18n.T("public_key.form.comment_label"), &d.Comment).
			Placeholder(i18n.T("public_key.form.comment_from_key")),
	}, p.shared(d)...)
	return &crud.Editor{
		Title: i18n.T("crud.btn_create") + " · " + i18n.T("public_key.entity_singular"),
		Form:  form.New(fields...),
		Warn:  func() string { return warning(d.Line) },
		Save: func(ctx context.Context) error {
			algorithm, keyData, comment, _, err := sshkey.Parse(d.Line)
			if err != nil {
				return err
			}
			key := client.NewPublicKey{algorithm, keyData, cmp.Or(d.Comment, comment), d.Description, d.ExpiresAt, d.Tags, false}
			if web, ok := p.cl.(webKeyEditor); ok {
				_, err = web.AddWebKey(ctx, key)
				return err
			}
			_, err = client.AddPublicKey(ctx, p.cl, key)
			return err
		},
	}
}

func (p *Page) editEditor(r record) *crud.Editor {
	k := r.key
	d := &data{k.Algorithm + " " + k.Data, k.Comment, k.Description, k.ExpiresAt, k.Tags}
	fields := append([]form.Field{
		form.NewText(KeyID, i18n.T("public_key.form.key_label"), &d.Line).ReadOnly(),
		form.NewText("publickey_comment", i18n.T("public_key.form.comment_label"), &d.Comment).
			Placeholder(i18n.T("public_key.form.comment_placeholder")),
	}, p.shared(d)...)
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + subject([]record{r}),
		Form:  form.New(fields...),
		Save: func(ctx context.Context) error {
			if web, ok := p.cl.(webKeyEditor); ok {
				_, err := web.EditWebKey(ctx, k.Id, client.NewPublicKey{Comment: d.Comment, Description: d.Description, ExpiresAt: d.ExpiresAt, Tags: d.Tags})
				return err
			}
			_, err := client.EditPublicKey(ctx, p.cl, k.Id, d.Comment, d.Description, d.ExpiresAt, d.Tags)
			return err
		},
	}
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
		kit.Load(w, p.cl.ListAccountsDirty, func(w *gg.Window, ds []client.Account, err error) {
			if err != nil {
				kit.Error(w, i18n.T("public_key.entity_plural"), errors.New(i18n.T("deploy.op_list_accounts_failed", err)))
				return
			}
			dirty := make(map[client.AccountId]bool, len(ds))
			for _, a := range ds {
				dirty[a.Id] = true
			}
			deploy.Run(w, kind, p.cl, accounts, func(id client.AccountId) bool { return dirty[id] }, p.list.Reload)
		})
	}
}

// show lists the keys as authorized_keys lines, to read or copy.
func (p *Page) show(w *gg.Window, rs []record) {
	lines := make([]string, len(rs))
	for i, r := range rs {
		lines[i] = strings.TrimSpace(strings.Join([]string{r.key.Algorithm, r.key.Data, r.key.Comment}, " "))
	}
	text := strings.Join(lines, "\n\n")
	status := ""
	w.Dialog(gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      subject(rs),
		Width:      720,
		FocusID:    CloseID,
		CustomView: func(*gg.Window) gg.View {
			content := []gg.View{gg.Input(gg.InputCfg{
				ID:        "publickey_lines",
				Text:      text,
				ReadOnly:  true,
				Mode:      gg.InputMultiline,
				Sizing:    gg.FillFit,
				MaxHeight: 360,
			})}
			if status != "" {
				content = append(content, kit.Muted(status))
			}
			content = append(content, kit.Buttons(
				kit.Button(CopyID, i18n.T("public_key.btn_copy"), func(w *gg.Window) {
					w.SetClipboard(text)
					status = i18n.T("public_key.copied")
				}),
				kit.PrimaryButton(CloseID, i18n.T("popup.ok"), func(w *gg.Window) { w.DialogDismiss() }),
			))
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
		},
	})
}

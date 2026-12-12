// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// authorizedKey is a key as written in authorized_keys.
type authorizedKey struct {
	Algorithm, Data, Comment string
}

func parseKey(line string) (authorizedKey, error) {
	algorithm, data, comment, err := sshkey.Parse(line)
	if err != nil {
		return authorizedKey{}, errors.New(i18n.T("public_key.parse_error"))
	}
	return authorizedKey{algorithm, data, comment}, nil
}

func (k authorizedKey) String() string {
	return strings.TrimSpace(strings.Join([]string{k.Algorithm, k.Data, k.Comment}, " "))
}

type createData struct {
	Key         authorizedKey `form:"key"`
	Comment     string        `form:"comment"`
	Description string        `form:"description"`
	IsGlobal    bool          `form:"is_global"`
	ExpiresAt   time.Time     `form:"expires_at"`
	Accounts    []link        `form:"accounts"`
}

type updateData struct {
	Comment     string    `form:"comment"`
	Description string    `form:"description"`
	IsGlobal    bool      `form:"is_global"`
	ExpiresAt   time.Time `form:"expires_at"`
	Accounts    []link    `form:"accounts"`
}

func toUpdate(r record) updateData {
	k := r.key
	return updateData{k.Comment, k.Description, k.IsGlobal, k.ExpiresAt, r.links}
}

// duplicate starts a new key from r; the comment stays a field of its own.
func duplicate(r record) createData {
	k := r.key
	return createData{authorizedKey{k.Algorithm, k.Data, ""}, k.Comment, k.Description, k.IsGlobal, k.ExpiresAt, r.links}
}

func (k *store) createRows() []form.Part {
	key := form.NewParsed("key", i18n.Text("public_key.form.key_label"), parseKey, authorizedKey.String).
		Placeholder(i18n.Text("public_key.form.key_placeholder")).
		Required()
	comment := form.NewText("comment", i18n.Text("public_key.form.comment_label")).
		Placeholder(i18n.Text("public_key.form.comment_from_key"))
	return append([]form.Part{key, comment}, k.sharedRows()...)
}

func (k *store) updateRows() []form.Part {
	comment := form.NewText("comment", i18n.Text("public_key.form.comment_label")).
		Placeholder(i18n.Text("public_key.form.comment_placeholder"))
	return append([]form.Part{comment}, k.sharedRows()...)
}

func (k *store) sharedRows() []form.Part {
	return []form.Part{
		form.NewText("description", i18n.Text("public_key.form.description_label")).
			Placeholder(i18n.Text("public_key.form.description_placeholder")),
		form.NewCheckbox("is_global", i18n.Text("public_key.form.global_label")),
		form.NewDateTime("expires_at", i18n.Text("public_key.form.expires_at_label")),
		form.NewChips("accounts", i18n.Text("public_key.form.accounts_label"), link.String, k.addAccount).
			Edit(editExpiry),
	}
}

// String is the chip text: the account and, if set, its expiry.
func (l link) String() string {
	switch {
	case l.expires.IsZero():
		return l.label
	case l.active(time.Now()):
		return i18n.T("public_key.link_until", l.label, formatTime(l.expires))
	}
	return i18n.T("public_key.link_expired", l.label, formatTime(l.expires))
}

// addAccount picks one of the accounts not linked yet.
func (k *store) addAccount(c *kit.Ctx, current []link, add func(link) tea.Cmd) tea.Cmd {
	accounts := k.knownAccounts()
	if len(accounts) == 0 {
		message.Open(c, message.Info, i18n.Text("public_key.no_accounts"), nil)
		return nil
	}
	free := slices.DeleteFunc(slices.Clone(accounts), func(a client.Account) bool {
		return slices.ContainsFunc(current, func(l link) bool { return l.account == a.Id })
	})
	if len(free) == 0 {
		message.Open(c, message.Info, i18n.Text("public_key.all_accounts_linked"), nil)
		return nil
	}
	choose.New(i18n.Text("public_key.add_account"), free, client.Account.String).
		Open(c, func(a client.Account) tea.Cmd { return add(link{a.Id, a.String(), time.Time{}}) })
	return nil
}

type expiryData struct {
	ExpiresAt time.Time `form:"expires_at"`
}

// editExpiry sets when the link of a chip expires.
func editExpiry(c *kit.Ctx, l link, set func(link) tea.Cmd) tea.Cmd {
	f := form.New[expiryData](
		form.NewDateTime("expires_at", i18n.Text("public_key.form.expires_at_label")),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		),
	).SetInitial(expiryData{l.expires})
	f.WindowTitle(i18n.RawText(l.label)).
		Compact().
		DiscardGuard(crud.DiscardGuard).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d expiryData, err error) tea.Cmd {
			if err != nil {
				return nil
			}
			c.Close()
			l.expires = d.ExpiresAt
			return set(l)
		})
	c.Open(f)
	return nil
}

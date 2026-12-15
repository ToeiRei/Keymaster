// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// subject names the records in a sentence: the key, or how many.
func subject(rs []record) string {
	if len(rs) == 1 {
		if k := rs[0].key; k.Comment != "" {
			return k.Comment
		}
		return rs[0].key.Algorithm
	}
	return fmt.Sprintf("%d %s", len(rs), i18n.T("public_key.entity_plural"))
}

// reached are the active accounts the records give access to through rules,
// expired ones included, so a run also removes keys that expired.
func (k *store) reached(rs []record) []client.Account {
	all := k.knownAccounts()
	in := map[client.AccountId]bool{}
	for _, r := range rs {
		for _, id := range r.reached {
			in[id] = true
		}
	}
	var out []client.Account
	for _, a := range all {
		if a.IsActive && in[a.Id] {
			out = append(out, a)
		}
	}
	return out
}

// showKey shows the key's authorized_keys line; copying it is the default.
func (k *store) showKey(c *kit.Ctx, r record) tea.Cmd {
	line := authorizedKey{r.key.Algorithm, r.key.Data, r.key.Comment}.String()
	copyLine := func() tea.Cmd {
		if err := k.copy(line); err != nil {
			message.Open(c, message.Error, i18n.Text("public_key.copy_failed", err), nil)
		} else {
			message.Open(c, message.Info, i18n.Text("public_key.copied"), nil)
		}
		return nil
	}
	choice.Open(c, i18n.Text("public_key.show", subject([]record{r}), line),
		choice.Choice{Label: i18n.Text("public_key.btn_copy"), Do: copyLine},
		choice.Choice{Label: i18n.Text("popup.ok"), Keys: []key.Binding{keys.Close()}, ClickOutside: true},
	)
	return nil
}

// runOn deploys to or verifies the accounts the records reach.
func (k *store) runOn(kind deploy.Kind) func(c *kit.Ctx, rs []record) tea.Cmd {
	return func(c *kit.Ctx, rs []record) tea.Cmd {
		accounts := k.reached(rs)
		if len(accounts) == 0 {
			message.Open(c, message.Info, i18n.Text("public_key.no_accounts_reached", subject(rs)), nil)
			return nil
		}
		dirty := map[client.AccountId]bool{}
		work := func(ctx context.Context, _ progress.Report) error {
			ds, err := k.cl.ListAccountsDirty(ctx)
			for _, a := range ds {
				dirty[a.Id] = true
			}
			return err
		}
		progress.New(progress.Spinner, i18n.Text("public_key.loading_accounts"), work).Open(c, func(err error) tea.Cmd {
			if err != nil {
				message.Open(c, message.Error, i18n.Text("deploy.op_list_accounts_failed", err), nil)
				return nil
			}
			deploy.Run(c, kind, k.cl, accounts, func(id client.AccountId) bool { return dirty[id] }, func() tea.Cmd { return crud.Reload(c) })
			return nil
		})
		return nil
	}
}

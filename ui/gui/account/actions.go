// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"cmp"
	"context"
	"errors"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// title is the title of the page's messages.
func title() string { return i18n.T("account.entity_plural") }

// runOn deploys to or verifies the records.
func (p *Page) runOn(kind deploy.Kind) func(*gg.Window, []record) {
	return func(w *gg.Window, rs []record) {
		dirty := make(map[client.AccountId]bool, len(rs))
		for _, r := range rs {
			dirty[r.account.Id] = r.dirty
		}
		deploy.Run(w, kind, p.cl, accounts(rs), func(id client.AccountId) bool { return dirty[id] }, p.list.Reload)
	}
}

// rotate rotates the system key on every record, see [deploy.Rotate].
func (p *Page) rotate(w *gg.Window, rs []record) {
	deploy.Rotate(w, p.cl, accounts(rs), p.list.Reload)
}

// setActive activates or deactivates the records that are not yet so.
func (p *Page) setActive(active bool) func(*gg.Window, []record) {
	return func(w *gg.Window, rs []record) {
		var todo []client.AccountId
		for _, r := range rs {
			if r.account.IsActive != active {
				todo = append(todo, r.account.Id)
			}
		}
		if len(todo) == 0 {
			kit.Message(w, title(), i18n.T("crud.nothing_to_change"))
			return
		}
		kit.Go(w, func(ctx context.Context) error {
			return p.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
				for _, id := range todo {
					if _, err := cl.SetAccountActive(ctx, id, active); err != nil {
						return err
					}
				}
				return nil
			})
		}, func(w *gg.Window, err error) {
			if err != nil {
				kit.Error(w, title(), errors.New(i18n.T("account.active_failed", err.Error())))
			}
			p.list.Reload(w)
		})
	}
}

// probe tests the record's host with temporary keys and shows what it found.
// The client asks before the test through the run's requester.
func (p *Page) probe(w *gg.Window, r record) {
	var info []client.HostInfo
	op := client.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
		var err error
		info, err = p.cl.ProbeAccount(ctx, ur, pc, id)
		return err
	})
	run.Open(w, i18n.T("account.probe.running", r.account.String()), op, []client.Account{r.account}, func(w *gg.Window, res run.Result) {
		p.list.Reload(w)
		if res.Err == nil && !res.Cancelled && len(res.Failed) == 0 {
			lines := []string{i18n.T("account.probe.done", r.account.String()), ""}
			lines = append(lines, client.HostInfoLines(info)...)
			kit.Message(w, i18n.T("account.btn_probe"), strings.Join(lines, "\n"))
		}
	})
}

// confirmDecommission asks before deleting accounts: Keymaster's key and
// header are removed from each host first.
func (p *Page) confirmDecommission(w *gg.Window, rs []record) {
	label := []string{i18n.T("account.decommission.btn_delete")}
	if len(rs) == 1 {
		a := rs[0].account
		kit.Choose(w, i18n.T("crud.delete"), i18n.T("account.decommission.confirm", a.String()), label,
			func(w *gg.Window, _ int) { p.decommission(w, a) })
		return
	}
	kit.Choose(w, i18n.T("crud.delete"), i18n.T("account.decommission.confirm_many", len(rs)), label,
		func(w *gg.Window, _ int) { p.decommissionMany(w, rs) })
}

func (p *Page) decommission(w *gg.Window, a client.Account) {
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		return p.cl.DecommissionAccount(ctx, ur, pc, a.Id, false)
	}
	run.OpenSingle(w, i18n.T("account.decommission.running", a.String()), a.String(), op, func(w *gg.Window, res run.Result) {
		p.list.Reload(w)
		switch {
		case res.Cancelled:
			kit.Message(w, title(), i18n.T("deploy.op_cancelled"))
		case res.Err != nil:
			p.offerDeleteAnyway(w, i18n.T("account.decommission.failed", a.String(), res.Err), a.Id)
		}
	})
}

func (p *Page) decommissionMany(w *gg.Window, rs []record) {
	op := client.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
		return p.cl.DecommissionAccount(ctx, ur, pc, id, false)
	})
	run.Open(w, i18n.T("account.decommission.running_many"), op, accounts(rs), func(w *gg.Window, res run.Result) {
		p.list.Reload(w)
		if len(res.Failed) > 0 && !res.Cancelled {
			p.offerDeleteAnyway(w, i18n.T("account.decommission.failed_many", len(res.Failed)), res.Failed...)
		}
	})
}

// offerDeleteAnyway deletes accounts whose hosts could not be cleaned up,
// if the user wants to.
func (p *Page) offerDeleteAnyway(w *gg.Window, question string, ids ...client.AccountId) {
	kit.Choose(w, i18n.T("crud.delete"), question, []string{i18n.T("account.decommission.btn_anyway")}, func(w *gg.Window, _ int) {
		kit.Go(w, func(ctx context.Context) error { return p.cl.DeleteAccounts(ctx, ids...) }, func(w *gg.Window, err error) {
			if err != nil {
				kit.Error(w, i18n.T("crud.delete"), errors.New(i18n.T("crud.error_deleting", title(), err.Error())))
			}
			p.list.Reload(w)
		})
	})
}

// confirmTransfer asks before handing an account to another instance.
func (p *Page) confirmTransfer(w *gg.Window, r record) {
	a := r.account
	kit.Choose(w, i18n.T("account.btn_transfer"), i18n.T("account.transfer.prepare", a.String()),
		[]string{i18n.T("account.transfer.start")}, func(w *gg.Window, _ int) { p.transfer(w, a) })
}

// transfer installs a transfer key and hands it to the user in the run
// dialog; the account is deactivated once they took it.
func (p *Page) transfer(w *gg.Window, a client.Account) {
	copyKey := func(key string) error {
		w.QueueCommand(func(w *gg.Window) { w.SetClipboard(key) })
		return nil
	}
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		return p.cl.CreateAccountTransfer(ctx, ur, pc, a.Id, client.DefaultTransferTTL, &client.Handover{ur, a, copyKey})
	}
	run.OpenSingle(w, i18n.T("account.transfer.running", a.String()), a.String(), op, func(w *gg.Window, res run.Result) {
		p.list.Reload(w)
		t := i18n.T("account.btn_transfer")
		switch {
		case errors.Is(res.Err, client.ErrTransferRefused):
			kit.Message(w, t, i18n.T("account.transfer.refused"))
		case res.Cancelled:
			kit.Message(w, t, i18n.T("deploy.op_cancelled"))
		case res.Err != nil:
			kit.Error(w, t, errors.New(i18n.T("account.transfer.failed", res.Err)))
		default:
			kit.Message(w, t, i18n.T("account.transfer.done", a.String()))
		}
	})
}

// via is the rules a key comes from, "rule 3", each with its own expiry if
// it has one.
func via(a client.Access) string {
	parts := make([]string, len(a.Via))
	for i, v := range a.Via {
		s := i18n.T("account.via_rule", v.Rule)
		if !v.ExpiresAt.IsZero() {
			s += " (" + form.FormatTime(v.ExpiresAt) + ")"
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

func accessTable() *table.Table[client.Access] {
	return table.New("account_access", func(a client.Access) string { return a.PublicKey.Algorithm + " " + a.PublicKey.Data },
		table.Column[client.Access]{ID: "comment", Title: i18n.T("public_key.col_comment"), Text: func(a client.Access) string { return a.PublicKey.Comment }},
		table.Column[client.Access]{ID: "algorithm", Title: i18n.T("public_key.col_algorithm"), Text: func(a client.Access) string { return a.PublicKey.Algorithm }},
		table.Column[client.Access]{ID: "tags", Title: i18n.T("tags.col"), Text: func(a client.Access) string { return strings.Join(a.PublicKey.Tags, ", ") }},
		table.Column[client.Access]{ID: "expires", Title: i18n.T("rules.col_expires_at"), Text: func(a client.Access) string {
			return cmp.Or(form.FormatTime(a.ExpiresAt), i18n.T("crud.never"))
		}},
		table.Column[client.Access]{ID: "via", Title: i18n.T("account.col_via"), Text: via, Width: 260},
	).QuickFilter(i18n.T("crud.search_placeholder"))
}

// showAccess shows the keys that reach the account now and why: the rules
// each one comes through.
func (p *Page) showAccess(w *gg.Window, r record) {
	t := accessTable().MaxHeight(420)
	status := i18n.T("crud.loading", i18n.T("public_key.entity_plural"))
	ww, _ := w.WindowSize()
	width := min(860, float32(ww)-40)
	w.Dialog(gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      i18n.T("account.access_title", r.account.String()),
		Width:      width,
		FocusID:    AccessCloseID,
		CustomView: func(w *gg.Window) gg.View {
			content := []gg.View{}
			if status != "" {
				content = append(content, kit.Muted(status))
			}
			content = append(content, t.View(w), kit.Buttons(
				kit.PrimaryButton(AccessCloseID, i18n.T("crud.close"), func(w *gg.Window) { w.DialogDismiss() }),
			))
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
		},
	})
	id := r.account.Id
	kit.Load(w, func(ctx context.Context) ([]client.Access, error) { return p.cl.ListAccountAccess(ctx, id) },
		func(_ *gg.Window, access []client.Access, err error) {
			status = ""
			if err != nil {
				status = i18n.T("crud.error_loading", i18n.T("public_key.entity_plural"), err)
			}
			t.SetItems(access)
		})
}

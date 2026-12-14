// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/run"
)

func accounts(rs []record) []client.Account {
	as := make([]client.Account, len(rs))
	for i, r := range rs {
		as[i] = r.account
	}
	return as
}

// subject names the records in a sentence: the account, or how many.
func subject(rs []record) string {
	if len(rs) == 1 {
		return rs[0].account.String()
	}
	return fmt.Sprintf("%d %s", len(rs), i18n.T("account.entity_plural"))
}

// runOn deploys to or verifies the records.
func (s *store) runOn(kind deploy.Kind) func(c *kit.Ctx, rs []record) tea.Cmd {
	return func(c *kit.Ctx, rs []record) tea.Cmd {
		dirty := make(map[client.AccountId]bool, len(rs))
		for _, r := range rs {
			dirty[r.account.Id] = r.dirty
		}
		deploy.Run(c, kind, s.cl, accounts(rs), func(id client.AccountId) bool { return dirty[id] }, func() tea.Cmd { return crud.Reload(c) })
		return nil
	}
}

// rotateTypes are the key types a rotation can switch to; "" keeps the
// current one.
var rotateTypes = []string{"", "ed25519", "ecdsa-p384", "ecdsa-p256", "rsa", "mldsa44-ed25519"}

// rotate asks for the type of the new system key, then rotates it on every
// record, one after another.
func (s *store) rotate(c *kit.Ctx, rs []record) tea.Cmd {
	label := func(t string) string {
		if t == "" {
			return i18n.T("account.rotate.keep_type")
		}
		return t
	}
	choose.New(i18n.Text("account.rotate.type", subject(rs)), rotateTypes, label).Open(c, func(keyType string) tea.Cmd {
		op := run.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
			return s.cl.RotateAccountKey(ctx, ur, pc, id, keyType)
		})
		run.Open(c, i18n.Text("account.rotate.running"), op, accounts(rs), func(run.Result) tea.Cmd { return changed(c) })
		return nil
	})
	return nil
}

// probe tests the record's host with temporary keys and shows what it found.
// The client asks before the test through the run's requester.
func (s *store) probe(c *kit.Ctx, r record) tea.Cmd {
	var info []client.HostInfo
	op := run.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
		var err error
		info, err = s.cl.ProbeAccount(ctx, ur, pc, id)
		return err
	})
	run.Open(c, i18n.Text("account.probe.running", r.account.String()), op, []client.Account{r.account}, func(res run.Result) tea.Cmd {
		if res.Err == nil && !res.Cancelled && len(res.Failed) == 0 {
			lines := []string{i18n.T("account.probe.done", r.account.String()), ""}
			for _, i := range info {
				lines = append(lines, i18n.T("account.form.host_info_line", i.Label, i.Value))
			}
			message.Open(c, message.Info, i18n.RawText(strings.Join(lines, "\n")), nil)
		}
		return changed(c)
	})
	return nil
}

// setActive activates or deactivates the records that are not yet so.
func (s *store) setActive(active bool) func(c *kit.Ctx, rs []record) tea.Cmd {
	return func(c *kit.Ctx, rs []record) tea.Cmd {
		var todo []record
		for _, r := range rs {
			if r.account.IsActive != active {
				todo = append(todo, r)
			}
		}
		if len(todo) == 0 {
			message.Open(c, message.Info, i18n.Text("crud.nothing_to_change"), nil)
			return nil
		}
		text := "account.deactivating"
		if active {
			text = "account.activating"
		}
		work := func(ctx context.Context, _ progress.Report) error {
			return s.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
				for _, r := range todo {
					if _, err := cl.SetAccountActive(ctx, r.account.Id, active); err != nil {
						return err
					}
				}
				return nil
			})
		}
		progress.New(progress.Spinner, i18n.Text(text, subject(todo)), work).Open(c, func(err error) tea.Cmd {
			if err != nil {
				message.Open(c, message.Error, i18n.Text("account.active_failed", err.Error()), nil)
			}
			return changed(c)
		})
		return nil
	}
}

// confirmDecommission asks before deleting accounts: Keymaster's key and
// header are removed from each host first.
func (s *store) confirmDecommission(c *kit.Ctx, rs []record) tea.Cmd {
	if len(rs) == 1 {
		a := rs[0].account
		choice.Open(c, i18n.Text("account.decommission.confirm", a.String()),
			keep(),
			choice.Choice{Label: i18n.Text("account.decommission.btn_delete"), Do: func() tea.Cmd { return s.decommission(c, a) }},
		)
		return nil
	}
	choice.Open(c, i18n.Text("account.decommission.confirm_many", len(rs)),
		keep(),
		choice.Choice{Label: i18n.Text("account.decommission.btn_delete"), Do: func() tea.Cmd { return s.decommissionMany(c, rs) }},
	)
	return nil
}

func (s *store) decommissionMany(c *kit.Ctx, rs []record) tea.Cmd {
	op := run.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
		return s.cl.DecommissionAccount(ctx, ur, pc, id, false)
	})
	run.Open(c, i18n.Text("account.decommission.running_many"), op, accounts(rs), func(res run.Result) tea.Cmd {
		if len(res.Failed) > 0 && !res.Cancelled {
			s.offerDeleteManyAnyway(c, res.Failed)
		}
		return changed(c)
	})
	return nil
}

// offerDeleteManyAnyway deletes the accounts whose hosts could not be
// cleaned up, if the user wants to.
func (s *store) offerDeleteManyAnyway(c *kit.Ctx, failed []client.AccountId) {
	deleteAnyway := func() tea.Cmd {
		work := func(ctx context.Context, _ progress.Report) error { return s.cl.DeleteAccounts(ctx, failed...) }
		progress.New(progress.Spinner, i18n.Text("crud.deleting_many", len(failed), i18n.Text("account.entity_plural")), work).
			Open(c, func(err error) tea.Cmd {
				if err != nil {
					message.Open(c, message.Error, i18n.Text("crud.error_deleting", i18n.Text("account.entity_plural"), err.Error()), nil)
				}
				return changed(c)
			})
		return nil
	}
	choice.Open(c, i18n.Text("account.decommission.failed_many", len(failed)),
		keep(),
		choice.Choice{Label: i18n.Text("account.decommission.btn_anyway"), Do: deleteAnyway},
	)
}

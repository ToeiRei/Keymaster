// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/components/router"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/linkselect"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/tablecontroll"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/views/linkpublickey"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

type recordT = struct {
	publicKey                client.PublicKey
	activeLinkCount          int
	activeLinkedAccountCount int
	totalLinkCount           int
	totalLinkedAccountCount  int
}

type recordCreateT = struct {
	Algorithm   string `form:"algorithm"`
	Data        string `form:"data"`
	Comment     string `form:"comment"`
	Description string `form:"description"`
	IsGlobal    bool   `form:"is_global"`
	ExpiresAt   string `form:"expires_at"`
}

type recordUpdateT struct {
	Comment     string `form:"comment"`
	Description string `form:"description"`
	IsGlobal    bool   `form:"is_global"`
	ExpiresAt   string `form:"expires_at"`
}

type recordIdT = client.PublicKeyId

type filterT = struct{}

type importForm struct {
	Key string `form:"key"`
}

type importMsg struct {
	data      string
	algorithm string
	comment   string
}

// isExpired mirrors the client: a zero expiry never expires.
func isExpired(expiresAt time.Time, now time.Time) bool {
	return !expiresAt.IsZero() && now.After(expiresAt)
}

// publicKeyToRecord counts from the key's links alone, as the client's
// ListLinksForPublicKey and ListAccountsLinkedToPublicKey would. accountCount is
// the number of all accounts; it is only read for global keys.
func publicKeyToRecord(ctx context.Context, c client.Client, publicKey client.PublicKey, accountCount int) (recordT, error) {
	links, err := c.ListLinksForPublicKey(ctx, publicKey.Id, true)
	if err != nil {
		return recordT{}, err
	}

	now := time.Now()
	activeLinkCount := 0
	for _, link := range links {
		if !isExpired(link.ExpiresAt, now) {
			activeLinkCount++
		}
	}

	// a link names one account, so a non global key reaches one account per link
	record := recordT{publicKey, activeLinkCount, activeLinkCount, len(links), len(links)}
	if publicKey.IsGlobal {
		// a global key reaches every account while the key itself is not expired
		record.totalLinkedAccountCount = accountCount
		record.activeLinkedAccountCount = 0
		if !isExpired(publicKey.ExpiresAt, now) {
			record.activeLinkedAccountCount = accountCount
		}
	}
	return record, nil
}

// loadRecord builds the record of a single key, reading the accounts only when
// the key is global.
func loadRecord(ctx context.Context, c client.Client, publicKey client.PublicKey) (recordT, error) {
	accountCount := 0
	if publicKey.IsGlobal {
		accounts, err := c.ListAccounts(ctx)
		if err != nil {
			return recordT{}, err
		}
		accountCount = len(accounts)
	}
	return publicKeyToRecord(ctx, c, publicKey, accountCount)
}

// listRecords reads the accounts once for all keys instead of once per key.
func listRecords(ctx context.Context, c client.Client) ([]recordT, error) {
	publicKeys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}

	accountCount := 0
	if slices.ContainsFunc(publicKeys, func(publicKey client.PublicKey) bool { return publicKey.IsGlobal }) {
		accounts, err := c.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		accountCount = len(accounts)
	}

	return slicest.MapX(publicKeys, func(publicKey client.PublicKey) (recordT, error) {
		return publicKeyToRecord(ctx, c, publicKey, accountCount)
	})
}

func NewCrud(c client.Client, rc router.Controll) *crud.Crud[recordT, recordCreateT, recordUpdateT, recordIdT, filterT] {
	return crud.New(
		crud.Texts{
			EntityNameSingular: i18n.Text("public_key.entity_singular"),
			EntityNamePlural:   i18n.Text("public_key.entity_plural"),
		},

		func(record recordT) recordIdT { return record.publicKey.Id },
		func(ctx context.Context, filter filterT) ([]recordT, error) {
			return listRecords(ctx, c)
		},
		func(ctx context.Context, id recordIdT) (recordT, error) {
			publicKey, err := c.GetPublicKey(ctx, id)
			if err != nil {
				return recordT{}, err
			}

			return loadRecord(ctx, c, publicKey)
		},
		func(ctx context.Context, recordCreate recordCreateT) (recordT, error) {
			var record recordT
			err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
				expiresAt, err := util.ParseTime(recordCreate.ExpiresAt)
				if err != nil {
					return err
				}

				publicKey, err := c.CreatePublicKey(
					ctx,
					recordCreate.Algorithm+" "+recordCreate.Data,
					recordCreate.Comment,
					recordCreate.Description,
					recordCreate.IsGlobal,
					expiresAt,
				)
				if err != nil {
					return err
				}

				record, err = loadRecord(ctx, c, publicKey)
				return err
			})
			return record, err
		},
		func(ctx context.Context, id recordIdT, recordCreate recordUpdateT) (recordT, error) {
			var record recordT
			err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
				expiresAt, err := util.ParseTime(recordCreate.ExpiresAt)
				if err != nil {
					return err
				}

				publicKey, err := c.UpdatePublicKey(
					ctx,
					id,
					recordCreate.Comment,
					recordCreate.Description,
					recordCreate.IsGlobal,
					expiresAt,
				)
				if err != nil {
					return err
				}

				record, err = loadRecord(ctx, c, publicKey)
				return err
			})
			return record, err
		},
		func(ctx context.Context, id recordIdT) error {
			return c.DeletePublicKeys(ctx, id)
		},

		tablecontroll.New(tablecontroll.Columns[recordT]{
			{Title: i18n.Text("public_key.col_comment"), View: func(r recordT) string { return r.publicKey.Comment }},
			{Title: i18n.Text("public_key.col_description"), View: func(r recordT) string { return r.publicKey.Description }},
			{Title: i18n.Text("public_key.col_global"), View: func(r recordT) string {
				if r.publicKey.IsGlobal {
					return "✓"
				}
				return ""
			}},
			{Title: i18n.Text("public_key.col_expires_at"), View: func(r recordT) string { return util.RenderExpiry(r.publicKey.ExpiresAt) }},
			{Title: i18n.Text("public_key.col_algorithm"), View: func(r recordT) string { return r.publicKey.Algorithm }},
			{Title: i18n.Text("public_key.col_links"), View: func(r recordT) string {
				return fmt.Sprintf("%d/%d", r.activeLinkCount, r.totalLinkCount)
			}},
			{Title: i18n.Text("public_key.col_accounts"), View: func(r recordT) string {
				return fmt.Sprintf("%d/%d", r.activeLinkedAccountCount, r.totalLinkedAccountCount)
			}},
		}).RenderBubblesTable,
		func(record recordT) recordUpdateT {
			return recordUpdateT{
				record.publicKey.Comment,
				record.publicKey.Description,
				record.publicKey.IsGlobal,
				util.StringifyTimeZero(record.publicKey.ExpiresAt),
			}
		},

		func() []form.FormOpt[recordCreateT] {
			return []form.FormOpt[recordCreateT]{
				form.WithRowItem[recordCreateT]("_import", formelement.NewButton(i18n.Text("public_key.import"), formelement.WithButtonAction(func() (tea.Cmd, form.Action) {
					return formpopup.Open(form.New(
						form.WithRowItem[importForm]("key", formelement.NewText(i18n.Text(""), i18n.Text(""))),
						form.WithRow(
							form.WithItem[importForm]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
								formelement.WithButtonActionCancel(),
								formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
							)),
							form.WithItem[importForm]("_import", formelement.NewButton(i18n.Text("public_key.import"), formelement.WithButtonActionSubmit())),
						),
						form.WithOnSubmit(func(result importForm, err error) (tea.Cmd, bool) {
							if err != nil {
								return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "public_key.import_error"), nil), false
							}

							var data, algorithm, comment string
							// TODO parse result.key... using this mock for now:
							{
								parts := strings.Split(result.Key, " ")

								if len(parts) < 2 || len(parts) > 3 {
									return messagepopup.Open(messagepopup.Error, i18n.Text("public_key.parse_error"), nil), false
								}

								algorithm, data = parts[0], parts[1]
								if len(parts) == 3 {
									comment = parts[2]
								}
							}

							return util.TeaMsgToCmd(importMsg{data, algorithm, comment}), true
						}),
					)), form.ActionNone
				}))),
				form.WithRowItem[recordCreateT]("comment", formelement.NewText(i18n.Text("public_key.form.comment_label"), i18n.Text("public_key.form.comment_placeholder"))),
				form.WithRowItem[recordCreateT]("description", formelement.NewText(i18n.Text("public_key.form.description_label"), i18n.Text("public_key.form.description_placeholder"))),
				form.WithRowItem[recordCreateT]("algorithm", formelement.NewText(i18n.Text("public_key.form.algorithm_label"), i18n.Text("public_key.form.algorithm_placeholder"))),
				form.WithRowItem[recordCreateT]("data", formelement.NewText(i18n.Text("public_key.form.data_label"), i18n.Text("public_key.form.data_placeholder"))),
				form.WithRowItem[recordCreateT]("is_global", formelement.NewCheckbox(i18n.Text("public_key.form.global_label"))),
				form.WithRowItem[recordCreateT]("expires_at", formelement.NewText(i18n.Text("public_key.form.expires_at_label"), i18n.Text("public_key.form.expires_at_placeholder"))),
			}
		},
		func() []form.FormOpt[recordUpdateT] {
			return []form.FormOpt[recordUpdateT]{
				form.WithRowItem[recordUpdateT]("comment", formelement.NewText(i18n.Text("public_key.form.comment_label"), i18n.Text("public_key.form.comment_placeholder"))),
				form.WithRowItem[recordUpdateT]("description", formelement.NewText(i18n.Text("public_key.form.description_label"), i18n.Text("public_key.form.description_placeholder"))),
				form.WithRowItem[recordUpdateT]("is_global", formelement.NewCheckbox(i18n.Text("public_key.form.global_label"))),
				form.WithRowItem[recordUpdateT]("expires_at", formelement.NewText(i18n.Text("public_key.form.expires_at_label"), i18n.Text("public_key.form.expires_at_placeholder"))),
			}
		},

		rc,

		crud.WithListDuplicateAction[recordT, recordCreateT, recordUpdateT, recordIdT, filterT](func(record recordT) recordCreateT {
			return recordCreateT{
				record.publicKey.Algorithm,
				record.publicKey.Data,
				record.publicKey.Comment,
				record.publicKey.Description,
				record.publicKey.IsGlobal,
				util.StringifyTimeZero(record.publicKey.ExpiresAt),
			}
		}),
		crud.WithListAction(
			func(ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) tea.Cmd {
				if ctx.SelectedRecord == nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("crud.select_generic", ctx.Crud.Texts.EntityNameSingular), nil)
				}

				publicKey := ctx.SelectedRecord.publicKey
				return linkselect.Open(
					i18n.Text("link_select.hosts_title", publicKey.Comment),
					i18n.Text("link_select.hosts_intro"),
					func(ctx context.Context) ([]linkselect.Option, error) {
						accounts, err := c.ListAccounts(ctx)
						if err != nil {
							return nil, err
						}
						links, err := c.ListLinksForPublicKey(ctx, publicKey.Id, true)
						if err != nil {
							return nil, err
						}
						linked := map[client.AccountId]bool{}
						for _, link := range links {
							linked[link.AccountId] = true
						}
						return slicest.Map(accounts, func(account client.Account) linkselect.Option {
							return linkselect.Option{ID: int(account.Id), Label: account.String(), Linked: linked[account.Id]}
						}), nil
					},
					func(ctx context.Context, add, remove []int) error {
						return setAccounts(ctx, c, publicKey.Id, add, remove)
					},
					util.TeaMsgToCmd(crud.CreateMsgCreated[recordT]{}),
				)
			},
			key.NewBinding(
				key.WithKeys("h"),
				key.WithHelp("h", i18n.T("keys.hosts")),
			),
		),
		crud.WithListAction(
			func(ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) tea.Cmd {
				if ctx.SelectedRecord == nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("crud.select_generic", ctx.Crud.Texts.EntityNameSingular), nil)
				}

				ctx.Crud.ReloadOnNextFocus = true
				return linkpublickey.NewCrud(c, rc, ctx.SelectedRecord.publicKey).OpenList()
			},
			key.NewBinding(
				key.WithKeys("l"),
				key.WithHelp("l", i18n.T("keys.links")),
			),
		),
		crud.WithCreateMsgInterceptor(func(msg tea.Msg, ctx crud.CreateMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) (tea.Cmd, bool) {
			if msg, ok := msg.(importMsg); ok {
				// apply import popup result to form
				data, _ := ctx.Form.Get()
				data.Data = msg.data
				data.Algorithm = msg.algorithm
				if msg.comment != "" {
					data.Comment = msg.comment
				}
				_ = ctx.Form.Set(data)
				return nil, true
			}
			return nil, false
		}),
		crud.WithListReloadAfterChange[recordT, recordCreateT, recordUpdateT, recordIdT, filterT](true),
	)
}

// setAccounts links key to the accounts add, never expiring, and unlinks it
// from remove; its other links stay, with their expiry.
func setAccounts(ctx context.Context, c client.Client, key client.PublicKeyId, add, remove []int) error {
	return c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
		links, err := c.ListLinksForPublicKey(ctx, key, true)
		if err != nil {
			return err
		}
		accounts := make(map[client.AccountId]time.Time, len(links)+len(add))
		for _, link := range links {
			accounts[link.AccountId] = link.ExpiresAt
		}
		for _, id := range remove {
			delete(accounts, client.AccountId(id))
		}
		for _, id := range add {
			if _, ok := accounts[client.AccountId(id)]; !ok {
				accounts[client.AccountId(id)] = time.Time{}
			}
		}
		return c.SetLinksForPublicKey(ctx, key, accounts)
	})
}

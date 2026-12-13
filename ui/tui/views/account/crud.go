// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	"github.com/toeirei/keymaster/v2/ui/tui/popups/selectpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/views/linkaccount"
	"github.com/toeirei/keymaster/v2/ui/tui/views/onboarding"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

type connectorData struct {
	Key string
	// values keyed by [connector.SecretField.Key], as CreateAccount wants them
	Secret map[string]string
}

func accountConnectorData(account client.Account) connectorData {
	values := make(map[string]string)
	if account.ConnectorSecret != nil {
		for _, field := range account.ConnectorSecret.Fields() {
			values[field.Key] = field.Value
		}
	}
	return connectorData{account.Connector, values}
}

type recordT = struct {
	account                    client.Account
	isDirty                    bool
	activeLinkCount            int
	activeLinkedPublicKeyCount int
	totalLinkCount             int
	totalLinkedPublicKeyCount  int
}

type recordCreateT = struct {
	Username    string        `form:"username"`
	Host        string        `form:"host"`
	Port        string        `form:"port"`
	Description string        `form:"description"`
	Connector   connectorData `form:"connector"`
}

type recordUpdateT = recordCreateT

type recordIdT = client.AccountId

type filterT = struct{}

// isExpired mirrors the client: a zero expiry never expires.
func isExpired(expiresAt time.Time, now time.Time) bool {
	return !expiresAt.IsZero() && now.After(expiresAt)
}

// accountToRecord counts from the account's links and all keys, as the client's
// ListLinksForAccount and ListPublicKeysLinkedToAccount would.
func accountToRecord(ctx context.Context, c client.Client, account client.Account, publicKeys []client.PublicKey) (recordT, error) {
	links, err := c.ListLinksForAccount(ctx, account.Id, true)
	if err != nil {
		return recordT{}, err
	}

	isDirty, err := c.IsAccountDirty(ctx, account)
	if err != nil {
		return recordT{}, err
	}

	now := time.Now()
	activeLinkCount := 0
	// linked keys, true when at least one of their links is not expired
	linkedActive := make(map[client.PublicKeyId]bool, len(links))
	for _, link := range links {
		active := !isExpired(link.ExpiresAt, now)
		if active {
			activeLinkCount++
		}
		linkedActive[link.PublicKeyId] = linkedActive[link.PublicKeyId] || active
	}

	// A global key counts while it is not expired, a linked key while its link
	// is not; the expiry of a linked key itself does not matter.
	activePublicKeyCount, totalPublicKeyCount := 0, 0
	for _, publicKey := range publicKeys {
		active, linked := linkedActive[publicKey.Id]
		if publicKey.IsGlobal || linked {
			totalPublicKeyCount++
		}
		if active || (publicKey.IsGlobal && !isExpired(publicKey.ExpiresAt, now)) {
			activePublicKeyCount++
		}
	}

	return recordT{
		account,
		isDirty,
		activeLinkCount,
		activePublicKeyCount,
		len(links),
		totalPublicKeyCount,
	}, nil
}

// loadRecord builds the record of a single account.
func loadRecord(ctx context.Context, c client.Client, account client.Account) (recordT, error) {
	publicKeys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return recordT{}, err
	}
	return accountToRecord(ctx, c, account, publicKeys)
}

// listRecords reads the keys once for all accounts instead of twice per account.
func listRecords(ctx context.Context, c client.Client) ([]recordT, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	var publicKeys []client.PublicKey
	if len(accounts) > 0 {
		publicKeys, err = c.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
	}

	return slicest.MapX(accounts, func(account client.Account) (recordT, error) {
		return accountToRecord(ctx, c, account, publicKeys)
	})
}

// secretFormValues returns the values the secret form should open on. Picking the
// connector the account already uses keeps what it holds; switching to another one
// starts from that connector's template. The current values are overlaid rather
// than substituted, so a field the connector has since added keeps its template
// default, and one it no longer declares is dropped.
func secretFormValues(secretFields []client.SecretField, connectorKey string, current connectorData) map[string]string {
	values := make(map[string]string, len(secretFields))
	for _, secretField := range secretFields {
		values[secretField.Key] = secretField.Value
	}

	if connectorKey != current.Key {
		return values
	}

	for key, value := range current.Secret {
		if _, declared := values[key]; declared {
			values[key] = value
		}
	}
	return values
}

func formRows[T any](c client.Client) []form.FormOpt[T] {
	return []form.FormOpt[T]{
		form.WithRowItem[T]("username", formelement.NewText(i18n.Text("account.form.username_label"), i18n.Text("account.form.username_placeholder"))),
		form.WithRowItem[T]("host", formelement.NewText(i18n.Text("account.form.host_label"), i18n.Text("account.form.host_placeholder"))),
		form.WithRowItem[T]("port", formelement.NewText(i18n.Text("account.form.port_label"), i18n.Text("account.form.port_placeholder"))),
		form.WithRowItem[T]("description", formelement.NewText(i18n.Text("account.form.description_label"), i18n.Text("account.form.description_placeholder"))),
		form.WithRowItem[T]("connector", formelement.NewPopup(i18n.Text("account.form.connector_label"),
			func(current connectorData, returnValue func(value connectorData) tea.Cmd) tea.Cmd {
				return selectpopup.Open(
					i18n.Text("account.select_connector"),
					func(ctx context.Context) ([]string, error) { return c.ListConnectorKeys(ctx) },
					func(connectorKey string) tea.Cmd {
						secretFields, err := c.ConnectorSecretFields(connectorKey)
						if err != nil {
							return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "errors.account.connector_secret_fields", connectorKey), nil)
						}

						// the secret fields are only known at runtime, so the form
						// is modelled as a map keyed by SecretField.Key
						formOpts := slicest.Map(secretFields, func(secretField client.SecretField) form.FormOpt[map[string]string] {
							if secretField.Multiline {
								// A textarea has no echo mode, so a field that is both
								// multiline and masked cannot be masked. No connector
								// declares one today.
								return form.WithRowItem[map[string]string](secretField.Key, formelement.NewTextarea(secretField.Label, i18n.RawText(""), 3, 10))
							}

							textOpts := make([]formelement.TextOption, 0, 1)
							if secretField.Masked {
								textOpts = append(textOpts, formelement.WithTextEchoPassword())
							}
							return form.WithRowItem[map[string]string](secretField.Key, formelement.NewText(secretField.Label, i18n.RawText(""), textOpts...))
						})

						formOpts = append(formOpts,
							form.WithRow(
								form.WithItem[map[string]string]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
									formelement.WithButtonActionCancel(),
									formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
								)),
								form.WithItem[map[string]string]("_submit", formelement.NewButton(i18n.Text("crud.btn_save"), formelement.WithButtonActionSubmit())),
							),
							// No OnCancel: backing out just closes the popup, leaving
							// the element's current value alone, so cancelling does
							// not clear an already configured connector.
							form.WithOnSubmit(func(result map[string]string, err error) (tea.Cmd, bool) {
								if err != nil {
									return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "errors.account.connector_secret_invalid"), nil), false
								}
								return returnValue(connectorData{connectorKey, result}), true
							}),
							form.WithInitialData(secretFormValues(secretFields, connectorKey, current)),
						)

						return formpopup.Open(form.New(formOpts...))
					},
					tablecontroll.New(tablecontroll.Columns[string]{
						{Title: i18n.Text("account.col_connector"), View: func(r string) string { return r }},
					}),
				)
			},
			func(data connectorData) string {
				if data.Key == "" {
					return lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("240")).Render(i18n.T("crud.none"))
				}
				return data.Key
			},
		)),
	}
}

func NewCrud(c client.Client, rc router.Controll) *crud.Crud[recordT, recordCreateT, recordUpdateT, recordIdT, filterT] {
	return crud.New(
		crud.Texts{
			EntityNameSingular: i18n.Text("account.entity_singular"),
			EntityNamePlural:   i18n.Text("account.entity_plural"),
		},

		func(record recordT) recordIdT { return record.account.Id },
		func(ctx context.Context, filter filterT) ([]recordT, error) {
			return listRecords(ctx, c)
		},
		func(ctx context.Context, id recordIdT) (recordT, error) {
			account, err := c.GetAccount(ctx, id)
			if err != nil {
				return recordT{}, err
			}

			return loadRecord(ctx, c, account)
		},
		func(ctx context.Context, recordCreate recordCreateT) (recordT, error) {
			var record recordT
			err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
				port, err := strconv.Atoi(recordCreate.Port)
				if err != nil {
					return err
				}

				account, err := c.CreateAccount(
					ctx,
					recordCreate.Username,
					recordCreate.Host,
					port,
					recordCreate.Description,
					recordCreate.Connector.Key,
					recordCreate.Connector.Secret,
				)
				if err != nil {
					return err
				}

				record, err = loadRecord(ctx, c, account)
				return err
			})
			return record, err
		},
		func(ctx context.Context, id recordIdT, recordUpdate recordUpdateT) (recordT, error) {
			var record recordT
			err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
				port, err := strconv.Atoi(recordUpdate.Port)
				if err != nil {
					return err
				}

				account, err := c.UpdateAccount(
					ctx,
					id,
					recordUpdate.Username,
					recordUpdate.Host,
					port,
					recordUpdate.Description,
					recordUpdate.Connector.Key,
					recordUpdate.Connector.Secret,
				)
				if err != nil {
					return err
				}

				record, err = loadRecord(ctx, c, account)
				return err
			})
			return record, err
		},
		func(ctx context.Context, id recordIdT) error {
			return c.DeleteAccounts(ctx, id)
		},

		tablecontroll.New(tablecontroll.Columns[recordT]{
			{Title: i18n.Text("account.col_username"), View: func(r recordT) string { return r.account.Username }},
			{Title: i18n.Text("account.col_host"), EvictionOrder: 100, View: func(r recordT) string { return r.account.Host }},
			{Title: i18n.Text("account.col_description"), View: func(r recordT) string { return r.account.Description }},
			{Title: i18n.Text("account.col_port"), View: func(r recordT) string { return fmt.Sprint(r.account.Port) }},
			{Title: i18n.Text("account.col_connector"), View: func(r recordT) string { return r.account.Connector }},
			{Title: i18n.Text("account.col_dirty"), View: func(r recordT) string { return fmt.Sprint(r.isDirty) }},
			{Title: i18n.Text("account.col_links"), View: func(r recordT) string {
				return fmt.Sprintf("%d/%d", r.activeLinkCount, r.totalLinkCount)
			}},
			{Title: i18n.Text("account.col_public_keys"), View: func(r recordT) string {
				return fmt.Sprintf("%d/%d", r.activeLinkedPublicKeyCount, r.totalLinkedPublicKeyCount)
			}},
		}).RenderBubblesTable,
		func(record recordT) recordUpdateT {
			return recordUpdateT{
				record.account.Username,
				record.account.Host,
				fmt.Sprint(record.account.Port),
				record.account.Description,
				accountConnectorData(record.account),
			}
		},

		func() []form.FormOpt[recordCreateT] { return formRows[recordCreateT](c) },
		func() []form.FormOpt[recordUpdateT] { return formRows[recordUpdateT](c) },

		rc,

		crud.WithListDuplicateAction[recordT, recordCreateT, recordUpdateT, recordIdT, filterT](func(record recordT) recordCreateT {
			return recordCreateT{
				record.account.Username,
				record.account.Host,
				fmt.Sprint(record.account.Port),
				record.account.Description,
				accountConnectorData(record.account),
			}
		}),
		// adding an account is onboarding a host, so it replaces the plain create form
		crud.WithListMsgInterceptor(func(msg tea.Msg, ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) (tea.Cmd, bool) {
			if msg, ok := msg.(tea.KeyMsg); ok && key.Matches(msg, keys.Create()) {
				return onboarding.Open(c, util.TeaMsgToCmd(crud.CreateMsgCreated[recordT]{})), true
			}
			return nil, false
		}),
		// deleting a host retreats from it, so it replaces the plain delete
		crud.WithListMsgInterceptor(func(msg tea.Msg, ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) (tea.Cmd, bool) {
			if msg, ok := msg.(tea.KeyMsg); ok && key.Matches(msg, keys.Delete()) && ctx.SelectedRecord != nil {
				return confirmDelete(c, ctx.SelectedRecord.account, util.TeaMsgToCmd(crud.CreateMsgCreated[recordT]{})), true
			}
			return nil, false
		}),
		crud.WithListAction(
			func(ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) tea.Cmd {
				if ctx.SelectedRecord == nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("crud.select_generic", ctx.Crud.Texts.EntityNameSingular), nil)
				}
				return confirmTransfer(c, ctx.SelectedRecord.account, util.TeaMsgToCmd(crud.CreateMsgCreated[recordT]{}))
			},
			key.NewBinding(key.WithKeys("t"), key.WithHelp("t", i18n.T("account.transfer.action"))),
		),
		crud.WithListAction(
			func(ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) tea.Cmd {
				if ctx.SelectedRecord == nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("crud.select_generic", ctx.Crud.Texts.EntityNameSingular), nil)
				}

				account := ctx.SelectedRecord.account
				return linkselect.Open(
					i18n.Text("link_select.keys_title", account.String()),
					i18n.Text("link_select.keys_intro"),
					func(ctx context.Context) ([]linkselect.Option, error) {
						publicKeys, err := c.ListPublicKeys(ctx)
						if err != nil {
							return nil, err
						}
						links, err := c.ListLinksForAccount(ctx, account.Id, true)
						if err != nil {
							return nil, err
						}
						linked := map[client.PublicKeyId]bool{}
						for _, link := range links {
							linked[link.PublicKeyId] = true
						}
						// global keys reach every host anyway, so linking them is pointless
						return slicest.Map(
							slicest.Filter(publicKeys, func(publicKey client.PublicKey) bool { return !publicKey.IsGlobal }),
							func(publicKey client.PublicKey) linkselect.Option {
								label := publicKey.Comment + " (" + publicKey.Algorithm + ")"
								if publicKey.Description != "" {
									label = publicKey.Comment + " - " + publicKey.Description + " (" + publicKey.Algorithm + ")"
								}
								return linkselect.Option{
									ID:     int(publicKey.Id),
									Label:  label,
									Linked: linked[publicKey.Id],
								}
							},
						), nil
					},
					func(ctx context.Context, add, remove []int) error { return setKeys(ctx, c, account.Id, add, remove) },
					util.TeaMsgToCmd(crud.CreateMsgCreated[recordT]{}),
				)
			},
			key.NewBinding(
				key.WithKeys("p"),
				key.WithHelp("p", i18n.T("keys.public_keys")),
			),
		),
		crud.WithListAction(
			func(ctx crud.ListMsgInterceptorCtx[recordT, recordCreateT, recordUpdateT, recordIdT, filterT]) tea.Cmd {
				if ctx.SelectedRecord == nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("crud.select_generic", ctx.Crud.Texts.EntityNameSingular), nil)
				}

				ctx.Crud.ReloadOnNextFocus = true
				return linkaccount.NewCrud(c, rc, ctx.SelectedRecord.account).OpenList()
			},
			key.NewBinding(
				key.WithKeys("l"),
				key.WithHelp("l", i18n.T("keys.links")),
			),
		),
		crud.WithListReloadAfterChange[recordT, recordCreateT, recordUpdateT, recordIdT, filterT](true),
	)
}

// setKeys links account to the keys add, never expiring, and unlinks it from
// remove; its other links stay, with their expiry.
func setKeys(ctx context.Context, c client.Client, account client.AccountId, add, remove []int) error {
	return c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
		links, err := c.ListLinksForAccount(ctx, account, true)
		if err != nil {
			return err
		}
		keys := make(map[client.PublicKeyId]time.Time, len(links)+len(add))
		for _, link := range links {
			keys[link.PublicKeyId] = link.ExpiresAt
		}
		for _, id := range remove {
			delete(keys, client.PublicKeyId(id))
		}
		for _, id := range add {
			if _, ok := keys[client.PublicKeyId(id)]; !ok {
				keys[client.PublicKeyId(id)] = time.Time{}
			}
		}
		return c.SetLinksForAccount(ctx, account, keys)
	})
}

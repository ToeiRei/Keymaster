// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package content

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/components/menu"
	"github.com/toeirei/keymaster/v2/ui/tui/components/router"
	"github.com/toeirei/keymaster/v2/ui/tui/components/stack"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/tablecontroll"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/progresspopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/selectpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/views/account"
	"github.com/toeirei/keymaster/v2/ui/tui/views/auditlog"
	"github.com/toeirei/keymaster/v2/ui/tui/views/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/views/publickey"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

type langOption struct{ Code, Name string }

type Model struct {
	stack           *stack.Model
	router          *util.Model
	routerControll  router.Controll
	client          client.Client
	saveLanguage    func(code string) error
	dashboardFilter client.AuditFilter
	saveFilter      func(client.AuditFilter) error
	version         string
	databaseType    string
}

// New creates the content view. The developer "Test" menu is only added when
// test is true. Settings callbacks persist choices; nil skips saving.
func New(c client.Client, test bool, version, databaseType string, dashboardFilter client.AuditFilter, saveFilter func(client.AuditFilter) error, saveLanguage func(code string) error) *Model {
	// stack {
	// 	 menu
	//   router {
	// 	   dashboard
	// 	 }
	// }

	items := []menu.Item{
		menu.WithItem("dashboard.show", i18n.Text("menu.dashboard")),
		menu.WithItem("publickey.list", i18n.Text("menu.public_keys")),
		menu.WithItem("account.list", i18n.Text("menu.accounts")),
		menu.WithItem("auditlog.list", i18n.Text("menu.auditlog")),
		menu.WithItem("", i18n.Text("menu.deploy"),
			menu.WithItem("deploy.dirty", i18n.Text("menu.deploy_dirty")),
			menu.WithItem("deploy.all", i18n.Text("menu.deploy_all")),
			menu.WithItem("deploy.verify", i18n.Text("menu.verify_all")),
		),
		menu.WithItem("", i18n.Text("menu.settings"),
			menu.WithItem("settings.language", i18n.Text("menu.language")),
			menu.WithItem("settings.dashboard_activity", i18n.Text("settings.dashboard_activity.title")),
		),
		menu.WithItem("", i18n.Text("report.menu"),
			menu.WithItem("report.bug", i18n.Text("report.bug")),
			menu.WithItem("report.feature", i18n.Text("report.feature")),
		),
	}
	if test {
		items = append(items, menu.WithItem("", i18n.Text("Test"),
			menu.WithItem("", i18n.Text("Popup"),
				menu.WithItem("test.popup.select", i18n.Text("Select")),
				menu.WithItem("test.popup.select_with_filter", i18n.Text("Select with Filter")),
				menu.WithItem("test.popup.progress.spinner", i18n.Text("Progress Spinner")),
				menu.WithItem("test.popup.progress.bar", i18n.Text("Progress Bar")),
			),
		))
	}
	menuPtr := util.ModelPointer(menu.New(items...))
	m := &Model{client: c, dashboardFilter: dashboardFilter, saveFilter: saveFilter, saveLanguage: saveLanguage, version: version, databaseType: databaseType}
	dashboardPtr := util.ModelPointer(dashboard.New(c, &m.dashboardFilter))
	routerModel, routerControll := router.New(dashboardPtr)
	routerPtr := util.ModelPointer(routerModel)
	stackModel := stack.New(
		stack.WithOrientation(stack.Horizontal),
		stack.WithFocusNext(),
		stack.WithItem(menuPtr, menu.SizeConfig),
		stack.WithItem(routerPtr, stack.VariableSize(1)),
	)

	m.stack = stackModel
	m.router = routerPtr
	m.routerControll = routerControll
	return m
}

func (m *Model) Init() tea.Cmd {
	return m.stack.Init()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if result, ok := msg.(issueOpenResult); ok {
		return issueResultCmd(result)
	}
	// handle menu messages
	if msg, ok := msg.(menu.ItemSelected); ok {
		switch msg.Id {
		case "dashboard.show":
			return m.routerControll.Change(util.ModelPointer(dashboard.New(m.client, &m.dashboardFilter)))

		case "publickey.list":
			return publickey.NewCrud(m.client, m.routerControll).OpenList()

		case "account.list":
			return account.NewCrud(m.client, m.routerControll).OpenList()

		case "auditlog.list":
			return m.routerControll.Push(util.ModelPointer(auditlog.New(m.client, m.routerControll)))

		case "report.bug":
			return openIssue("bug", m.version, m.databaseType)

		case "report.feature":
			return openIssue("feature", m.version, m.databaseType)

		case "deploy.dirty":
			return deploy.DeployDirty(context.Background(), m.client)

		case "deploy.all":
			return deploy.DeployAll(context.Background(), m.client)

		case "deploy.verify":
			return deploy.VerifyAll(context.Background(), m.client)

		case "settings.language":
			return selectpopup.Open(
				i18n.Text("settings.language.select"),
				func(_ context.Context) ([]langOption, error) {
					locales := i18n.GetAvailableLocales()
					opts := make([]langOption, 0, len(locales))
					for code, name := range locales {
						opts = append(opts, langOption{Code: code, Name: name})
					}
					sort.Slice(opts, func(i, j int) bool { return opts[i].Code < opts[j].Code })
					return opts, nil
				},
				func(o langOption) tea.Cmd {
					i18n.SetLang(o.Code)
					if m.saveLanguage == nil {
						return nil
					}
					if err := m.saveLanguage(o.Code); err != nil {
						return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "settings.language.save_failed"), nil)
					}
					return nil
				},
				tablecontroll.New(tablecontroll.Columns[langOption]{
					{Title: i18n.Text("menu.language"), View: func(o langOption) string { return o.Name }},
				}),
			)

		case "settings.dashboard_activity":
			return selectpopup.Open(
				i18n.Text("settings.dashboard_activity.select"),
				func(_ context.Context) ([]client.AuditFilter, error) {
					return []client.AuditFilter{client.AuditAll, client.AuditNotable, client.AuditAttention}, nil
				},
				func(filter client.AuditFilter) tea.Cmd {
					if m.saveFilter != nil {
						if err := m.saveFilter(filter); err != nil {
							return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "settings.dashboard_activity.save_failed"), nil)
						}
					}
					m.dashboardFilter = filter
					return util.TeaMsgToCmd(dashboard.MsgActivityFilterChanged{})
				},
				tablecontroll.New(tablecontroll.Columns[client.AuditFilter]{
					{Title: i18n.Text("settings.dashboard_activity.title"), View: func(filter client.AuditFilter) string { return i18n.T("audit_filter." + string(filter)) }},
				}),
			)

		case "test.popup.select":
			return selectpopup.Open(
				i18n.RawText("Choose Account"),
				func(ctx context.Context) ([]client.Account, error) {
					return m.client.ListAccounts(ctx)
				},
				func(r client.Account) tea.Cmd {
					return messagepopup.Open(messagepopup.Info, i18n.RawText("You selected: "+r.String()), nil)
				},
				tablecontroll.New(tablecontroll.Columns[client.Account]{
					{Title: i18n.RawText("Username"), View: func(r client.Account) string { return r.Username }},
					{Title: i18n.RawText("Host"), View: func(r client.Account) string { return r.Host }},
					{Title: i18n.RawText("Port"), View: func(r client.Account) string { return fmt.Sprint(r.Port) }},
					{Title: i18n.RawText("Connector"), View: func(r client.Account) string { return r.Connector }},
				}),
			)

		case "test.popup.select_with_filter":
			return selectpopup.Open(
				i18n.RawText("Choose Account"),
				func(ctx context.Context) ([]client.Account, error) {
					return m.client.ListAccounts(ctx)
				},
				func(r client.Account) tea.Cmd {
					return messagepopup.Open(messagepopup.Info, i18n.RawText("You selected: "+r.String()), nil)
				},
				tablecontroll.New(tablecontroll.Columns[client.Account]{
					{Title: i18n.RawText("Username"), View: func(r client.Account) string { return r.Username }},
					{Title: i18n.RawText("Host"), View: func(r client.Account) string { return r.Host }},
					{Title: i18n.RawText("Port"), View: func(r client.Account) string { return fmt.Sprint(r.Port) }},
					{Title: i18n.RawText("Connector"), View: func(r client.Account) string { return r.Connector }},
				}),
				selectpopup.WithFilter(func(filter string, records []client.Account) []client.Account {
					return slicest.Filter(records, func(record client.Account) bool {
						return strings.Contains(record.Username, filter) ||
							strings.Contains(record.Host, filter) ||
							strings.Contains(fmt.Sprint(record.Port), filter) ||
							strings.Contains(record.Connector, filter)
					})
				}),
			)

		case "test.popup.progress.spinner":
			return progresspopup.Open(
				progresspopup.Spinner,
				i18n.RawText("Test Progress Spinner"),
				func(_ context.Context, _ progresspopup.ProgressChan) tea.Cmd {
					time.Sleep(time.Second * 2)
					return nil
				},
			)

		case "test.popup.progress.bar":
			return progresspopup.Open(
				progresspopup.Bar,
				i18n.RawText("Test Progress Bar"),
				func(_ context.Context, pc progresspopup.ProgressChan) tea.Cmd {
					for i := range 100 {
						pc <- progresspopup.Progress{
							Progress: float64(i+1) / 100,
							Status:   i18n.RawText(fmt.Sprintf("%d / 100", i+1)),
						}
						time.Sleep(time.Second / 40)
					}
					return nil
				},
			)
		}
	}

	// pass other messages to stack
	cmd1 := m.stack.Update(msg)

	// adjust the stacks focus if the potentially router changed
	var cmd2 tea.Cmd
	if router.IsRouterMsg(msg) {
		util.BorrowModelFunc(m.router, func(r *router.Model) {
			cmd2 = m.stack.SetFocus(min(len(r.GetStack())-1, 1))
		})
	}

	return tea.Sequence(cmd1, cmd2)
}

func (m *Model) View() string {
	return m.stack.View()
}

func (m *Model) Focus(parentKeyMap help.KeyMap) tea.Cmd {
	return m.stack.Focus(parentKeyMap)
}

func (m *Model) Blur() {
	m.stack.Blur()
}

// *[Model] implements [util.Model]
var _ util.Model = (*Model)(nil)

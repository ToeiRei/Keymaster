// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package onboarding adds a host: it walks the user through logging in once,
// reviewing the keys already authorized there and handing the host over.
package onboarding

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/tablecontroll"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/choicepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/selectpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

// connectorKey is the only connector offered while the others are unfinished.
const connectorKey = "ssh"

type method int

const (
	methodAgent method = iota
	methodPassword
	methodKey
	methodManual
)

type hostForm struct {
	Host        string `form:"host"`
	Port        string `form:"port"`
	User        string `form:"user"`
	Description string `form:"description"`
	Password    string `form:"password"`
	PrivateKey  string `form:"private_key"`
	Passphrase  string `form:"passphrase"`
}

// Open starts the add-host flow. The returned command opens the first popup;
// done runs once the flow has ended after a host was added (or attempted).
func Open(c client.Client, done tea.Cmd) tea.Cmd {
	type choice struct {
		label  string
		method method
	}
	return selectpopup.Open(
		i18n.Text("onboarding.method_title"),
		func(context.Context) ([]choice, error) {
			return []choice{
				{"onboarding.method_agent", methodAgent},
				{"onboarding.method_password", methodPassword},
				{"onboarding.method_key", methodKey},
				{"onboarding.method_manual", methodManual},
			}, nil
		},
		func(ch choice) tea.Cmd { return openHostForm(c, ch.method, done) },
		tablecontroll.New(tablecontroll.Columns[choice]{
			{Title: i18n.Text("onboarding.col_method"), View: func(ch choice) string { return i18n.T(ch.label) }},
		}),
	)
}

func errorPopup(err error, key string) tea.Cmd {
	return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, key), nil)
}

func openHostForm(c client.Client, m method, done tea.Cmd) tea.Cmd {
	opts := []form.FormOpt[hostForm]{
		form.WithRowItem[hostForm]("host", formelement.NewText(i18n.Text("account.form.host_label"), i18n.Text("account.form.host_placeholder"))),
		form.WithRowItem[hostForm]("port", formelement.NewText(i18n.Text("account.form.port_label"), i18n.Text("account.form.port_placeholder"))),
		form.WithRowItem[hostForm]("user", formelement.NewText(i18n.Text("account.form.username_label"), i18n.Text("account.form.username_placeholder"))),
		form.WithRowItem[hostForm]("description", formelement.NewText(i18n.Text("account.form.description_label"), i18n.Text("account.form.description_placeholder"))),
	}
	switch m {
	case methodPassword:
		opts = append(opts, form.WithRowItem[hostForm]("password", formelement.NewText(i18n.Text("onboarding.password_label"), i18n.RawText(""), formelement.WithTextEchoPassword())))
	case methodKey:
		opts = append(opts,
			form.WithRowItem[hostForm]("private_key", formelement.NewTextarea(i18n.Text("onboarding.private_key_label"), i18n.RawText(""), 3, 10)),
			form.WithRowItem[hostForm]("passphrase", formelement.NewText(i18n.Text("onboarding.passphrase_label"), i18n.RawText(""), formelement.WithTextEchoPassword())),
		)
	}
	opts = append(opts,
		form.WithRow(
			form.WithItem[hostForm]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
				formelement.WithButtonActionCancel(),
				formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
			)),
			form.WithItem[hostForm]("_submit", formelement.NewButton(i18n.Text("onboarding.btn_next"), formelement.WithButtonActionSubmit())),
		),
		form.WithInitialData(hostForm{Port: "22", User: "root"}),
		form.WithOnSubmit(func(in hostForm, err error) (tea.Cmd, bool) {
			if err != nil {
				return errorPopup(err, "onboarding.form_invalid"), false
			}
			port, err := strconv.Atoi(strings.TrimSpace(in.Port))
			host, user := strings.TrimSpace(in.Host), strings.TrimSpace(in.User)
			if err != nil || port < 1 || port > 65535 || host == "" || user == "" {
				return messagepopup.Open(messagepopup.Error, i18n.Text("onboarding.form_incomplete"), nil), false
			}
			return submitHost(c, m, in, host, port, user, strings.TrimSpace(in.Description), done)
		}),
	)
	return formpopup.Open(form.New(opts...))
}

// submitHost turns the form into credentials and starts inspecting the host.
func submitHost(c client.Client, m method, in hostForm, host string, port int, user string, description string, done tea.Cmd) (tea.Cmd, bool) {
	switch m {
	case methodAgent:
		return inspect(c, host, port, user, description, done, &client.BootstrapCredentials{UseAgent: true}), true

	case methodPassword:
		return inspect(c, host, port, user, description, done, &client.BootstrapCredentials{Password: []byte(in.Password)}), true

	case methodKey:
		return inspect(c, host, port, user, description, done, &client.BootstrapCredentials{
			PrivateKey: []byte(in.PrivateKey),
			Passphrase: []byte(in.Passphrase),
		}), true

	default:
		bootstrap, err := c.NewBootstrapKey(context.Background(), connectorKey)
		if err != nil {
			return errorPopup(err, "onboarding.bootstrap_failed"), false
		}
		return choicepopup.Open(
			i18n.Text("onboarding.manual_instructions", user, host, bootstrap.AuthorizedKey),
			choicepopup.Choices{
				{Name: i18n.Text("onboarding.btn_connect"), Cmd: func() tea.Msg {
					return inspect(c, host, port, user, description, done, &client.BootstrapCredentials{PrivateKey: bootstrap.PrivateKey})()
				}},
				{Name: i18n.Text("crud.btn_cancel"), KeyBindings: keys.KeyBindingList{keys.Cancel()}},
			},
		), true
	}
}

// inspect connects, trusts the host key and reads the keys already authorized.
func inspect(c client.Client, host string, port int, user string, description string, done tea.Cmd, credentials *client.BootstrapCredentials) tea.Cmd {
	var inspection client.HostInspection
	return deploy.RunSingle(
		context.Background(),
		i18n.Text("onboarding.inspecting", user, host),
		func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount) (err error) {
			inspection, err = c.InspectHost(ctx, requester, progress, connectorKey, host, port, user, credentials)
			return err
		},
		func(err error, cancelled bool) tea.Cmd {
			if err != nil {
				if cancelled {
					return messagepopup.Open(messagepopup.Warning, i18n.Text("deploy.op_cancelled"), nil)
				}
				return errorPopup(err, "onboarding.inspect_failed")
			}
			return reviewKeys(c, inspection, description, done)
		},
	)
}

func keyLabel(key client.PublicKey) string {
	tail := key.Data
	if len(tail) > 8 {
		tail = tail[len(tail)-8:]
	}
	return strings.TrimSpace(fmt.Sprintf("%s …%s %s", key.Algorithm, tail, key.Comment))
}

// reviewKeys lets the user choose which existing keys stay: it is a takeover,
// so nobody should be locked out unintentionally.
func reviewKeys(c client.Client, inspection client.HostInspection, description string, done tea.Cmd) tea.Cmd {
	type selection = map[string]bool
	rowId := func(i int) string { return "key_" + strconv.Itoa(i) }

	var opts []form.FormOpt[selection]
	initial := selection{}

	message := i18n.Text("onboarding.review_none")
	if len(inspection.Keys) > 0 {
		message = i18n.Text("onboarding.review_keys")
	}
	opts = append(opts, form.WithRowItem[selection]("_message", formelement.NewLabel(message)))
	for i, key := range inspection.Keys {
		opts = append(opts, form.WithRowItem[selection](rowId(i), formelement.NewCheckbox(i18n.RawText(keyLabel(key)))))
		initial[rowId(i)] = true
	}
	if len(inspection.Skipped) > 0 {
		opts = append(opts, form.WithRowItem[selection]("_skipped", formelement.NewLabel(
			i18n.Text("onboarding.review_skipped", len(inspection.Skipped), strings.Join(inspection.Skipped, "\n")),
		)))
	}

	opts = append(opts,
		form.WithRow(
			form.WithItem[selection]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"),
				formelement.WithButtonActionCancel(),
				formelement.WithButtonGlobalKeyBindings(keys.Cancel()),
			)),
			form.WithItem[selection]("_submit", formelement.NewButton(i18n.Text("onboarding.btn_add"), formelement.WithButtonActionSubmit())),
		),
		form.WithInitialData(initial),
		form.WithOnCancel[selection](func() tea.Cmd {
			c.CancelOnboarding(inspection.Id)
			return nil
		}),
		form.WithOnSubmit(func(in selection, err error) (tea.Cmd, bool) {
			if err != nil {
				return errorPopup(err, "onboarding.form_invalid"), false
			}
			var selected []int
			for i := range inspection.Keys {
				if in[rowId(i)] {
					selected = append(selected, i)
				}
			}
			return finish(c, inspection.Id, description, selected, done), true
		}),
	)
	return formpopup.Open(form.New(opts...))
}

// finish writes the managed authorized_keys and records the host.
func finish(c client.Client, id client.OnboardingId, description string, selected []int, reload tea.Cmd) tea.Cmd {
	var account client.Account
	return deploy.RunSingle(
		context.Background(),
		i18n.Text("onboarding.finishing"),
		func(ctx context.Context, _ client.UserRequester, progress chan<- client.ProgressAccount) (err error) {
			account, err = c.OnboardAccount(ctx, progress, id, description, selected)
			return err
		},
		func(err error, cancelled bool) tea.Cmd {
			if err != nil {
				c.CancelOnboarding(id)
				if cancelled {
					return messagepopup.Open(messagepopup.Warning, i18n.Text("deploy.op_cancelled"), reload)
				}
				return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "onboarding.finish_failed"), reload)
			}
			return messagepopup.Open(messagepopup.Success, i18n.Text("onboarding.done", account.String()), reload)
		},
	)
}

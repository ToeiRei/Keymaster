// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"cmp"
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// connectorData is the connector and its secret, keyed by
// [client.SecretField.Key]. A stored credential is not in it: left empty, it
// is kept by EditAccount.
type connectorData struct {
	Key    string
	Secret map[string]string
	Stored storedSecret
}

// storedSecret names the credentials the account has, and the connector they
// belong to.
type storedSecret struct {
	Connector string
	Kept      map[string]bool
}

type updateData struct {
	Username    string        `form:"username"`
	Host        string        `form:"host"`
	Port        int           `form:"port"`
	Description string        `form:"description"`
	Connector   connectorData `form:"connector"`
	Tags        []string      `form:"tags"`
}

func toUpdate(r record) updateData {
	a := r.account
	return updateData{a.Username, a.Host, a.Port, a.Description, connectorData{a.Connector, client.SecretValues(a.ConnectorSecret), storedSecret{a.Connector, client.SecretKept(a.ConnectorSecret)}}, a.Tags}
}

// hold reserves the account of r for its editor.
func (s *store) hold(ctx context.Context, r record) (record, func(), error) {
	a, release, err := client.HoldAccount(ctx, s.cl, r.account.Id)
	r.account = a
	return r, release, err
}

func (s *store) rows() []form.Part {
	return []form.Part{
		form.NewText("username", i18n.Text("account.form.username_label")).Required(),
		form.NewText("host", i18n.Text("account.form.host_label")).Required(),
		form.NewNumber("port", i18n.Text("account.form.port_label")).Range(1, 65535).Required(),
		form.NewText("description", i18n.Text("account.form.description_label")).
			Placeholder(i18n.Text("account.form.description_placeholder")),
		form.NewPicker("connector", i18n.Text("account.form.connector_label"), s.pickConnector, func(d connectorData) string {
			return cmp.Or(d.Key, i18n.T("crud.none"))
		}),
		tags.Field("tags", &s.meta),
	}
}

// hostInfo shows read-only the version of the system key and, if there is
// any, what the connector recorded about the target at the last login.
func (s *store) hostInfo(r record) []form.Part {
	version := []form.Part{form.NewSeparator(), form.NewLabel(i18n.Text("account.form.serial", r.account.Serial))}
	info, err := s.cl.AccountHostInfo(context.Background(), r.account.Id)
	if err != nil {
		return append(version, form.NewLabel(i18n.Text("account.form.host_info_error", err)))
	}
	if len(info) == 0 {
		return version
	}
	parts := append(version, form.NewSeparator(), form.NewHeading(i18n.Text("account.form.host_info")))
	for _, i := range info {
		parts = append(parts, form.NewLabel(i18n.Text("account.form.host_info_line", i.Label, i.Value)))
	}
	return parts
}

// pickConnector picks the connector, then edits its secret.
func (s *store) pickConnector(c *kit.Ctx, current connectorData, set func(connectorData) tea.Cmd) tea.Cmd {
	connectors := s.cached()
	choose.New(i18n.Text("account.select_connector"), connectors, func(k string) string { return k }).
		Current(max(0, slices.Index(connectors, current.Key))).
		Open(c, func(k string) tea.Cmd { return s.editSecret(c, k, current, set) })
	return nil
}

// editSecret edits the secret of connector k in a popup. The fields are only
// known at runtime, so the form is a map keyed by the field keys.
func (s *store) editSecret(c *kit.Ctx, k string, current connectorData, set func(connectorData) tea.Cmd) tea.Cmd {
	fields, err := s.cl.ConnectorSecretFields(context.Background(), k)
	if err != nil {
		message.Open(c, message.Error, i18n.Text("errors.account.connector_secret_fields", k, err), nil)
		return nil
	}
	// typed before in this form, not saved yet
	var typed map[string]string
	if k == current.Key {
		typed = current.Secret
	}
	kept := func(f client.SecretField) bool {
		return f.Sensitive && typed[f.Key] != "" || k == current.Stored.Connector && current.Stored.Kept[f.Key]
	}
	parts := make([]form.Part, 0, len(fields)+1)
	for _, f := range fields {
		switch {
		case len(f.Choices) > 0:
			values := make([]string, len(f.Choices))
			labels := make(map[string]string, len(f.Choices))
			for i, choice := range f.Choices {
				values[i], labels[choice.Value] = choice.Value, choice.Label.String()
			}
			parts = append(parts, form.NewSelect(f.Key, f.Label, values, func(v string) string { return labels[v] }))
		case f.Multiline:
			area := form.NewTextArea(f.Key, f.Label).Lines(3, 10)
			if kept(f) {
				area.Placeholder(i18n.Text("account.form.secret_kept"))
			}
			parts = append(parts, area)
		default:
			text := form.NewText(f.Key, f.Label)
			if f.Masked {
				text.Password()
			}
			if kept(f) {
				text.Placeholder(i18n.Text("account.form.secret_kept"))
			}
			parts = append(parts, text)
		}
	}
	parts = append(parts, form.Row(
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
	))
	f := form.New[map[string]string](parts...).SetInitial(secretValues(fields, k, current))
	f.WindowTitle(i18n.Text("account.secret_title", k)).
		Compact().
		DiscardGuard(crud.DiscardGuard).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, secret map[string]string, err error) tea.Cmd {
			if err != nil {
				return nil
			}
			c.Close()
			// credentials typed before stay in memory, never in the form
			return set(connectorData{k, client.KeepSecret(fields, typed, secret), current.Stored})
		})
	c.Open(f)
	return nil
}

// secretValues opens the secret form: the connector's template, with the
// current values if the connector stays.
func secretValues(fields []client.SecretField, k string, current connectorData) map[string]string {
	if k != current.Key {
		return client.SecretTemplate(fields, nil)
	}
	return client.SecretTemplate(fields, current.Secret)
}

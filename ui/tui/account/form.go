// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"cmp"
	"context"
	"maps"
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
// [client.SecretField.Key] as UpdateAccount wants it.
type connectorData struct {
	Key    string
	Secret map[string]string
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
	secret := map[string]string{}
	if a.ConnectorSecret != nil {
		for _, f := range a.ConnectorSecret.Fields() {
			secret[f.Key] = f.Value
		}
	}
	return updateData{a.Username, a.Host, a.Port, a.Description, connectorData{a.Connector, secret}, a.Tags}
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

// hostInfo shows read-only what the connector recorded about the account's
// target at the last login, nothing if it recorded nothing.
func (s *store) hostInfo(r record) []form.Part {
	info, err := s.cl.AccountHostInfo(context.Background(), r.account.Id)
	if err != nil {
		return []form.Part{form.NewSeparator(), form.NewLabel(i18n.Text("account.form.host_info_error", err))}
	}
	if len(info) == 0 {
		return nil
	}
	parts := []form.Part{form.NewSeparator(), form.NewHeading(i18n.Text("account.form.host_info"))}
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
	fields, err := s.cl.ConnectorSecretFields(k)
	if err != nil {
		message.Open(c, message.Error, i18n.Text("errors.account.connector_secret_fields", k, err), nil)
		return nil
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
			parts = append(parts, form.NewTextArea(f.Key, f.Label).Lines(3, 10))
		case f.Masked:
			parts = append(parts, form.NewText(f.Key, f.Label).Password())
		default:
			parts = append(parts, form.NewText(f.Key, f.Label))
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
			return set(connectorData{k, secret})
		})
	c.Open(f)
	return nil
}

// secretValues opens the secret form: the connector's template, overlaid
// with the current values if the connector stays. A field the connector has
// added keeps its default; one it no longer declares is dropped.
func secretValues(fields []client.SecretField, k string, current connectorData) map[string]string {
	values := make(map[string]string, len(fields))
	for _, f := range fields {
		values[f.Key] = f.Value
	}
	if k == current.Key {
		for key := range maps.Keys(values) {
			if v, ok := current.Secret[key]; ok {
				values[key] = v
			}
		}
	}
	return values
}

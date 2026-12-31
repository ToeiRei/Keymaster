// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
)

// secret is the form of one connector's secret. The fields are only known
// at runtime, so the values are kept by field key.
type secret struct {
	values map[string]*string
	fields []form.Field
}

// newSecret is the secret form of connector k, filled from what is known of the
// stored secret where the connector declares the field.
func (p *Page) newSecret(k string, stored []client.SecretField) *secret {
	s := &secret{values: map[string]*string{}}
	if k == "" {
		return s
	}
	fields, err := p.cl.ConnectorSecretFields(context.Background(), k)
	if err != nil {
		msg := i18n.T("errors.account.connector_secret_fields", k, err)
		s.fields = []form.Field{form.Note(func() string { return msg })}
		return s
	}
	initial := client.SecretTemplate(fields, client.SecretValues(stored))
	kept := client.SecretKept(stored)
	for _, f := range fields {
		v := initial[f.Key]
		s.values[f.Key] = &v
		id, label := SecretID(f.Key), f.Label.String()
		switch {
		case len(f.Choices) > 0:
			options := make([]form.Option, len(f.Choices))
			for i, c := range f.Choices {
				options[i] = form.Option{Value: c.Value, Label: c.Label.String()}
			}
			s.fields = append(s.fields, form.NewSelect(id, label, &v, func() []form.Option { return options }))
		default:
			t := form.NewText(id, label, &v)
			if f.Multiline {
				t.Multiline()
			} else if f.Masked {
				t.Masked()
			}
			if kept[f.Key] {
				t.Placeholder(i18n.T("account.form.secret_kept"))
			}
			s.fields = append(s.fields, t)
		}
	}
	return s
}

func (s *secret) collect() map[string]string {
	out := make(map[string]string, len(s.values))
	for k, v := range s.values {
		out[k] = *v
	}
	return out
}

func (p *Page) connectorOptions(current string) func() []form.Option {
	return func() []form.Option {
		keys := p.knownConnectors()
		if current != "" && !slices.Contains(keys, current) {
			keys = append(slices.Clone(keys), current)
		}
		options := make([]form.Option, len(keys))
		for i, k := range keys {
			options[i] = form.Option{Value: k, Label: k}
		}
		return options
	}
}

// hostInfo is what the connector recorded about the target at the last
// login, "" if nothing.
func hostInfo(info []client.HostInfo, err error) string {
	if err != nil {
		return i18n.T("account.form.host_info_error", err)
	}
	if len(info) == 0 {
		return ""
	}
	lines := []string{i18n.T("account.form.host_info")}
	lines = append(lines, client.HostInfoLines(info)...)
	return strings.Join(lines, "\n")
}

// hold reserves the account of r for its editor.
func (p *Page) hold(ctx context.Context, r record) (record, func(), error) {
	a, release, err := client.HoldAccount(ctx, p.cl, r.account.Id)
	r.account = a
	return r, release, err
}

func (p *Page) editor(r record) *crud.Editor {
	a := r.account
	d := &client.AccountData{a.Username, a.Host, a.Port, a.Description, a.Connector, nil, a.Tags, nil}
	sec := p.newSecret(a.Connector, a.ConnectorSecret)
	info := ""
	f := form.New(
		form.NewText("account_username", i18n.T("account.form.username_label"), &d.Username).Required(),
		form.NewText("account_host", i18n.T("account.form.host_label"), &d.Host).
			Placeholder(i18n.T("account.form.host_placeholder")).Required(),
		form.Number(PortID, i18n.T("account.form.port_label"), &d.Port, 1, 65535).Required(),
		form.NewText("account_description", i18n.T("account.form.description_label"), &d.Description).
			Placeholder(i18n.T("account.form.description_placeholder")),
		form.NewSelect(ConnectorID, i18n.T("account.form.connector_label"), &d.Connector, p.connectorOptions(a.Connector)).
			Placeholder(i18n.T("account.select_connector")).Required().
			OnChange(func(k string) {
				// the stored values only fit the connector they belong to
				if k == a.Connector {
					sec = p.newSecret(k, a.ConnectorSecret)
				} else {
					sec = p.newSecret(k, nil)
				}
			}),
		form.Group(func() []form.Field { return sec.fields }),
		form.NewChoices("account_tags", i18n.T("tags.form.label"), &d.Tags, p.knownTags).Colors(p.tags.Color).
			New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")),
		form.Note(func() string { return info }),
	)
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + a.String(),
		Form:  f,
		Save: func(ctx context.Context) error {
			d.Secret = sec.collect()
			_, err := p.cl.EditAccount(ctx, a.Id, *d)
			return err
		},
		Opened: func(w *gg.Window) {
			kit.Load(w, func(ctx context.Context) ([]client.HostInfo, error) { return p.cl.AccountHostInfo(ctx, a.Id) },
				func(_ *gg.Window, hi []client.HostInfo, err error) { info = hostInfo(hi, err) })
		},
	}
}

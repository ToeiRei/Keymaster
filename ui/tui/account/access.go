// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/publickey"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// showAccess opens the keys that reach the account now and why: the rules
// each one comes through.
func (s *store) showAccess(c *kit.Ctx, r record) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	id := r.account.Id
	list := func(ctx context.Context) ([]client.Access, error) { return s.cl.ListAccountAccess(ctx, id) }
	router.Push(crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("account.access_title", r.account.String()),
		func(a client.Access) client.PublicKeyId { return a.PublicKey.Id }, list).
		Columns(accessColumns(&s.meta)...).
		Search())
	return nil
}

// via is the rules a key comes from, "rule 3", each with its own expiry if
// it has one.
func via(a client.Access) string {
	parts := make([]string, len(a.Via))
	for i, v := range a.Via {
		p := i18n.T("account.via_rule", v.Rule)
		if !v.ExpiresAt.IsZero() {
			p += " (" + widget.FormatTime(v.ExpiresAt) + ")"
		}
		parts[i] = p
	}
	return strings.Join(parts, ", ")
}

func accessColumns(meta *tags.Meta) []widget.Column[client.Access] {
	return []widget.Column[client.Access]{
		widget.TextColumn(i18n.Text("public_key.col_comment"), widget.AutoWidth(), func(a client.Access) string { return a.PublicKey.Comment }),
		publickey.AlgorithmColumn(func(a client.Access) string { return a.PublicKey.Algorithm }),
		tags.Column(meta, func(a client.Access) []string { return a.PublicKey.Tags }),
		widget.TextColumn(i18n.Text("rules.col_expires_at"), layout.Fit(), func(a client.Access) string { return widget.FormatTime(a.ExpiresAt) }),
		widget.TextColumn(i18n.Text("account.col_via"), widget.AutoWidth(), via),
	}
}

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
	"github.com/toeirei/keymaster/v2/ui/tui/links"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// showAccess opens the keys that reach the account now and why: the
// links and rules each one comes through.
func (s *store) showAccess(c *kit.Ctx, r record) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	id := r.account.Id
	list := func(ctx context.Context) ([]client.Access, error) { return s.cl.ListAccountAccess(ctx, id) }
	router.Push(crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("account.access_title", r.account.String()),
		func(a client.Access) client.PublicKeyId { return a.PublicKey.Id }, list).
		Columns(accessColumns()...).
		Search())
	return nil
}

// via is where a key comes from: "link" or "rule 3", each with its own
// expiry if it has one.
func via(a client.Access) string {
	parts := make([]string, len(a.Via))
	for i, v := range a.Via {
		p := i18n.T("account.via_link")
		if v.Rule != 0 {
			p = i18n.T("account.via_rule", v.Rule)
		}
		if !v.ExpiresAt.IsZero() {
			p += " (" + links.FormatTime(v.ExpiresAt) + ")"
		}
		parts[i] = p
	}
	return strings.Join(parts, ", ")
}

func accessColumns() []widget.Column[client.Access] {
	text := func(title string, width int, value func(client.Access) string) widget.Column[client.Access] {
		return widget.Column[client.Access]{i18n.Text(title), width, value, widget.CompareText(value)}
	}
	return []widget.Column[client.Access]{
		text("public_key.col_comment", 0, func(a client.Access) string { return a.PublicKey.Comment }),
		text("public_key.col_algorithm", 12, func(a client.Access) string { return a.PublicKey.Algorithm }),
		text("tags.col", 0, func(a client.Access) string { return tags.Text(a.PublicKey.Tags) }),
		text("links.col_expires", 17, func(a client.Access) string { return links.FormatTime(a.ExpiresAt) }),
		text("account.col_via", 0, via),
	}
}

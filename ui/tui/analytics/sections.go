// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// timeNow is the clock, a seam for tests.
var timeNow = time.Now

// opener lists what e counts, nil when there is nothing to list.
func opener(e stats.Entry) func(c *kit.Ctx, cl client.Client) tea.Cmd {
	switch {
	case e.Accounts != nil:
		return func(c *kit.Ctx, cl client.Client) tea.Cmd { return openAccounts(c, cl, e.Label, e.Accounts, e.Detail) }
	case e.Keys != nil:
		return func(c *kit.Ctx, cl client.Client) tea.Cmd { return openKeys(c, cl, e.Label, e.Keys) }
	}
	return nil
}

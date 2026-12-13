// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package help is the help popup: a list of help actions, posing as a menu.
package help

import (
	"fmt"
	"runtime"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

// Env is what the help actions need from the outside.
type Env struct {
	// Version and Database go into issue reports.
	Version, Database string
	OpenURL           func(url string) error
	Copy              func(text string) error
}

type entry struct {
	label fmt.Stringer
	do    func(c *kit.Ctx, env Env)
}

var entries = []entry{
	{i18n.Text("report.bug"), reportBug},
}

func Open(c *kit.Ctx, env Env) kit.LayerID {
	return choose.New(i18n.Text("menu.help"), entries, func(e entry) string { return e.label.String() }).
		Open(c, func(e entry) tea.Cmd { e.do(c, env); return nil })
}

func reportBug(c *kit.Ctx, env Env) {
	url, err := issuereport.URL("bug", env.Version, runtime.GOOS+"/"+runtime.GOARCH, env.Database)
	if err != nil {
		message.Open(c, message.Error, i18n.Text("report.failed", err), nil)
		return
	}
	OpenReport(c, url, env)
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package help is the help popup: a list of help actions, posing as a menu,
// such as the documentation, issue reports and the database page.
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
	// ShowDatabase shows the database page.
	ShowDatabase func(c *kit.Ctx) tea.Cmd
}

type entry struct {
	label fmt.Stringer
	do    func(c *kit.Ctx, env Env) tea.Cmd
}

// Pages the help menu links to.
const (
	DocumentationURL = issuereport.RepoURL + "/blob/main/DOCUMENTATION.md"
	FAQURL           = issuereport.RepoURL + "/blob/main/FAQ.md"
)

func Open(c *kit.Ctx, env Env) kit.LayerID {
	entries := []entry{
		{i18n.Text("help.docs"), openPage(DocumentationURL, "help.docs")},
		{i18n.Text("help.faq"), openPage(FAQURL, "help.faq")},
		{i18n.Text("report.bug"), reportIssue("bug")},
		{i18n.Text("report.feature"), reportIssue("feature")},
	}
	if env.ShowDatabase != nil {
		entries = append(entries, entry{i18n.Text("help.database"), func(c *kit.Ctx, env Env) tea.Cmd { return env.ShowDatabase(c) }})
	}
	return choose.New(i18n.Text("menu.help"), entries, func(e entry) string { return e.label.String() }).
		Open(c, func(e entry) tea.Cmd { return e.do(c, env) })
}

// pageTexts words a link to a page, titled by the message id title.
func pageTexts(title string) linkTexts {
	return linkTexts{title, "help.page_opening", "help.page_opened", "help.page_manual"}
}

var issueTexts = linkTexts{"report.title", "report.opening", "report.opened", "report.manual"}

// openPage shows the page at url, titled by the message id title.
func openPage(url, title string) func(c *kit.Ctx, env Env) tea.Cmd {
	return func(c *kit.Ctx, env Env) tea.Cmd {
		openLink(c, url, pageTexts(title), env)
		return nil
	}
}

// reportIssue shows a draft for an issue of kind, see [issuereport.URL].
func reportIssue(kind string) func(c *kit.Ctx, env Env) tea.Cmd {
	return func(c *kit.Ctx, env Env) tea.Cmd {
		url, err := issuereport.URL(kind, env.Version, runtime.GOOS+"/"+runtime.GOARCH, env.Database)
		if err != nil {
			message.Open(c, message.Error, i18n.Text("report.failed", err), nil)
			return nil
		}
		openLink(c, url, issueTexts, env)
		return nil
	}
}

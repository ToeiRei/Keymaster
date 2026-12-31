// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file splits the rule list into pages.

package tags

import (
	"fmt"
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// pageRules is how many rules a page has. A group with more goes on on the next
// one, below the same name.
const pageRules = 25

// IDs of the buttons that turn the page.
const (
	FirstRulesID = RulesID + "_first"
	BackRulesID  = RulesID + "_back"
	NextRulesID  = RulesID + "_next"
	LastRulesID  = RulesID + "_last"
)

// onPage are those of rules, all that are shown, on the current page. Another
// search, filter, order or grouping starts at the first one.
func (p *Rules) onPage(rules []ruleRecord) []ruleRecord {
	if of := fmt.Sprint(p.search, p.tag, p.expired, p.sortBy, p.desc, p.byAccounts); of != p.pageOf {
		p.pageOf = of
		p.turn(0)
	}
	if id := p.seek; id != 0 && !p.loading {
		p.seek = 0
		if i := slices.IndexFunc(rules, func(r ruleRecord) bool { return r.rule.Id == id }); i >= 0 && i/pageRules != p.page {
			p.turn(i / pageRules)
		}
	}
	p.page = max(0, min(p.page, (len(rules)-1)/pageRules))
	from := min(p.page*pageRules, len(rules))
	page := rules[from:min(from+pageRules, len(rules))]
	if len(page) < len(rules) {
		// what is on another page is out of sight and not to be deleted by mistake
		for id := range p.selected {
			if !slices.ContainsFunc(page, func(r ruleRecord) bool { return r.rule.Id == id }) {
				delete(p.selected, id)
			}
		}
	}
	return page
}

// turn goes to page n from its top.
func (p *Rules) turn(n int) { p.page, p.top = n, true }

// around are those of held between the first and the last of page, with the
// rules on their way out next to them.
func (p *Rules) around(held, page []ruleRecord) []ruleRecord {
	at := func(id client.RuleId) int {
		return slices.IndexFunc(held, func(r ruleRecord) bool { return r.rule.Id == id })
	}
	if len(page) == 0 {
		return nil
	}
	from, to := at(page[0].rule.Id), at(page[len(page)-1].rule.Id)
	if from < 0 || to < from {
		return page
	}
	for from > 0 && p.closing[held[from-1].rule.Id] {
		from--
	}
	for to+1 < len(held) && p.closing[held[to+1].rule.Id] {
		to++
	}
	return held[from : to+1]
}

// pager turns the pages of all rules shown; a single page has none.
func (p *Rules) pager(s *stage.Stage, room float32, all int) []gg.View {
	if all <= pageRules {
		return nil
	}
	last := (all - 1) / pageRules
	way := func(id, label string, to int) stage.Turn {
		t := stage.Turn{ID: id, Label: i18n.T(label)}
		if to = max(0, min(to, last)); to != p.page {
			t.Do = func(*gg.Window) { p.turn(to) }
		}
		return t
	}
	from := p.page * pageRules
	return []gg.View{s.Pager(room, stage.Pager{Text: i18n.T("gui.rules.range", from+1, min(from+pageRules, all), all),
		First: way(FirstRulesID, "gui.page.first", 0), Back: way(BackRulesID, "gui.page.back", p.page-1),
		Next: way(NextRulesID, "gui.page.next", p.page+1), Last: way(LastRulesID, "gui.page.last", last)})}
}

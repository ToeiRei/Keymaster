// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file handles keyboard shortcut commands for the rule list, such as
// moving and sorting.

package tags

import (
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// how far the keys go that move by more than a rule
const (
	aPage    = 10
	halfPage = aPage / 2
)

// ruleOrders are the ways to sort the rules, in the order the key goes through.
var ruleOrders = []string{"keys", "accounts", "expires"}

// Command does what a shortcut asks of the rules, like that of the other lists.
func (p *Rules) Command(w *gg.Window, c kit.Command) bool {
	switch c {
	case kit.New:
		p.create(w)
		return true
	case kit.Reload:
		p.Refresh(w)
		return true
	case kit.Search:
		return stage.FocusOn(w, crud.SearchID(RulesID))
	case kit.Edit:
		rs := p.chosen()
		if len(rs) != 1 {
			return false
		}
		p.edit(w, rs[0])
		return true
	case kit.Delete:
		rs := p.chosen()
		if len(rs) == 0 {
			return false
		}
		p.askDelete(w, rs)
		return true
	case kit.SortNext, kit.SortNextDown:
		p.sortNext(c == kit.SortNextDown)
		return true
	}
	path, rules := stage.PathOf(w, ruleList), p.onPage(p.shown())
	if path == "" || len(rules) == 0 {
		return false
	}
	at := slices.IndexFunc(rules, func(r ruleRecord) bool { return r.rule.Id == p.active })
	to := map[kit.Command]int{kit.Down: at + 1, kit.Up: at - 1, kit.PageDown: at + aPage, kit.PageUp: at - aPage,
		kit.HalfDown: at + halfPage, kit.HalfUp: at - halfPage, kit.First: 0, kit.Last: len(rules) - 1}
	if i, ok := to[c]; ok {
		stage.FocusOn(w, ruleList)
		p.moveTo(w, path, rules, i, false)
		return true
	}
	switch {
	case c == kit.SelectAll:
		stage.FocusOn(w, ruleList)
		p.choose(rules, true)
	case c == kit.Menu && at >= 0:
		r := rules[at]
		spot, ok := stage.SpotIn(w, stage.PathOf(w, ruleMoreID(r.rule.Id)), 24, 24)
		if !ok {
			// it is scrolled out of sight: its menu opens at the top of the list
			spot, _ = stage.SpotIn(w, path, 24, 40)
		}
		p.menuAt = r.rule.Id
		stage.OpenMenu(w, path, spot, p.items(r))
	default:
		return false
	}
	return true
}

// moveTo puts the cursor on rule to, or the nearest there is; with extend it
// selects up to it.
func (p *Rules) moveTo(w *gg.Window, path string, rules []ruleRecord, to int, extend bool) {
	to = max(0, min(to, len(rules)-1))
	p.pick(rules[to].rule.Id, false, extend)
	// the range of Shift keeps its start
	p.active = rules[to].rule.Id
	at := 0
	for i, g := range p.groups(rules) {
		if to -= len(g.rules); to < 0 {
			at = i
			break
		}
	}
	w.ScrollIndexIntoView(path+":"+ruleRows, at)
}

// sortNext turns the order if it is the other way, else takes the next one.
func (p *Rules) sortNext(desc bool) {
	i := slices.Index(ruleOrders, p.sortBy)
	switch {
	case i >= 0 && p.desc != desc:
		p.desc = desc
	case i+1 < len(ruleOrders):
		p.sortBy, p.desc = ruleOrders[i+1], desc
	default:
		p.sortBy, p.desc = "", false
	}
}

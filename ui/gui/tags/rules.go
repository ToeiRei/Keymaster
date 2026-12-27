// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the rule page's own controls.
const (
	RulesID   = "rules"
	KeySideID = "rule_keys"
	AccSideID = "rule_accounts"
	ExpiresID = "rule_expires"
)

// Values of a rule side in its picker: everything, a tag or one record.
const (
	sideAll = "all"
	sideTag = "tag:"
	sideId  = "id:"
)

// expiredValue is the one choice of the filter for expired rules.
const expiredValue = "expired"

type ruleRecord struct {
	rule client.Rule
	// the sides as people name them
	keyName, accountName string
	// the keys and the active accounts the rule matches now, and the expired
	// keys it names
	keys, expiredKeys, accounts int
	// why it lets nobody in and which rule allows the same, see hint
	idleText, coveredText string
}

// ruleSet is what a load of the rule page reads.
type ruleSet struct {
	records  []ruleRecord
	keys     []client.PublicKey
	accounts []client.Account
	tags     []client.Tag
	// dirty are the accounts that have yet to be deployed to
	dirty map[client.AccountId]bool
	// how many there are that a rule can reach
	validKeys, activeAccounts int
	covers                    covers
}

// Rules is the rule list: which keys (one, by tag, or all) go to which
// accounts (one, by tag, or all).
type Rules struct {
	// held are the rules with those that close because they are gone, fresh is
	// the rule just created and drawing the one whose line is being drawn
	held           []ruleRecord
	closing        map[client.RuleId]bool
	fresh, drawing client.RuleId

	cl client.Client

	// the rest is state of the frame thread
	ruleSet
	meta            Meta
	loaded, loading bool
	// opening is set while a rule is being reserved for its dialog
	opening bool
	err     error
	gen     int

	// the search and the values of the filters
	search       string
	tag, expired []string
	// the column the rules are sorted by, "" for their own order
	sortBy string
	desc   bool
	// byAccounts groups the rules by their accounts, not by their keys
	byAccounts bool
	// the selection, and the rule the keyboard is on
	selected map[client.RuleId]bool
	active   client.RuleId
	// open are the rules that show whom they let in where, layout what the
	// heights of the list were last, want the rule another page asked for
	open   map[client.RuleId]*whom
	layout [2]float32
	want   client.RuleId
	// page is the one shown, pageOf what it is a page of, top is set to show it
	// from its top and seek the rule whose page to go to
	page   int
	pageOf string
	top    bool
	seek   client.RuleId
	// the rule whose context menu is open
	menuAt client.RuleId
}

var (
	_ kit.Refresher = (*Rules)(nil)
	_ kit.Headed    = (*Rules)(nil)
	_ kit.Subtitled = (*Rules)(nil)
	_ kit.Placed    = (*Rules)(nil)
)

// NewRules is the rule page.
func NewRules(cl client.Client) *Rules {
	return &Rules{cl: cl, selected: map[client.RuleId]bool{}, open: map[client.RuleId]*whom{}}
}

// Subtitle says what a rule is.
func (p *Rules) Subtitle() string { return i18n.T("gui.rules.subtitle") }

// Actions are reload and add, in the header of the page; the blank page has
// its own button.
func (p *Rules) Actions(*gg.Window) []gg.View {
	if p.blank() {
		return nil
	}
	return []gg.View{
		kit.SymbolButton(RulesID+"_reload", stage.IconReload, i18n.T("crud.reload"), p.Refresh, kit.Shortcut(kit.Reload)),
		kit.PrimaryButton(RulesID+"_create", i18n.T("gui.rules.add"), p.create, kit.Icon(stage.IconPlus), kit.Shortcut(kit.New)),
	}
}

// Place shows the rules of a tag, opens the rule Key or starts a new one.
func (p *Rules) Place(w *gg.Window, pl kit.Place) {
	p.search, p.expired, p.tag = "", nil, slices.Clone(pl.Filters["tag"])
	clear(p.selected)
	if id, err := strconv.Atoi(pl.Key); err == nil {
		p.want = client.RuleId(id)
		p.seek = p.want
	}
	if pl.New {
		p.create(w)
	}
}

// Refresh loads the list again.
func (p *Rules) Refresh(w *gg.Window) {
	p.gen++
	gen := p.gen
	p.loading = true
	kit.Load(w, p.load, func(_ *gg.Window, set ruleSet, err error) {
		if gen != p.gen {
			return
		}
		p.loading, p.loaded, p.err = false, true, err
		if err != nil {
			return
		}
		p.leave(w, set.records)
		p.ruleSet = set
		p.meta.Set(set.tags)
		p.reopen()
		// the selection keeps what is still there
		for id := range p.selected {
			if !slices.ContainsFunc(p.records, func(r ruleRecord) bool { return r.rule.Id == id }) {
				delete(p.selected, id)
			}
		}
	})
}

// The motions of the list: rules that close because they are gone, and the
// line to a rule that is new.
const (
	rulesLeaving = "rules:leaving"
	ruleDrawn    = "rules:drawn"
)

// leave lets the rules that are not among now close softly, and draws the line
// to the one that was just created.
func (p *Rules) leave(w *gg.Window, now []ruleRecord) {
	const most = 12
	p.closing, p.held = map[client.RuleId]bool{}, slices.Clone(now)
	at := make(map[client.RuleId]bool, len(now))
	for _, r := range now {
		at[r.rule.Id] = true
	}
	after := client.RuleId(0)
	for _, r := range p.records {
		if !at[r.rule.Id] {
			// where it was: behind the one before it
			i := slices.IndexFunc(p.held, func(x ruleRecord) bool { return x.rule.Id == after })
			p.held = slices.Insert(p.held, i+1, r)
			p.closing[r.rule.Id] = true
			if len(p.closing) > most {
				p.closing = nil
				break
			}
		}
		after = r.rule.Id
	}
	stage.Begin(w, rulesLeaving)
	if p.fresh != 0 && at[p.fresh] {
		p.drawing, p.seek, p.fresh = p.fresh, p.fresh, 0
		stage.Begin(w, ruleDrawn)
	}
}

// drawn are the rules the list draws, and how much of each is there: those
// shown, and those on their way out.
func (p *Rules) drawn(w *gg.Window, rules []ruleRecord) ([]ruleRecord, func(ruleRecord) (tall, line float32)) {
	left := float32(0)
	if len(p.closing) > 0 {
		if left = 1 - stage.Move(w, rulesLeaving, 1, stage.Gone); left > 0 {
			rules = p.around(p.arranged(p.held), rules)
		} else {
			p.closing = nil
		}
	}
	line := float32(1)
	if p.drawing != 0 {
		if line = stage.Move(w, ruleDrawn, 1, stage.Drawn); line >= 1 {
			p.drawing = 0
		}
	}
	return rules, func(r ruleRecord) (float32, float32) {
		switch {
		case p.closing[r.rule.Id]:
			return left, left
		case r.rule.Id == p.drawing:
			return 1, line
		}
		return 1, 1
	}
}

// load runs off the frame thread.
func (p *Rules) load(ctx context.Context) (ruleSet, error) {
	var set ruleSet
	var err error
	if set.keys, err = p.cl.ListPublicKeys(ctx); err != nil {
		return set, err
	}
	if set.accounts, err = p.cl.ListAccounts(ctx); err != nil {
		return set, err
	}
	if set.tags, err = p.cl.ListTags(ctx); err != nil {
		return set, err
	}
	dirty, err := p.cl.ListAccountsDirty(ctx)
	if err != nil {
		return set, err
	}
	set.dirty = map[client.AccountId]bool{}
	for _, a := range dirty {
		set.dirty[a.Id] = true
	}
	rules, err := p.cl.ListRules(ctx, true)
	if err != nil {
		return set, err
	}
	now := time.Now()
	for _, k := range set.keys {
		if !client.Expired(k.ExpiresAt, now) {
			set.validKeys++
		}
	}
	for _, a := range set.accounts {
		if a.IsActive {
			set.activeAccounts++
		}
	}
	set.covers = newCovers(rules, set.keys, set.accounts, now)
	set.records = make([]ruleRecord, len(rules))
	for i, r := range rules {
		rec := ruleRecord{rule: r, keyName: KeySide(r, set.keys), accountName: AccountSide(r, set.accounts),
			keys: ruleset.MatchedKeys(set.keys, r, now), accounts: ruleset.MatchedAccounts(set.accounts, r)}
		for _, k := range set.keys {
			if client.Expired(k.ExpiresAt, now) && r.MatchesKey(k) {
				rec.expiredKeys++
			}
		}
		if rec.idleText = rec.idle(now); rec.idleText == "" && !client.Expired(r.ExpiresAt, now) {
			rec.coveredText = set.covered(r)
		}
		set.records[i] = rec
	}
	return set, nil
}

// blank reports that there are no rules yet.
func (p *Rules) blank() bool { return p.loaded && p.err == nil && len(p.records) == 0 }

// narrowed reports whether the search or a filter is on.
func (p *Rules) narrowed() bool { return p.search != "" || len(p.tag) > 0 || len(p.expired) > 0 }

func (p *Rules) clearFilters(*gg.Window) { p.search, p.tag, p.expired = "", nil, nil }

// shown are the records the search and the filters let through, sorted, and
// those that share a side together.
func (p *Rules) shown() []ruleRecord { return p.arranged(p.records) }

// arranged are those of records that the filters let through, in the order of
// the list.
func (p *Rules) arranged(records []ruleRecord) []ruleRecord {
	rules := p.sorted(records)
	first := map[string]int{}
	for i, r := range rules {
		if _, ok := first[p.share(r)]; !ok {
			first[p.share(r)] = i
		}
	}
	slices.SortStableFunc(rules, func(a, b ruleRecord) int { return first[p.share(a)] - first[p.share(b)] })
	return rules
}

func (p *Rules) sorted(records []ruleRecord) []ruleRecord {
	now, query := time.Now(), strings.ToLower(strings.TrimSpace(p.search))
	var out []ruleRecord
	for _, r := range records {
		if len(p.expired) > 0 && !client.Expired(r.rule.ExpiresAt, now) {
			continue
		}
		if len(p.tag) > 0 && !slices.Contains(p.tag, r.rule.PublicKeyTag) && !slices.Contains(p.tag, r.rule.AccountTag) {
			continue
		}
		text := r.keyName + "\n" + r.accountName
		if !r.rule.ExpiresAt.IsZero() {
			text += "\n" + Moment(r.rule.ExpiresAt) + "\n" + ExpirySentence(r.rule.ExpiresAt)
		}
		if !strings.Contains(strings.ToLower(text), query) {
			continue
		}
		out = append(out, r)
	}
	var by func(a, b ruleRecord) int
	switch p.sortBy {
	case "keys":
		by = func(a, b ruleRecord) int {
			return cmp.Compare(strings.ToLower(a.keyName), strings.ToLower(b.keyName))
		}
	case "accounts":
		by = func(a, b ruleRecord) int {
			return cmp.Compare(strings.ToLower(a.accountName), strings.ToLower(b.accountName))
		}
	case "expires":
		by = func(a, b ruleRecord) int { return compareExpiry(a.rule.ExpiresAt, b.rule.ExpiresAt) }
	default:
		return out
	}
	slices.SortStableFunc(out, func(a, b ruleRecord) int {
		if p.desc {
			a, b = b, a
		}
		return by(a, b)
	})
	return out
}

// compareExpiry orders by time, never last.
func compareExpiry(a, b time.Time) int {
	switch {
	case a.IsZero() && b.IsZero():
		return 0
	case a.IsZero():
		return 1
	case b.IsZero():
		return -1
	}
	return a.Compare(b)
}

// sort goes from ascending over descending to the order of the rules.
func (p *Rules) sort(col string) {
	switch {
	case p.sortBy != col:
		p.sortBy, p.desc = col, false
	case !p.desc:
		p.desc = true
	default:
		p.sortBy = ""
	}
}

// chosen are the selected records, in the order shown.
func (p *Rules) chosen() []ruleRecord {
	return slices.DeleteFunc(p.shown(), func(r ruleRecord) bool { return !p.selected[r.rule.Id] })
}

// pick selects the rule id: alone, toggled or from the active one up to it.
func (p *Rules) pick(id client.RuleId, toggle, extend bool) {
	rs := p.onPage(p.shown())
	at := func(id client.RuleId) int {
		return slices.IndexFunc(rs, func(r ruleRecord) bool { return r.rule.Id == id })
	}
	switch from, to := at(p.active), at(id); {
	case extend && from >= 0 && to >= 0:
		clear(p.selected)
		for _, r := range rs[min(from, to) : max(from, to)+1] {
			p.selected[r.rule.Id] = true
		}
		return
	case toggle:
		if p.selected[id] {
			delete(p.selected, id)
		} else {
			p.selected[id] = true
		}
	default:
		clear(p.selected)
		p.selected[id] = true
	}
	p.active = id
}

// askDelete asks before the rules rs are deleted.
func (p *Rules) askDelete(w *gg.Window, rs []ruleRecord) {
	if len(rs) == 0 {
		return
	}
	// an own question: the one of the lists does not fit the word for a rule
	title, question := i18n.T("gui.rules.delete_title"), i18n.T("gui.rules.confirm_delete")
	if len(rs) > 1 {
		title, question = i18n.T("crud.delete"), i18n.T("gui.rules.confirm_delete_many", len(rs))
	}
	kit.ConfirmDanger(w, title, question, i18n.T("crud.delete"), func(w *gg.Window) {
		kit.Go(w, func(ctx context.Context) error { return p.delete(ctx, rs) }, func(w *gg.Window, err error) {
			if err != nil {
				kit.Error(w, i18n.T("crud.delete"), errors.New(i18n.T("crud.error_deleting", i18n.T("rules.entity_singular"), err)))
			}
			p.Refresh(w)
		})
	})
}

func (p *Rules) delete(ctx context.Context, rs []ruleRecord) error {
	ids := make([]client.RuleId, len(rs))
	for i, r := range rs {
		ids[i] = r.rule.Id
	}
	return p.cl.DeleteRules(ctx, ids...)
}

// ruleEdit is the open dialog for the expiry of a rule, the only thing of a
// rule that can change.
type ruleEdit struct {
	r              ruleRecord
	form           *form.Form
	expiresAt      time.Time
	err            string
	saving, closed bool
	// release ends the reservation of the rule
	release func()
}

// close ends the reservation with the dialog.
func (ed *ruleEdit) close() {
	if !ed.closed {
		ed.closed = true
		ed.release()
	}
}

type heldRule struct {
	now     client.Rule
	release func()
}

// edit reserves the rule and opens its dialog.
func (p *Rules) edit(w *gg.Window, r ruleRecord) {
	if p.opening {
		return
	}
	p.opening = true
	kit.Load(w, func(ctx context.Context) (heldRule, error) {
		now, release, err := client.HoldRule(ctx, p.cl, r.rule.Id)
		return heldRule{now, release}, err
	}, func(w *gg.Window, h heldRule, err error) {
		p.opening = false
		if err != nil {
			kit.Error(w, i18n.T("gui.rules.edit_expiry"), errors.New(i18n.T("crud.error_opening", i18n.T("rules.entity_singular"), err)))
			return
		}
		r.rule = h.now
		p.editHeld(w, r, h.release)
	})
}

func (p *Rules) editHeld(w *gg.Window, r ruleRecord, release func()) {
	ed := &ruleEdit{r: r, expiresAt: r.rule.ExpiresAt, release: release}
	ed.form = form.New(form.Expiry(ExpiresID, i18n.T("rules.form.expires_at_label"), &ed.expiresAt))
	kit.Dialog(w, gg.DialogCfg{Title: i18n.T("gui.rules.edit_expiry"), Width: 480, OnCancelNo: func(*gg.Window) { ed.close() }, CustomView: func(w *gg.Window) gg.View {
		s, room := stage.New(w), kit.Room(w)
		parts := []gg.View{s.Paragraph(ed.r.sentence(), s.Muted, stage.SizeText, false, room), ed.form.View(w)}
		if ed.err != "" {
			parts = append(parts, s.Banner(room, stage.ToneBad, stage.IconWarn, ed.err, ""))
		}
		parts = append(parts, kit.Buttons(
			kit.Button(crud.CancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { ed.close(); w.DialogDismiss() }),
			kit.PrimaryButton(crud.SaveID, i18n.T("crud.btn_save"), func(w *gg.Window) { p.save(w, ed) }, kit.Spinning(ed.saving), kit.Saves())))
		return kit.DialogBody(w, parts...)
	}}, func() bool { return !ed.saving && !ed.form.Changed() })
}

func (p *Rules) save(w *gg.Window, ed *ruleEdit) {
	if ed.closed || ed.saving || !ed.form.Validate() {
		return
	}
	ed.saving, ed.err = true, ""
	id, at := ed.r.rule.Id, ed.expiresAt
	kit.Go(w, func(ctx context.Context) error {
		_, err := p.cl.UpdateRule(ctx, id, at)
		return err
	}, func(w *gg.Window, err error) {
		ed.saving = false
		if err != nil {
			ed.err = err.Error()
			return
		}
		if !ed.closed {
			ed.close()
			w.DialogDismiss()
		}
		p.Refresh(w)
	})
}

// side reads a picked side: the tag or the id; both empty mean everything.
// An id it cannot read is an error, never everything.
func side(v string) (string, int, error) {
	if tag, ok := strings.CutPrefix(v, sideTag); ok {
		return tag, 0, nil
	}
	if s, ok := strings.CutPrefix(v, sideId); ok {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return "", 0, fmt.Errorf("unknown pick %q", v)
		}
		return "", n, nil
	}
	return "", 0, nil
}

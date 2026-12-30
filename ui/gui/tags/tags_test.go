// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func show(t *testing.T, view func(*gg.Window) gg.View, ready func() bool) *gg.Window {
	t.Helper()
	w := kittest.Window(t, nil, view)
	kittest.Pump(t, w, ready)
	return w
}

func TestTagPageRenamesAndMerges(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p := New(cl)
	w := show(t, p.View, func() bool { return len(p.list.Table().Items()) > 0 })
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	first := p.list.Table().Items()[0]
	p.list.Table().Select(first.Name)
	w.TestRender(nil)
	kittest.Click(t, w, ID+"_edit")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NameID) })
	kittest.Type(t, w, NameID, "x")
	kittest.Click(t, w, crud.SaveID)
	// ask the list, not cl: the page may be writing to it
	items := p.list.Table().Items()
	kittest.Pump(t, w, func() bool {
		items = p.list.Table().Items()
		return slices.ContainsFunc(items, func(t client.Tag) bool { return t.Name == "x"+first.Name })
	})

	// merge the two most used: the choice lists the most used first
	p.list.Table().Select(items[0].Name, items[1].Name)
	w.TestRender(nil)
	if kittest.Shown(w, MergeID) {
		kittest.Click(t, w, MergeID)
	} else {
		kittest.Menu(t, w, crud.MoreID(ID), MergeID)
	}
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) && strings.Contains(kittest.Texts(w), "Merge ") })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == len(items)-1 })

	// delete one
	gone := p.list.Table().Items()[0].Name
	p.list.Table().Select(gone)
	w.TestRender(nil)
	if kittest.Shown(w, ID+"_delete") {
		kittest.Click(t, w, ID+"_delete")
	} else {
		kittest.Menu(t, w, crud.MoreID(ID), ID+"_delete")
	}
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Delete the tag "+gone+"?") })
	kittest.Click(t, w, kit.YesID)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == len(items)-2 })
}

// rulePage is the rule page as the window shows it, also covered.
func rulePage(t *testing.T, p *Rules) *gg.Window {
	t.Helper()
	page := kittest.Page(p)
	w := show(t, func(w *gg.Window) gg.View {
		if c := kit.Covered(w); c != nil {
			return c.View(w)
		}
		// below an ID like in the app, where a control's ID is not its bare one
		return gg.Column(gg.ContainerCfg{ID: "page", Sizing: gg.FillFill, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Content: []gg.View{page(w)}})
	}, func() bool { return p.loaded })
	// the header asks for the actions of the frame before
	w.TestRender(nil)
	return w
}

func TestRuleCreateChecksAndWarns(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p := NewRules(cl)
	w := rulePage(t, p)
	before := len(p.records)
	kittest.Click(t, w, RulesID+"_create")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, KeySideID) })
	w.TestRender(nil)
	if !kittest.Shown(w, crud.SaveID) {
		t.Fatalf("showing %v", w.EffectiveIDs())
	}
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	kittest.Click(t, w, crud.SaveID)
	if !strings.Contains(kittest.Texts(w), "required") {
		t.Fatal("unpicked sides accepted")
	}
	if p.warn(ruleData{sideTag + "nobody", sideAll, time.Time{}}) == "" {
		t.Fatal("no warning for a rule that reaches nobody")
	}
	var anyKey client.PublicKey
	// one that has not expired and has no rule for all accounts yet
	for _, k := range f.Keys {
		if !client.Expired(k.ExpiresAt, time.Now()) && !slices.ContainsFunc(p.records, func(r ruleRecord) bool {
			return r.rule.PublicKeyId == k.Id && r.rule.AllAccounts()
		}) {
			anyKey = k
		}
	}
	one := ruleData{sideId + strconv.FormatInt(int64(anyKey.Id), 10), sideAll, time.Time{}}
	if r, err := one.rule(); err != nil || r.PublicKeyId != anyKey.Id || !r.AllAccounts() {
		t.Fatalf("rule %+v, %v", r, err)
	}

	// the preview follows the picks, all to all is refused
	n, _ := kit.Covered(w).(*newRule)
	n.keys, n.accounts = sideAll, sideAll
	if keys, accounts := n.matched(); len(keys) == 0 || len(accounts) == 0 || n.refused() == "" {
		t.Fatalf("all to all: %d keys, %d accounts, refused %q", len(keys), len(accounts), n.refused())
	}
	n.accounts = sideTag + "nobody"
	if texts := kittest.Texts(w); !strings.Contains(texts, i18n.T("gui.rules.nothing")) || !strings.Contains(texts, i18n.T("gui.rules.preview_none")) {
		t.Fatalf("no warning in sight: %s", texts)
	}
	if !kittest.Shown(w, crud.SaveAnywayID) {
		t.Fatal("no button to create it anyway")
	}
	n.keys, n.accounts, n.until = one.keys, sideAll, "2099-13-01"
	if !strings.Contains(kittest.Texts(w), i18n.T("form.invalid")) {
		t.Fatal("a wrong date is not named")
	}
	kittest.Click(t, w, crud.SaveID)
	n.until = "2099-12-01"
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return kit.Covered(w) == nil && len(p.records) == before+1 || n.err != "" })
	if n.err != "" {
		t.Fatal(n.err)
	}
	rules, err := cl.ListRules(ctx, true)
	if err != nil || !slices.ContainsFunc(rules, func(r client.Rule) bool {
		return r.PublicKeyId == anyKey.Id && r.AllAccounts() && r.ExpiresAt.Year() == 2099
	}) {
		t.Fatalf("rule not created: %+v, %v", rules, err)
	}
}

func TestRuleListSearchesEditsAndDeletes(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p := NewRules(cl)
	w := rulePage(t, p)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	if len(p.records) < 2 {
		t.Fatalf("fixture has %d rules", len(p.records))
	}
	all := len(p.shown())
	p.search = "no such rule"
	if len(p.shown()) != 0 || !strings.Contains(kittest.Texts(w), i18n.T("gui.no_matches")) {
		t.Fatal("the search does not narrow")
	}
	kittest.Click(t, w, crud.ClearID(RulesID))
	if len(p.shown()) != all {
		t.Fatal("the filters stay")
	}

	// a tag given by a place
	tagged := slices.IndexFunc(p.records, func(r ruleRecord) bool { return r.rule.PublicKeyTag != "" })
	if tagged >= 0 {
		tag := p.records[tagged].rule.PublicKeyTag
		p.Place(w, kit.Place{Filters: map[string][]string{"tag": {tag}}})
		for _, r := range p.shown() {
			if r.rule.PublicKeyTag != tag && r.rule.AccountTag != tag {
				t.Fatalf("rule %d shown for %s", r.rule.Id, tag)
			}
		}
		p.Place(w, kit.Place{})
	}

	// change the expiry
	id := p.shown()[0].rule.Id
	w.TestRender(nil)
	kittest.Menu(t, w, ruleMoreID(id), RulesID+"_edit")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ExpiresID) })
	kittest.Type(t, w, ExpiresID, "2099-01-02")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool {
		rules, _ := cl.ListRules(ctx, true)
		return slices.ContainsFunc(rules, func(r client.Rule) bool { return r.Id == id && r.ExpiresAt.Year() == 2099 })
	})

	// delete two with the keyboard
	kittest.Pump(t, w, func() bool { return !p.loading })
	p.pick(p.shown()[0].rule.Id, false, false)
	p.pick(p.shown()[1].rule.Id, false, true)
	w.TestRender(nil)
	kittest.Key(t, w, ruleList, gg.KeyDelete)
	w.TestRender(nil)
	kittest.Click(t, w, kit.YesID)
	kittest.Pump(t, w, func() bool { return len(p.records) == all-2 })
}

func TestTagPagePlacesAndShowsDetails(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p := New(cl)
	w := show(t, p.View, func() bool { return len(p.list.Table().Items()) > 0 })
	var gone kit.Place
	kit.OnGoTo(w, func(_ *gg.Window, to kit.Place) { gone = to })
	tag := p.list.Table().Items()[0].Name
	p.Place(w, kit.Place{Key: tag})
	if sel := p.list.Table().Selected(); len(sel) != 1 || sel[0].Name != tag {
		t.Fatalf("selected %+v", sel)
	}
	w.TestRender(nil)
	if !kittest.Shown(w, KeysID) {
		kittest.Menu(t, w, crud.MoreID(ID), KeysID)
	} else {
		kittest.Click(t, w, KeysID)
	}
	if gone.Page != "publickeys" || !slices.Equal(gone.Filters["tag"], []string{tag}) {
		t.Fatalf("went to %+v", gone)
	}
	if p.Subtitle() == "" {
		t.Fatal("no subtitle")
	}
}

func TestExpiryText(t *testing.T) {
	if text, _, pill := ExpiryText(time.Time{}); text == "" || pill {
		t.Fatalf("never: %q, %v", text, pill)
	}
	for at, want := range map[time.Time]kit.Tone{
		time.Now().Add(-time.Hour):  kit.ToneBad,
		time.Now().AddDate(0, 0, 3): kit.ToneWarn,
		time.Now().AddDate(2, 0, 0): kit.ToneMuted,
	} {
		if _, tone, pill := ExpiryText(at); tone != want || !pill {
			t.Errorf("%v: tone %v, pill %v", at, tone, pill)
		}
	}
}

func TestAgo(t *testing.T) {
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)
	for past, want := range map[time.Duration]string{-time.Minute: "just now", 20 * time.Second: "just now", 90 * time.Second: "1 minute ago",
		59 * time.Minute: "59 minutes ago", time.Hour: "1 hour ago", 23*time.Hour + 59*time.Minute: "23 hours ago", 24 * time.Hour: "1 day ago", 72 * time.Hour: "3 days ago"} {
		if got := Ago(now.Add(-past), now); got != want {
			t.Errorf("%v: %q, not %q", past, got, want)
		}
	}
}

func TestAway(t *testing.T) {
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.Local)
	for at, want := range map[time.Time]string{
		now.Add(5 * time.Hour):   "today",
		now.Add(-17 * time.Hour): "today",
		now.Add(7 * time.Hour):   "1 day",
		now.AddDate(0, 0, -13):   "13 days ago",
		now.AddDate(0, 0, 59):    "59 days",
		now.AddDate(0, 6, 0):     "6 months",
		now.AddDate(1, 0, 0):     "12 months",
		now.AddDate(2, 0, 0):     "2 years",
		now.AddDate(-3, 0, 0):    "3 years ago",
	} {
		if got := Away(at, now); got != want {
			t.Errorf("%v: %q, want %q", at, got, want)
		}
	}
}

func TestChangeTagsAddsToTheSelection(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	keys := make([]client.PublicKey, 0, len(f.Keys))
	for _, k := range f.Keys {
		keys = append(keys, k)
	}
	l := crud.New("keys", "key", "keys", func(k client.PublicKey) string { return k.Comment },
		func(context.Context) ([]client.PublicKey, error) { return keys, nil }).
		Action(Change("keys_tags", &Meta{}, func(k client.PublicKey) []string { return k.Tags },
			func(ctx context.Context, rs []client.PublicKey, add, remove []string) error {
				ids := make([]client.PublicKeyId, len(rs))
				for i, r := range rs {
					ids[i] = r.Id
				}
				return cl.ChangeKeyTags(ctx, ids, add, remove)
			}))
	w := show(t, l.View, func() bool { return len(l.Table().Items()) > 0 })
	l.Table().Select(keys[0].Comment)
	w.TestRender(nil)
	kittest.Click(t, w, "keys_tags")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, AddID) })
	kittest.Type(t, w, AddID, "bulk")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { k, _ := cl.GetPublicKey(ctx, keys[0].Id); return slices.Contains(k.Tags, "bulk") })
}

func TestRulesAreGroupedByTheSideTheyShare(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p := NewRules(cl)
	w := rulePage(t, p)
	for _, by := range []string{"accounts", "keys"} {
		kittest.Click(t, w, stage.SegmentID(RulesID+"_by", by))
		w.TestRender(nil)
		seen, n := map[string]bool{}, 0
		for _, g := range p.groups(p.shown()) {
			if seen[g.id] {
				t.Fatalf("by %s: %s has two groups", by, g.id)
			}
			seen[g.id] = true
			n += len(g.rules)
		}
		if n != len(p.records) {
			t.Fatalf("by %s: %d of %d rules shown", by, n, len(p.records))
		}
		if dups := w.TestDuplicateIDs(); len(dups) > 0 {
			t.Fatalf("duplicate IDs: %v", dups)
		}
	}

	// the first column selects, the rest of the row opens
	id := p.shown()[0].rule.Id
	kittest.Click(t, w, ruleCheckID(id))
	if !p.selected[id] || w.DialogIsVisible() {
		t.Fatal("the checkbox does not select")
	}
	kittest.Click(t, w, ruleCheckID(id))
	if len(p.selected) != 0 {
		t.Fatal("the checkbox does not take back")
	}
	kittest.Click(t, w, ruleRowID(id))
	edit := fmt.Sprintf("%s_whom_%d_edit", RulesID, id)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, edit) })
	w.ScrollToView(kittest.ID(t, w, edit))
	w.TestRender(nil)
	kittest.Click(t, w, edit)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ExpiresID) })
	kittest.Click(t, w, crud.CancelID)
	w.TestRender(nil)

	// a new rule from a group has its side already
	g := p.groups(p.shown())[0]
	kittest.Click(t, w, RulesID+"_group_"+g.id+"_add")
	if n, ok := kit.Covered(w).(*newRule); !ok || n.keys != g.id || n.accounts != "" {
		t.Fatalf("new rule %+v for %s", n, g.id)
	}
}

// What opens below a rule is as high as reckoned and nothing sticks out of it,
// whatever the names and however little room there is.
func TestOpenRuleHoldsWhateverThereIs(t *testing.T) {
	p := NewRules(testui.NewClient())
	long := strings.Repeat("W", 120)
	past, soon := time.Now().AddDate(-6, 0, 0), time.Now().AddDate(0, 0, 4)
	key := func(comment string, at time.Time) client.PublicKey {
		return client.PublicKey{Id: 1, Algorithm: "ssh-ed25519", Comment: comment, ExpiresAt: at}
	}
	many := make([]client.PublicKey, 500)
	hosts := make([]client.Account, 300)
	for i := range many {
		many[i] = key(fmt.Sprintf("user-%03d.with-a-long-name@workstation-%03d.office.example", i, i), soon)
		many[i].Id = client.PublicKeyId(i + 1)
	}
	for i := range hosts {
		hosts[i] = client.Account{Id: client.AccountId(i + 1), Username: "automation-service", Host: fmt.Sprintf("node-%03d.cluster.datacenter.example", i), Port: 22222}
	}
	p.dirty = map[client.AccountId]bool{1: true}
	for name, o := range map[string]*whom{
		"none": {},
		"many": {keys: many, accounts: hosts},
		"odd": {keys: []client.PublicKey{key(long, past), key("", past), key("one\ntwo\tthree", soon), key("🔑 ключ 鍵 مفتاح", soon), key("@", soon)},
			accounts: []client.Account{{Id: 1, Username: "root", Host: "2001:0db8:85a3:0000:0000:8a2e:0370:7334", Port: 22}, {Id: 2, Username: long, Host: long, Port: 22}}},
	} {
		o.share = 1
		for i, k := range o.keys {
			if k.Id == 1 {
				o.keys[i].Id = client.PublicKeyId(i + 1)
			}
		}
		r := ruleRecord{rule: client.Rule{Id: 1, PublicKeyTag: long[:64], ExpiresAt: soon}, keyName: long[:64], accountName: "all accounts", keys: len(o.keys), accounts: len(o.accounts), coveredText: long}
		for width := float32(240); width <= 1000; width += 95 {
			w := kittest.Window(t, nil, func(w *gg.Window) gg.View { return p.whom(stage.New(w), width, r, o) })
			root := w.TestRender(nil)
			var check func(l *gg.Layout)
			check = func(l *gg.Layout) {
				for i := range l.Children {
					c := &l.Children[i]
					if c.Shape == nil || l.Shape == nil || c.Shape.Float {
						continue
					}
					// the font of tests is wider and a little higher than ours
					if l != root && c.Shape.Y+c.Shape.Height > l.Shape.Y+l.Shape.Height+8 {
						t.Errorf("%s, %g wide: %q (%g high) sticks out of %q (%g high)", name, width, c.Shape.ID, c.Shape.Height, l.Shape.ID, l.Shape.Height)
					}
					check(c)
				}
			}
			check(root)
		}
	}
}

func TestTagPageAddsAndDeletes(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	p := New(cl)
	w := show(t, p.View, func() bool { return p.list.Loaded() })
	kittest.Click(t, w, ID+"_create_first")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NameID) })
	kittest.Type(t, w, NameID, "site:berlin")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 1 })
	p.list.Table().Select("site:berlin")
	w.TestRender(nil)
	if !kittest.Shown(w, ID+"_delete") {
		kittest.Click(t, w, crud.MoreID(ID))
		w.TestRender(nil)
	}
	kittest.Click(t, w, ID+"_delete")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.YesID) })
	kittest.Click(t, w, kit.YesID)
	kittest.Pump(t, w, func() bool { return len(p.list.All()) == 0 })
	if tags, err := cl.ListTags(ctx); len(tags) != 0 || err != nil {
		t.Fatalf("tags %+v, %v", tags, err)
	}
}

func TestDeletingATagTellsWhatGoesWithIt(t *testing.T) {
	i18n.SetLang("en")
	for _, c := range []struct {
		tag  client.Tag
		want string
	}{
		{client.Tag{Name: "a", Rules: 1}, "loses it with the next deploy"},
		{client.Tag{Name: "a", Accounts: 1}, "They stay."},
		{client.Tag{Name: "a"}, "Delete the tag a?"},
	} {
		if got := removeQuestion([]client.Tag{c.tag}); !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q", c.tag, got)
		}
	}
}

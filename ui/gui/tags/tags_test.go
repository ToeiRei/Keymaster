// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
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
	kittest.Click(t, w, MergeID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(0)) && strings.Contains(kittest.Texts(w), "Merge ") })
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == len(items)-1 })

	// delete one
	gone := p.list.Table().Items()[0].Name
	p.list.Table().Select(gone)
	w.TestRender(nil)
	kittest.Click(t, w, ID+"_delete")
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Delete "+gone+" from all keys") })
	for _, id := range w.EffectiveIDs() {
		if strings.HasSuffix(id, ":1") { // yes
			kittest.Click(t, w, id)
			break
		}
	}
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == len(items)-2 })
}

func TestRuleCreateChecksAndWarns(t *testing.T) {
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	p := NewRules(cl)
	w := show(t, p.View, func() bool { return len(p.list.Table().Items()) > 0 })
	kittest.Click(t, w, RulesID+"_create")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, KeySideID) })
	kittest.Click(t, w, crud.SaveID)
	if !strings.Contains(kittest.Texts(w), "required") {
		t.Fatal("unpicked sides accepted")
	}
	if p.warn(ruleData{sideTag + "nobody", sideAll, time.Time{}}) == "" {
		t.Fatal("no warning for a rule that reaches nobody")
	}
	var anyKey client.PublicKey
	for _, k := range f.Keys {
		anyKey = k
	}
	one := ruleData{sideId + strconv.FormatInt(int64(anyKey.Id), 10), sideAll, time.Time{}}
	if r, err := one.rule(); err != nil || r.PublicKeyId != anyKey.Id || !r.AllAccounts() {
		t.Fatalf("rule %+v, %v", r, err)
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

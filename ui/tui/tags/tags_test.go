// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type item struct {
	name string
	tags []string
}

func rows(h *kittest.Harness, n int) string {
	ls := strings.Split(ansi.Strip(h.View()), "\n")[:n]
	for i := range ls {
		ls[i] = strings.TrimRight(ls[i], " ")
	}
	return strings.Join(ls, "\n")
}

func grouped(t *testing.T, levels ...widget.Group[item]) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	items := []item{{"x", []string{"os:debian", "mine"}}, {"y", []string{"os:ubuntu"}}, {"z", nil}}
	return kittest.New(t, widget.NewList(items, func(it item) string { return it.name }, nil).Groups(levels...))
}

func itemTags(it item) []string { return it.tags }

func TestGroupByTag(t *testing.T) {
	var meta Meta
	meta.Set([]client.Tag{{Name: "mine", Description: "my own\nkeys"}})
	h := grouped(t, byTag(&meta, itemTags))
	want := strings.Join([]string{
		" ▾ os:debian", " │ x",
		" ▾ mine · my own keys", " │ x",
		" ▾ os:ubuntu", " │ y",
		" ▾ Untagged", " │ z",
	}, "\n")
	if got := rows(h, 8); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestGroupByPrefix(t *testing.T) {
	var meta Meta
	h := grouped(t, byPrefix(itemTags), byValue(&meta, itemTags))
	want := strings.Join([]string{
		" ▾ os", " │ ▾ debian", " │ │ x", " │ ▾ ubuntu", " │ │ y",
		" ▾ No prefix", " │ ▾ mine", " │ │ x",
		" ▾ Untagged", " │ ▾ Untagged", " │ │ z",
	}, "\n")
	if got := rows(h, 11); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]string{"auto": "", " AUTO ": "", "": "", "Blue": "blue", "#ABC": "#aabbcc"} {
		if got, err := client.ParseTagColor(in); err != nil || got != want {
			t.Errorf("ParseTagColor(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := client.ParseTagColor("teal"); err == nil {
		t.Errorf("teal should be rejected")
	}
}

// fixture is a key tagged mine and two accounts, one tagged os:debian.
func fixture(t *testing.T) (client.Client, client.PublicKey, []client.Account) {
	t.Helper()
	ctx := context.Background()
	cl := testui.NewClient()
	authorized, _ := testui.NewKey(t)
	pk, err := cl.CreatePublicKey(ctx, authorized, "me@host", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.SetPublicKeyTags(ctx, pk.Id, []string{"mine"}); err != nil {
		t.Fatal(err)
	}
	var accounts []client.Account
	for _, host := range []string{"a", "b"} {
		a, err := cl.CreateAccount(ctx, "root", host, 22, "", "mock", nil)
		if err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, a)
	}
	if err := cl.SetAccountTags(ctx, accounts[0].Id, []string{"os:debian"}); err != nil {
		t.Fatal(err)
	}
	return cl, pk, accounts
}

func TestRuleStore(t *testing.T) {
	ctx := context.Background()
	cl, pk, accounts := fixture(t)
	s := &ruleStore{cl: cl}
	if _, err := s.list(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.keyOptions(), keySide{false, 0, "mine"}) || !slices.Contains(s.keyOptions(), keySide{false, pk.Id, ""}) {
		t.Fatalf("key options %v", s.keyOptions())
	}
	if opts := s.accountOptions(); opts[0] != (accountSide{true, 0, ""}) || !slices.Contains(opts, accountSide{false, 0, "os:debian"}) {
		t.Fatalf("account options %v", opts)
	}

	nothing := ruleData{keySide{false, 0, "nobody"}, accountSide{true, 0, ""}, time.Time{}}
	if s.confirm(nothing) == nil {
		t.Fatalf("a rule for an unused tag should ask")
	}
	debian := ruleData{keySide{false, 0, "mine"}, accountSide{false, 0, "os:debian"}, time.Time{}}
	if q := s.confirm(debian); q != nil {
		t.Fatalf("a matching rule should not ask: %s", q)
	}
	if _, err := s.create(ctx, debian); err != nil {
		t.Fatal(err)
	}
	records, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].keys != 1 || records[0].accounts != 1 {
		t.Fatalf("records %+v", records)
	}
	if got := s.accountText(records[0].rule); got != "tag os:debian" {
		t.Fatalf("account text %q", got)
	}
	access, err := cl.ListAccountAccess(ctx, accounts[0].Id)
	if err != nil || len(access) != 1 || access[0].PublicKey.Id != pk.Id {
		t.Fatalf("the rule should give the key to the debian account: %v, %v", access, err)
	}
}

func TestTagPageRenames(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := fixture(t)
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	if s := ansi.Strip(h.View()); !strings.Contains(s, "mine") || !strings.Contains(s, "os:debian") {
		t.Fatalf("tags missing:\n%s", s)
	}
	h.Press("e") // the first tag, mine
	for range len("mine") {
		h.Press("backspace")
	}
	h.Type("Own")
	h.Press("tab")
	h.Type("red")
	h.Press("ctrl+s")
	h.Settle()
	tags, err := cl.ListTags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(tags, func(t client.Tag) bool { return t.Name == "own" })
	if i < 0 || tags[i].Color != "red" || tags[i].PublicKeys != 1 || slices.ContainsFunc(tags, func(t client.Tag) bool { return t.Name == "mine" }) {
		t.Fatalf("rename and color not saved: %+v\n%s", tags, ansi.Strip(h.View()))
	}
}

func TestTagPageMergeKeepsMetadata(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := fixture(t)
	ctx := context.Background()
	if err := cl.UpdateTag(ctx, "os:debian", "blue", "DC1"); err != nil {
		t.Fatal(err)
	}
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	h.Press("e") // mine, without metadata
	for range len("mine") {
		h.Press("backspace")
	}
	h.Type("os:debian")
	h.Press("ctrl+s")
	h.Settle()
	tags, err := cl.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != (client.Tag{"os:debian", "blue", "DC1", 1, 1, 0}) {
		t.Fatalf("merge lost the metadata: %+v\n%s", tags, ansi.Strip(h.View()))
	}
}

func TestTagPageMergeKeepsUnchangedColor(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := fixture(t)
	ctx := context.Background()
	if err := cl.UpdateTag(ctx, "os:debian", "blue", "DC1"); err != nil {
		t.Fatal(err)
	}
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	h.Press("e") // mine, without metadata
	for range len("mine") {
		h.Press("backspace")
	}
	h.Type("os:debian")
	h.Press("tab") // past the color, to the description
	h.Press("tab")
	h.Type("hosts")
	h.Press("ctrl+s")
	h.Settle()
	tags, err := cl.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != (client.Tag{"os:debian", "blue", "hosts", 1, 1, 0}) {
		t.Fatalf("an edited description must keep the merged color: %+v\n%s", tags, ansi.Strip(h.View()))
	}
}

func TestRulePickersCreateRule(t *testing.T) {
	i18n.SetLang("en")
	cl, pk, accounts := fixture(t)
	h := kittest.New(t, layout.NewRouter(Rules(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	h.Press("a")
	h.Press("ctrl+s") // nothing picked: no rule for all keys or all accounts by accident
	h.Settle()
	if rules, _ := cl.ListRules(context.Background(), true); len(rules) != 0 {
		t.Fatalf("an empty form must not save: %+v", rules)
	}
	h.Press("enter") // the key picker
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Everything") || !strings.Contains(s, "all keys") || !strings.Contains(s, "me@host") {
		t.Fatalf("key picker misses its groups:\n%s", s)
	}
	h.Type("me@")
	h.Press("down") // past the group row
	h.Press("enter")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "[ me@host (ssh-ed25519) ]") {
		t.Fatalf("the field misses the picked key:\n%s", s)
	}
	h.Press("tab")
	h.Press("enter") // the account picker
	h.Type("root@b")
	h.Press("down")
	h.Press("enter")
	h.Press("ctrl+s")
	h.Settle()
	rules, err := cl.ListRules(context.Background(), true)
	if err != nil || len(rules) != 1 || rules[0].PublicKeyId != pk.Id || rules[0].AccountId != accounts[1].Id {
		t.Fatalf("rules %+v, %v\n%s", rules, err, ansi.Strip(h.View()))
	}
	if s := ansi.Strip(h.View()); !strings.Contains(s, "root@b") {
		t.Fatalf("the list misses the new rule:\n%s", s)
	}
}

func TestRuleForAllKeys(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := fixture(t)
	s := &ruleStore{cl: cl}
	if _, err := s.list(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := ruleData{keySide{true, 0, ""}, accountSide{false, 0, "os:debian"}, time.Time{}}
	if q := s.confirm(all); q != nil {
		t.Fatalf("all keys for a matching tag should not ask: %s", q)
	}
	if _, err := s.create(context.Background(), all); err != nil {
		t.Fatal(err)
	}
	records, err := s.list(context.Background())
	if err != nil || len(records) != 1 || s.keyText(records[0].rule) != "all keys" || records[0].keys != 1 {
		t.Fatalf("records %+v, %v", records, err)
	}
	everything := ruleData{keySide{true, 0, ""}, accountSide{true, 0, ""}, time.Time{}}
	if _, err := s.create(context.Background(), everything); err == nil {
		t.Fatal("all keys for all accounts must fail")
	}
}

func TestRulePickerShowsCountsAndDescriptions(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := fixture(t)
	ctx := context.Background()
	if err := cl.UpdateTag(ctx, "mine", "blue", "my own keys"); err != nil {
		t.Fatal(err)
	}
	h := kittest.New(t, layout.NewRouter(Rules(cl)))
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.Settle()
	h.Press("a")
	h.Press("enter") // keys
	row := func(s, text string) string {
		for l := range strings.SplitSeq(s, "\n") {
			if strings.Contains(l, text) {
				return strings.Join(strings.Fields(strings.Trim(l, "│ ")), " ")
			}
		}
		return ""
	}
	s := ansi.Strip(h.View())
	if got := row(s, "all keys"); got != "all keys 1" {
		t.Fatalf("all keys row %q:\n%s", got, s)
	}
	if got := row(s, "my own keys"); !strings.HasPrefix(got, "mine 1 my own keys") {
		t.Fatalf("tag row %q:\n%s", got, s)
	}
	if got := row(s, "os:debian"); !strings.HasPrefix(got, "os:debian 0") {
		t.Fatalf("an account tag counts no keys: %q", got)
	}
	h.Press("esc")
	h.Press("tab")
	h.Press("enter") // accounts
	s = ansi.Strip(h.View())
	if got := row(s, "all accounts"); got != "all accounts 2" {
		t.Fatalf("all accounts row %q:\n%s", got, s)
	}
	if got := row(s, "os:debian"); !strings.HasPrefix(got, "os:debian 1") {
		t.Fatalf("os:debian counts one account: %q\n%s", got, s)
	}
}

func TestColumnDrawsChips(t *testing.T) {
	var meta Meta
	meta.Set([]client.Tag{{Name: "mine", Color: "blue"}})
	col := Column(&meta, func(tags []string) []string { return tags })
	st := theme.NewStyles(theme.Builtin()[0].Palette(true))
	if v := col.Value([]string{"mine", "os:debian"}); v != "mine, os:debian" {
		t.Fatalf("value %q, want plain text for search", v)
	}
	cell := col.Cell(st, []string{"mine", "os:debian"})
	if ansi.Strip(cell) != "mine os:debian" || !strings.Contains(cell, "\x1b[") {
		t.Fatalf("cell %q", cell)
	}
}

func TestPickerCountsLikeTheList(t *testing.T) {
	ctx := context.Background()
	cl, _, accounts := fixture(t)
	if _, err := cl.SetAccountActive(ctx, accounts[1].Id, false); err != nil {
		t.Fatal(err)
	}
	s := &ruleStore{cl: cl}
	if _, err := s.list(ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.accountCount(accountSide{true, 0, ""}); got != "1" {
		t.Fatalf("all accounts counts %s, want only the active one", got)
	}
	if got := s.accountCount(accountSide{false, accounts[0].Id, ""}); got != "" {
		t.Fatalf("one account has no count: %q", got)
	}
}

// variants adds look-alikes of os:debian: os.debian on the key and debian
// on the second account.
func variants(t *testing.T) (client.Client, client.PublicKey, []client.Account) {
	t.Helper()
	ctx := context.Background()
	cl, pk, accounts := fixture(t)
	if err := cl.SetPublicKeyTags(ctx, pk.Id, []string{"mine", "os.debian"}); err != nil {
		t.Fatal(err)
	}
	if err := cl.SetAccountTags(ctx, accounts[1].Id, []string{"debian"}); err != nil {
		t.Fatal(err)
	}
	return cl, pk, accounts
}

func TestTagPageShowsLookalikes(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := variants(t)
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "debian, os.debian") {
		t.Fatalf("os:debian should list its look-alikes:\n%s", s)
	}
}

func TestTagPageMergesCheckedTags(t *testing.T) {
	i18n.SetLang("en")
	cl, pk, accounts := variants(t)
	ctx := context.Background()
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	h.Press("space") // debian
	h.Press("down")
	h.Press("down")
	h.Press("space") // os.debian
	h.Press("down")
	h.Press("space") // os:debian
	click(t, h, "[ Merge ]", "")
	h.Press("down")
	h.Press("down")
	h.Press("enter") // os:debian
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Merge debian, os.debian into os:debian?") {
		t.Fatalf("no confirmation:\n%s", s)
	}
	click(t, h, "Merge", "Cancel")
	h.Settle()
	tags, err := cl.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = tag.Name
	}
	if !slices.Equal(names, []string{"mine", "os:debian"}) {
		t.Fatalf("tags after the merge: %v\n%s", names, ansi.Strip(h.View()))
	}
	key, err := cl.GetPublicKey(ctx, pk.Id)
	if err != nil || !slices.Equal(key.Tags, []string{"mine", "os:debian"}) {
		t.Fatalf("key tags %v, %v", key.Tags, err)
	}
	if a, err := cl.GetAccount(ctx, accounts[1].Id); err != nil || !slices.Equal(a.Tags, []string{"os:debian"}) {
		t.Fatalf("account tags %v, %v", a.Tags, err)
	}
}

func TestTagPageMergeNeedsTwo(t *testing.T) {
	i18n.SetLang("en")
	cl, _, _ := variants(t)
	h := kittest.New(t, layout.NewRouter(New(cl)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	click(t, h, "[ Merge ]", "")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "at least two") {
		t.Fatalf("no hint:\n%s", s)
	}
}

// click clicks the first s on a line that also holds with.
func click(t *testing.T, h *kittest.Harness, s, with string) {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(h.View()), "\n") {
		if before, _, ok := strings.Cut(l, s); ok && strings.Contains(l, with) {
			h.Click(ansi.StringWidth(before)+1, y)
			return
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, ansi.Strip(h.View()))
}

func TestFieldSuggestsAndWarnsOfLookalikes(t *testing.T) {
	i18n.SetLang("en")
	var meta Meta
	meta.Set([]client.Tag{{Name: "os:debian"}, {Name: "webserver"}})
	f := form.New[map[string]any](Field("tags", &meta))
	f.FocusFirst()
	h := kittest.New(t, f)
	h.Type("web")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "tab webserver · new tag") {
		t.Fatalf("no suggestion:\n%s", s)
	}
	h.Press("ctrl+u")
	h.Type("debian")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "new tag · like os:debian") {
		t.Fatalf("no look-alike warning:\n%s", s)
	}
}

func TestChangeTags(t *testing.T) {
	for _, tc := range []struct {
		name              string
		have, add, remove []string
		want              []string
	}{
		{"add", []string{"a"}, []string{"b"}, nil, []string{"a", "b"}},
		{"add normalizes and dedupes", []string{"a"}, []string{" A ", "B"}, nil, []string{"a", "b"}},
		{"remove", []string{"a", "b"}, nil, []string{"a"}, []string{"b"}},
		{"remove absent", []string{"a"}, nil, []string{"x"}, []string{"a"}},
		{"both", []string{"a", "b"}, []string{"c"}, []string{"a"}, []string{"b", "c"}},
	} {
		got, err := ChangeTags(tc.have, tc.add, tc.remove)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v %v, want %v", tc.name, got, err, tc.want)
		}
	}
	if _, err := ChangeTags(nil, []string{"bad tag"}, nil); err == nil {
		t.Error("an invalid tag must fail")
	}
}

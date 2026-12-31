// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file runs random changes on a core and on a simple model of it, which
// have to agree after every one.

package core_test

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/core"
)

type modelKey struct {
	data, comment, description string
	expires                    time.Time
	tags                       []string
}

type modelAccount struct {
	user, host  string
	port        int
	description string
	active      bool
	tags        []string
}

type modelMeta struct{ color, description string }

// model is what a core should hold. Its changes return whether they work.
type model struct {
	keys     map[int]modelKey
	accounts map[int]modelAccount
	rules    map[int]api.Rule
	meta     map[string]modelMeta
}

func (m model) clone() model {
	return model{maps.Clone(m.keys), maps.Clone(m.accounts), maps.Clone(m.rules), maps.Clone(m.meta)}
}

// tag is how a tag is stored.
func tagName(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func tagSet(tags ...string) []string {
	set := map[string]bool{}
	for _, t := range tags {
		set[tagName(t)] = true
	}
	return slices.Sorted(maps.Keys(set))
}

func swapTags(have, add, remove []string) []string {
	gone := tagSet(remove...)
	return tagSet(append(slices.DeleteFunc(slices.Clone(have), func(t string) bool { return slices.Contains(gone, t) }), add...)...)
}

func (m model) taken(user, host string, port, except int) bool {
	for id, a := range m.accounts {
		if id != except && a.user == user && a.host == host && a.port == port {
			return true
		}
	}
	return false
}

func (m model) dropRules(drop func(api.Rule) bool) {
	maps.DeleteFunc(m.rules, func(_ int, r api.Rule) bool { return drop(r) })
}

func (m model) sameRule(r api.Rule) bool {
	for _, o := range m.rules {
		if o.PublicKeyId == r.PublicKeyId && o.PublicKeyTag == r.PublicKeyTag && o.AccountId == r.AccountId && o.AccountTag == r.AccountTag {
			return true
		}
	}
	return false
}

func (m model) hasTag(tag string) bool {
	_, ok := m.meta[tag]
	for _, k := range m.keys {
		ok = ok || slices.Contains(k.tags, tag)
	}
	for _, a := range m.accounts {
		ok = ok || slices.Contains(a.tags, tag)
	}
	for _, r := range m.rules {
		ok = ok || r.PublicKeyTag == tag || r.AccountTag == tag
	}
	return ok
}

func (m model) rename(from, to string) bool {
	if from == to {
		return true
	}
	if !m.hasTag(from) {
		return false
	}
	for id, k := range m.keys {
		if slices.Contains(k.tags, from) {
			k.tags = swapTags(k.tags, []string{to}, []string{from})
			m.keys[id] = k
		}
	}
	for id, a := range m.accounts {
		if slices.Contains(a.tags, from) {
			a.tags = swapTags(a.tags, []string{to}, []string{from})
			m.accounts[id] = a
		}
	}
	// of rules that became the same the oldest stays, for the longest time
	kept := map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(m.rules)) {
		r := m.rules[id]
		if r.PublicKeyTag == from {
			r.PublicKeyTag = to
		}
		if r.AccountTag == from {
			r.AccountTag = to
		}
		target := fmt.Sprint(r.PublicKeyId, r.PublicKeyTag, "|", r.AccountId, r.AccountTag)
		first, ok := kept[target]
		if !ok {
			kept[target] = id
			m.rules[id] = r
			continue
		}
		old := m.rules[first]
		if !old.ExpiresAt.IsZero() && (r.ExpiresAt.IsZero() || r.ExpiresAt.After(old.ExpiresAt)) {
			old.ExpiresAt = r.ExpiresAt
			m.rules[first] = old
		}
		delete(m.rules, id)
	}
	a, b := m.meta[to], m.meta[from]
	if a.color == "" {
		a.color = b.color
	}
	if a.description == "" {
		a.description = b.description
	}
	delete(m.meta, from)
	m.setMeta(to, a)
	return true
}

func (m model) setMeta(tag string, meta modelMeta) {
	if meta == (modelMeta{}) {
		delete(m.meta, tag)
	} else {
		m.meta[tag] = meta
	}
}

func (m model) addRule(id int, r api.Rule) bool {
	r.PublicKeyTag, r.AccountTag = tagName(r.PublicKeyTag), tagName(r.AccountTag)
	_, key := m.keys[int(r.PublicKeyId)]
	_, account := m.accounts[int(r.AccountId)]
	if r.PublicKeyId != 0 && !key || r.AccountId != 0 && !account || m.sameRule(r) ||
		r.PublicKeyId == 0 && r.PublicKeyTag == "" && r.AccountId == 0 && r.AccountTag == "" {
		return false
	}
	r.Id, r.ExpiresAt = api.RuleId(id), seconds(r.ExpiresAt)
	m.rules[id] = r
	return true
}

func seconds(t time.Time) time.Time {
	if t.IsZero() {
		return time.Time{}
	}
	return time.Unix(t.Unix(), 0).UTC()
}

// text is the model as it should look through the API.
func (m model) text(now time.Time) []string {
	var out []string
	uses := map[string]*[3]int{}
	use := func(tag string, side int) {
		if uses[tag] == nil {
			uses[tag] = &[3]int{}
		}
		uses[tag][side]++
	}
	dead := func(t time.Time) bool { return !t.IsZero() && !t.After(now) }
	for id, k := range m.keys {
		out = append(out, fmt.Sprintf("key %d %s %q %q %d %q", id, k.data, k.comment, k.description, k.expires.Unix(), k.tags))
		for _, t := range k.tags {
			use(t, 0)
		}
	}
	for id, a := range m.accounts {
		out = append(out, fmt.Sprintf("account %d %s@%s:%d %q %t %q", id, a.user, a.host, a.port, a.description, a.active, a.tags))
		for _, t := range a.tags {
			use(t, 1)
		}
		for key, k := range m.keys {
			reached, until := false, time.Time{}
			for _, r := range m.rules {
				names := (r.PublicKeyId == 0 || int(r.PublicKeyId) == key) && (r.PublicKeyTag == "" || slices.Contains(k.tags, r.PublicKeyTag)) &&
					(r.AccountId == 0 || int(r.AccountId) == id) && (r.AccountTag == "" || slices.Contains(a.tags, r.AccountTag))
				if !names || dead(r.ExpiresAt) || dead(k.expires) {
					continue
				}
				end := r.ExpiresAt
				if end.IsZero() || !k.expires.IsZero() && k.expires.Before(end) {
					end = k.expires
				}
				if !reached || end.IsZero() || !until.IsZero() && end.After(until) {
					until = end
				}
				reached = true
			}
			if reached {
				out = append(out, fmt.Sprintf("access %d to %d until %d", key, id, until.Unix()))
			}
		}
	}
	for id, r := range m.rules {
		out = append(out, fmt.Sprintf("rule %d %d%q %d%q %d", id, r.PublicKeyId, r.PublicKeyTag, r.AccountId, r.AccountTag, r.ExpiresAt.Unix()))
		for _, t := range tagSet(r.PublicKeyTag, r.AccountTag) {
			if t != "" {
				use(t, 2)
			}
		}
	}
	for t := range m.meta {
		if uses[t] == nil {
			uses[t] = &[3]int{}
		}
	}
	for t, n := range uses {
		out = append(out, fmt.Sprintf("tag %s %q %q %v", t, m.meta[t].color, m.meta[t].description, *n))
	}
	slices.Sort(out)
	return out
}

// seen is a core in the words of [model.text].
func seen(t *testing.T, c *core.Core) []string {
	t.Helper()
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var out []string
	keys, err := c.ListPublicKeys(ctx)
	check(err)
	for _, k := range keys {
		out = append(out, fmt.Sprintf("key %d %s %q %q %d %q", k.Id, k.Data, k.Comment, k.Description, k.ExpiresAt.Unix(), tagSet(k.Tags...)))
	}
	accounts, err := c.ListAccounts(ctx)
	check(err)
	for _, a := range accounts {
		out = append(out, fmt.Sprintf("account %d %s@%s:%d %q %t %q", a.Id, a.Username, a.Host, a.Port, a.Description, a.IsActive, tagSet(a.Tags...)))
		access, err := c.ListAccountAccess(ctx, a.Id)
		check(err)
		for _, x := range access {
			out = append(out, fmt.Sprintf("access %d to %d until %d", x.PublicKey.Id, a.Id, x.ExpiresAt.Unix()))
		}
	}
	rules, err := c.ListRules(ctx, true)
	check(err)
	for _, r := range rules {
		out = append(out, fmt.Sprintf("rule %d %d%q %d%q %d", r.Id, r.PublicKeyId, r.PublicKeyTag, r.AccountId, r.AccountTag, r.ExpiresAt.Unix()))
	}
	tags, err := c.ListTags(ctx)
	check(err)
	for _, x := range tags {
		out = append(out, fmt.Sprintf("tag %s %q %q %v", x.Name, x.Color, x.Description, [3]int{x.PublicKeys, x.Accounts, x.Rules}))
	}
	slices.Sort(out)
	return out
}

// differ is what only one of two states has.
func differ(got, want []string) string {
	var out []string
	for _, l := range got {
		if !slices.Contains(want, l) {
			out = append(out, "has   "+l)
		}
	}
	for _, l := range want {
		if !slices.Contains(got, l) {
			out = append(out, "wants "+l)
		}
	}
	return strings.Join(out, "\n")
}

// player makes random changes to a core and its model.
type player struct {
	*testing.T
	*rand.Rand
	c     *core.Core
	m     model
	start time.Time
	done  []string
	last  [3]int // the highest ids of keys, accounts and rules so far
}

func pick[T any](p *player, from ...T) T { return from[p.IntN(len(from))] }

func (p *player) tag() string {
	return pick(p, "web", "db", "prod", "os:debian", "team", " Web", "PROD ", "x")
}

func (p *player) tags() []string {
	tags := make([]string, p.IntN(4))
	for i := range tags {
		tags[i] = p.tag()
	}
	return tags
}

func (p *player) expiry() time.Time {
	return pick(p, time.Time{}, time.Time{}, p.start.Add(-48*time.Hour), p.start.Add(24*time.Hour), p.start.Add(72*time.Hour+300*time.Millisecond))
}

// id is mostly one that exists.
func id[V any](p *player, m map[int]V) int {
	if len(m) == 0 || p.IntN(12) == 0 {
		return 1 + p.IntN(200)
	}
	return pick(p, slices.Sorted(maps.Keys(m))...)
}

// some are up to three ids, now and then one twice.
func some[V any, ID ~int](p *player, m map[int]V) ([]ID, bool) {
	ids, all := make([]ID, 1+p.IntN(3)), true
	for i := range ids {
		n := id(p, m)
		_, ok := m[n]
		ids[i], all = ID(n), all && ok
	}
	return ids, all
}

func (p *player) rule() api.Rule {
	r := api.Rule{ExpiresAt: p.expiry()}
	switch p.IntN(5) {
	case 0, 1:
		r.PublicKeyId = api.PublicKeyId(id(p, p.m.keys))
	case 2, 3:
		r.PublicKeyTag = p.tag()
	}
	switch p.IntN(5) {
	case 0, 1:
		r.AccountId = api.AccountId(id(p, p.m.accounts))
	case 2, 3:
		r.AccountTag = p.tag()
	}
	return r
}

func (p *player) account() (api.AccountData, modelAccount) {
	d := api.AccountData{Username: pick(p, "root", "admin", "Admin", "deploy"), Host: pick(p, "web", "db", "mail", "10.0.0.1", "::1"), Port: pick(p, 22, 22, 2222),
		Description: pick(p, "", "a", "ü 🔑"), Connector: "mock", Secret: map[string]string{"succeed": "true"}, Tags: p.tags()}
	return d, modelAccount{d.Username, d.Host, d.Port, d.Description, true, tagSet(d.Tags...)}
}

// play makes one change, on a copy of the model in case it is refused.
func (p *player) play(ctx context.Context) {
	p.Helper()
	m := p.m.clone()
	var err error
	works := false
	var what string
	switch n := p.IntN(20); n {
	case 0, 1:
		k := api.NewPublicKey{Algorithm: "ssh-ed25519", Data: strings.Fields(pick(p, aliceLine, bobLine))[1], Comment: pick(p, "alice", "bob", "ü"), Description: pick(p, "", "d"),
			ExpiresAt: p.expiry(), Tags: p.tags(), AllAccounts: p.IntN(4) == 0}
		what = fmt.Sprintf("AddPublicKey %+v", k)
		var got api.PublicKey
		got, err = p.c.AddPublicKey(ctx, k)
		works = true
		m.keys[int(got.Id)] = modelKey{k.Data, k.Comment, k.Description, seconds(k.ExpiresAt), tagSet(k.Tags...)}
		if k.AllAccounts {
			works = m.addRule(p.newRule(), api.Rule{PublicKeyId: got.Id})
		}
		p.fresh(0, int(got.Id))
	case 2, 3:
		key, comment, expiry, tags := id(p, m.keys), pick(p, "alice", "new"), p.expiry(), p.tags()
		what = fmt.Sprint("EditPublicKey ", key, comment, expiry, tags)
		k, ok := m.keys[key]
		_, err = p.c.EditPublicKey(ctx, api.PublicKeyId(key), comment, "e", expiry, tags)
		if works = ok; ok {
			k.comment, k.description, k.expires, k.tags = comment, "e", seconds(expiry), tagSet(tags...)
			m.keys[key] = k
		}
	case 4:
		ids, ok := some[modelKey, api.PublicKeyId](p, m.keys)
		what = fmt.Sprint("DeletePublicKeys ", ids)
		err, works = p.c.DeletePublicKeys(ctx, ids...), ok
		for _, key := range ids {
			delete(m.keys, int(key))
			m.dropRules(func(r api.Rule) bool { return r.PublicKeyId == key })
		}
	case 5, 6, 7:
		a, want := p.account()
		what = fmt.Sprintf("AddAccount %+v", a)
		var got api.Account
		got, err = p.c.AddAccount(ctx, a)
		works = !m.taken(a.Username, a.Host, a.Port, 0)
		m.accounts[int(got.Id)] = want
		p.fresh(1, int(got.Id))
	case 8:
		account := id(p, m.accounts)
		a, want := p.account()
		what = fmt.Sprintf("EditAccount %d %+v", account, a)
		_, err = p.c.EditAccount(ctx, api.AccountId(account), a)
		old, ok := m.accounts[account]
		works = ok && !m.taken(a.Username, a.Host, a.Port, account)
		want.active = old.active
		m.accounts[account] = want
	case 9:
		ids, ok := some[modelAccount, api.AccountId](p, m.accounts)
		active := p.IntN(2) == 0
		what = fmt.Sprint("SetAccountsActive ", active, ids)
		err, works = p.c.SetAccountsActive(ctx, active, ids...), ok
		for _, account := range ids {
			a := m.accounts[int(account)]
			a.active = active
			m.accounts[int(account)] = a
		}
	case 10:
		ids, ok := some[modelAccount, api.AccountId](p, m.accounts)
		what = fmt.Sprint("DeleteAccounts ", ids)
		err, works = p.c.DeleteAccounts(ctx, ids...), ok
		for _, account := range ids {
			delete(m.accounts, int(account))
			m.dropRules(func(r api.Rule) bool { return r.AccountId == account })
		}
	case 11, 12:
		add, remove := p.tags(), p.tags()
		works = !slices.ContainsFunc(tagSet(add...), func(t string) bool { return slices.Contains(tagSet(remove...), t) })
		if n == 11 {
			ids, _ := some[modelKey, api.PublicKeyId](p, m.keys)
			what = fmt.Sprintf("ChangeKeyTags %v %q %q", ids, add, remove)
			err = p.c.ChangeKeyTags(ctx, ids, add, remove)
			for _, key := range ids {
				if k, ok := m.keys[int(key)]; ok {
					k.tags = swapTags(k.tags, add, remove)
					m.keys[int(key)] = k
				}
			}
			break
		}
		ids, _ := some[modelAccount, api.AccountId](p, m.accounts)
		what = fmt.Sprintf("ChangeAccountTags %v %q %q", ids, add, remove)
		err = p.c.ChangeAccountTags(ctx, ids, add, remove)
		for _, account := range ids {
			if a, ok := m.accounts[int(account)]; ok {
				a.tags = swapTags(a.tags, add, remove)
				m.accounts[int(account)] = a
			}
		}
	case 13:
		tag, color, text := p.tag(), pick(p, "", "red", "#0f0", "auto"), pick(p, "", " text ")
		what = fmt.Sprintf("UpdateTag %q %s %q", tag, color, text)
		err, works = p.c.UpdateTag(ctx, tag, color, text), true
		m.setMeta(tagName(tag), modelMeta{map[string]string{"#0f0": "#00ff00", "auto": ""}[color], strings.TrimSpace(text)})
		if color == "red" {
			m.setMeta(tagName(tag), modelMeta{"red", strings.TrimSpace(text)})
		}
	case 14:
		from, to := p.tag(), p.tag()
		what = fmt.Sprintf("RenameTag %q %q", from, to)
		err, works = p.c.RenameTag(ctx, from, to), m.rename(tagName(from), tagName(to))
	case 15:
		from, t := p.tag(), api.Tag{Name: p.tag(), Color: pick(p, "", "red", "blue"), Description: pick(p, "", "text")}
		what = fmt.Sprintf("EditTag %q %+v", from, t)
		err = p.c.EditTag(ctx, from, t)
		old := m.meta[tagName(from)]
		works = m.rename(tagName(from), tagName(t.Name))
		meta := m.meta[tagName(t.Name)]
		if t.Color != old.color {
			meta.color = t.Color
		}
		if t.Description != old.description {
			meta.description = t.Description
		}
		m.setMeta(tagName(t.Name), meta)
	case 16:
		names := []string{p.tag(), p.tag()}[:1+p.IntN(2)]
		what = fmt.Sprintf("DeleteTags %q", names)
		err, works = p.c.DeleteTags(ctx, names...), true
		for _, name := range tagSet(names...) {
			works = works && m.hasTag(name)
			for key, k := range m.keys {
				k.tags = swapTags(k.tags, nil, []string{name})
				m.keys[key] = k
			}
			for account, a := range m.accounts {
				a.tags = swapTags(a.tags, nil, []string{name})
				m.accounts[account] = a
			}
			m.dropRules(func(r api.Rule) bool { return r.PublicKeyTag == name || r.AccountTag == name })
			delete(m.meta, name)
		}
	case 17, 18:
		remove := []api.RuleId{}
		works = true
		if p.IntN(3) == 0 {
			remove, works = some[api.Rule, api.RuleId](p, m.rules)
		}
		create := []api.Rule{p.rule(), p.rule()}[:p.IntN(3)]
		what = fmt.Sprintf("ChangeRules %+v %v", create, remove)
		err = p.c.ChangeRules(ctx, create, remove)
		for _, r := range remove {
			delete(m.rules, int(r))
		}
		for i, r := range create {
			works = m.addRule(-1-i, r) && works
		}
		if err == nil && works {
			// the ids are the database's to choose
			rules, listErr := p.c.ListRules(ctx, true)
			if listErr != nil {
				p.Fatal(listErr)
			}
			for i := range create {
				r := m.rules[-1-i]
				delete(m.rules, -1-i)
				at := slices.IndexFunc(rules, r.SameTarget)
				if at < 0 {
					p.Fatalf("no rule %+v", r)
				}
				r.Id = rules[at].Id
				m.rules[int(r.Id)] = r
				p.fresh(2, int(r.Id))
			}
		}
	case 19:
		rule, expiry := id(p, m.rules), p.expiry()
		what = fmt.Sprint("UpdateRule ", rule, expiry)
		var got api.Rule
		got, err = p.c.UpdateRule(ctx, api.RuleId(rule), expiry)
		r, ok := m.rules[rule]
		if works = ok; ok {
			r.ExpiresAt = seconds(expiry)
			m.rules[rule] = r
			if err == nil && !got.ExpiresAt.Equal(r.ExpiresAt) {
				p.Errorf("%s: returned %s", what, got.ExpiresAt)
			}
		}
	}
	p.done = append(p.done, what)
	if works != (err == nil) {
		p.fail("%s: should work: %t, but: %v", what, works, err)
	}
	if err == nil {
		p.m = m
	}
	if d := differ(seen(p.T, p.c), p.m.text(time.Now())); d != "" {
		p.fail("after %s:\n%s", what, d)
	}
}

// newRule is the id the next rule should get.
func (p *player) newRule() int {
	rules, err := p.c.ListRules(p.Context(), true)
	if err != nil {
		p.Fatal(err)
	}
	last := 0
	for _, r := range rules {
		last = max(last, int(r.Id))
	}
	return last
}

// fresh fails if a new record has the id of one before it.
func (p *player) fresh(kind, id int) {
	if id != 0 && id <= p.last[kind] {
		p.fail("id %d was used before", id)
	}
	p.last[kind] = max(p.last[kind], id)
}

func (p *player) fail(format string, args ...any) {
	p.Helper()
	p.Fatalf(format+"\nthe changes were\n%s", append(args, strings.Join(p.done[max(0, len(p.done)-12):], "\n"))...)
}

// games is how many games of which length to play; KEYMASTER_TEST_GAMES sets
// their number for a longer run.
func games(t *testing.T, engine clienttest.Engine) int {
	if n, err := strconv.Atoi(os.Getenv("KEYMASTER_TEST_GAMES")); err == nil {
		return n
	}
	if engine == clienttest.SQLite {
		return 12
	}
	return 3
}

func TestRandomChangesDoWhatTheySay(t *testing.T) {
	t.Parallel()
	for _, engine := range clienttest.Engines() {
		for seed := range games(t, engine) {
			t.Run(fmt.Sprintf("%s/%d", engine, seed), func(t *testing.T) {
				t.Parallel()
				p := &player{T: t, Rand: rand.New(rand.NewPCG(uint64(seed), 0)), c: openOn(t, engine), start: time.Now(),
					m: model{map[int]modelKey{}, map[int]modelAccount{}, map[int]api.Rule{}, map[string]modelMeta{}}}
				ctx := t.Context()
				for round := range 4 {
					p.done = append(p.done, "--- by hand")
					for range 40 {
						p.play(ctx)
					}
					p.device(ctx, round)
				}
				p.backup(ctx, engine)
			})
		}
	}
}

// device lets a device make changes, which a rollback has to undo entirely.
func (p *player) device(ctx context.Context, round int) {
	d, err := p.c.AddDevice(ctx, fmt.Sprint("device ", round), aliceLine)
	if err != nil {
		p.Fatal(err)
	}
	before := p.m.clone()
	p.done = append(p.done, "--- by a device")
	phone := api.WithActor(ctx, api.Actor{User: "phone", Device: d.Id})
	for range 1 + p.IntN(25) {
		p.play(phone)
	}
	since := p.start.Add(-time.Hour)
	preview, err := p.c.PreviewRollback(ctx, d.Id, since)
	if err != nil {
		p.fail("preview: %v", err)
	}
	if d := differ(seen(p.T, p.c), p.m.text(time.Now())); d != "" {
		p.fail("the preview changed\n%s", d)
	}
	done, err := p.c.RollbackDevice(ctx, d.Id, since, preview.Digest)
	if err != nil {
		p.fail("rollback: %v", err)
	}
	p.m = before
	if d := differ(seen(p.T, p.c), p.m.text(time.Now())); d != "" {
		p.fail("the rollback left\n%s", d)
	}
	if len(done.Kept) != 0 {
		p.fail("nobody else changed anything, but the rollback kept %+v", done.Kept)
	}
	if err := p.c.RemoveDevice(ctx, d.Id); err != nil {
		p.Fatal(err)
	}
}

// backup restores a backup into another database.
func (p *player) backup(ctx context.Context, engine clienttest.Engine) {
	var saved, again bytes.Buffer
	if err := p.c.ExportData(ctx, &saved, api.ExportOptions{Audit: true}); err != nil {
		p.Fatal(err)
	}
	other := openOn(p.T, engine)
	if _, err := other.CreatePublicKey(ctx, bobLine, "gone", "", time.Time{}); err != nil {
		p.Fatal(err)
	}
	for _, c := range []*core.Core{other, p.c} {
		if err := c.ImportData(ctx, bytes.NewReader(saved.Bytes())); err != nil {
			p.fail("restore: %v", err)
		}
		if d := differ(seen(p.T, c), p.m.text(time.Now())); d != "" {
			p.fail("the restored backup has\n%s", d)
		}
	}
	if err := other.ExportData(ctx, &again, api.ExportOptions{}); err != nil {
		p.Fatal(err)
	}
	if err := p.c.ImportData(ctx, &again); err != nil {
		p.fail("restore of the restored: %v", err)
	}
	p.play(ctx)
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

func TestChangeKeyTagsRefusesBothAndSkipsUnchanged(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	var ids []client.PublicKeyId
	for _, k := range f.Keys {
		ids = append(ids, k.Id)
	}
	if err := cl.ChangeKeyTags(ctx, ids, []string{"x"}, []string{"x"}); err == nil {
		t.Fatal("adding and removing a tag at once must fail")
	}
	if err := cl.ChangeKeyTags(ctx, ids, []string{"bulk"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if k, err := cl.GetPublicKey(ctx, id); err != nil || !slices.Contains(k.Tags, "bulk") {
			t.Fatalf("key %+v, %v", k, err)
		}
	}
}

func TestEditTagMergesAndMergeTags(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	before, err := cl.ListTags(ctx)
	if err != nil || len(before) < 2 {
		t.Fatalf("fixture tags %v, %v", before, err)
	}
	a, b := before[0], before[1]
	if err := cl.EditTag(ctx, a.Name, client.Tag{Name: a.Name, Color: "red", Description: "  first  "}); err != nil {
		t.Fatal(err)
	}
	if got, _ := client.FindTag(ctx, cl, a.Name); got.Color != "red" || got.Description != "first" {
		t.Fatalf("edited %+v", got)
	}
	if err := cl.MergeTags(ctx, []string{b.Name}, a.Name); err != nil {
		t.Fatal(err)
	}
	after, _ := cl.ListTags(ctx)
	if slices.ContainsFunc(after, func(t client.Tag) bool { return t.Name == b.Name }) {
		t.Fatalf("%s still there", b.Name)
	}
}

func TestLookAlikes(t *testing.T) {
	got := client.LookAlikes([]client.Tag{{Name: "web-server"}, {Name: "webserver"}, {Name: "db"}})
	if len(got["web-server"]) != 1 || len(got["db"]) != 0 {
		t.Fatalf("look-alikes %v", got)
	}
}

func TestATagIsCreatedBeforeItIsUsed(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	if err := client.CreateTag(ctx, cl, client.Tag{Name: " Site:Berlin "}); err != nil {
		t.Fatal(err)
	}
	tags, err := cl.ListTags(ctx)
	if err != nil || len(tags) != 1 || tags[0].Name != "site:berlin" || tags[0].Color != client.TagColor("site:berlin", "") {
		t.Fatalf("tags %+v, %v", tags, err)
	}
	if err := client.CreateTag(ctx, cl, client.Tag{Name: "site:berlin", Color: "red"}); err == nil {
		t.Fatal("created twice")
	}
	if err := client.DeleteTag(ctx, cl, "site:berlin"); err != nil {
		t.Fatal(err)
	}
	if tags, _ := cl.ListTags(ctx); len(tags) != 0 {
		t.Fatalf("still there: %+v", tags)
	}
}

func TestDeleteTagTakesItsRulesAlong(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	tags, _ := cl.ListTags(ctx)
	i := slices.IndexFunc(tags, func(t client.Tag) bool { return t.Rules > 0 && t.PublicKeys+t.Accounts > 0 })
	if i < 0 {
		t.Fatal("the fixture has no tag with a rule")
	}
	name := tags[i].Name
	before, _ := cl.ListRules(ctx, true)
	keys, _ := cl.ListPublicKeys(ctx)
	if err := client.DeleteTag(ctx, cl, name); err != nil {
		t.Fatal(err)
	}
	if got, _ := client.FindTag(ctx, cl, name); got != (client.Tag{Name: name}) {
		t.Errorf("left: %+v", got)
	}
	after, _ := cl.ListRules(ctx, true)
	if len(after) != len(before)-tags[i].Rules {
		t.Errorf("%d rules of %d left, want %d fewer", len(after), len(before), tags[i].Rules)
	}
	if left, _ := cl.ListPublicKeys(ctx); len(left) != len(keys) {
		t.Error("keys are gone")
	}
}

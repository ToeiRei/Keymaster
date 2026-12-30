// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ruleset

import (
	"reflect"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestLinkOf(t *testing.T) {
	now := time.Now()
	k := client.PublicKey{Id: 1, Tags: []string{"mine"}}
	a := client.Account{Id: 2, Tags: []string{"prod"}}
	direct := client.Rule{Id: 1, PublicKeyId: 1, AccountId: 2, ExpiresAt: now.Add(-time.Hour)}
	byTag := client.Rule{Id: 2, PublicKeyTag: "mine", AccountId: 2}
	toAll := client.Rule{Id: 3, PublicKeyId: 1}
	l := LinkOf([]client.Rule{direct, byTag, toAll,
		{Id: 4, PublicKeyId: 1, AccountTag: "prod", ExpiresAt: now.Add(-time.Hour)},
		{Id: 5, PublicKeyId: 9, AccountId: 2}, {Id: 6, PublicKeyId: 1, AccountId: 9},
	}, k, a, now)
	if want := (Link{direct, []client.Rule{byTag, toAll}}); !reflect.DeepEqual(l, want) {
		t.Fatalf("got %+v, want %+v", l, want)
	}
	if l.Linked(now) {
		t.Fatal("an expired rule is no link")
	}
}

func TestRelink(t *testing.T) {
	now := time.Now()
	live := Link{client.Rule{Id: 7, PublicKeyId: 1, AccountId: 2, ExpiresAt: now.Add(time.Hour)}, nil}
	lapsed := Link{client.Rule{Id: 8, PublicKeyId: 1, AccountId: 2, ExpiresAt: now.Add(-time.Hour)}, nil}
	created := []client.Rule{{PublicKeyId: 1, AccountId: 2}}
	for name, tt := range map[string]struct {
		link Link
		on   bool
		want Relink
	}{
		"new":           {Link{}, true, Relink{created, nil}},
		"never linked":  {Link{}, false, Relink{}},
		"kept":          {live, true, Relink{}},
		"taken":         {live, false, Relink{nil, []client.RuleId{7}}},
		"renewed":       {lapsed, true, Relink{created, []client.RuleId{8}}},
		"stays expired": {lapsed, false, Relink{}},
	} {
		var got Relink
		got.Set(1, 2, tt.link, tt.on, now)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}
	}
}

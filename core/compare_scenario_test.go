// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the comparison from end to end: what differs on each host,
// also after rules change.

package core_test

import (
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// changes are the changed keys of d by comment.
func changes(d client.Difference) map[string]client.ChangeReason {
	out := map[string]client.ChangeReason{}
	for _, k := range d.Changed() {
		out[k.Comment] = k.Reason
	}
	return out
}

func TestCompareTellsWhatDiffersOnEachTarget(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, mallory := Key("alice"), Key("bob"), Key("mallory")
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(alice, bob, web, db, mail, Rule(alice, AllAccounts), Rule(bob, web), Deployed(web, db, mail))
		km.Target(web).ChangedByHand(alice, mallory)
		km.Target(mail).Down()

		differences, run := km.Compare(web, db, mail)

		run.ShouldFailFor(web, "errors.client.out_of_sync")
		run.ShouldSucceedFor(db)
		run.ShouldFailFor(mail, stub.ErrDown)
		if len(differences) != 2 {
			t.Fatalf("%d differences, want web and db", len(differences))
		}
		if d := differences[0]; d.InSync || len(d.Changed()) < 2 || changes(d)["bob"] != client.ReasonRule || changes(d)["mallory"] != client.ReasonUnknown {
			t.Errorf("web: %+v", d)
		}
		if d := differences[1]; !d.InSync || !d.Detailed || len(d.Changed()) != 0 || len(d.Keys) != 1 {
			t.Errorf("db: %+v", d)
		}
		km.ShouldBeDirty(web)
		km.ShouldBeClean(db)
		km.Audit().ShouldContain(Entry("account.verify.requested"))
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", web, "result", "error"))
	})
}

func TestCompareKeepsTheOrderAskedFor(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(web, db, mail, Deployed(web, db, mail))

		there, run := km.Compare(web, db, mail)
		run.ShouldSucceedFor(web, db, mail)
		back, run := km.Compare(mail, db, web)
		run.ShouldSucceedFor(web, db, mail)

		if len(there) != 3 || len(back) != 3 {
			t.Fatalf("%d and %d differences, want 3", len(there), len(back))
		}
		for i := range there {
			if there[i].Account != back[2-i].Account {
				t.Fatalf("%d is %d one way, %d the other", i, there[i].Account, back[2-i].Account)
			}
		}
	})
}

func TestCompareBeforeADeployShowsTheRuleChanges(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, carol := Key("alice"), Key("bob"), Key("carol")
		web := Account("web")
		km.Given(alice, bob, carol, web, Rule(alice, web), Rule(bob, web), Deployed(web))
		km.Delete(Rule(bob, web))
		km.Create(Rule(carol, web))

		differences, outcome := km.Compare(web)

		outcome.ShouldFailFor(web, "errors.client.out_of_sync")
		got := changes(differences[0])
		if len(got) != 2 || got["bob"] != client.ReasonNoRule || got["carol"] != client.ReasonRule {
			t.Fatalf("changes = %v", got)
		}
		km.Target(web).ShouldAuthorize(alice, bob) // nothing was written
		km.Deploy(web).ShouldSucceed()
		differences, outcome = km.Compare(web)
		outcome.ShouldSucceedFor(web)
		if !differences[0].InSync || len(differences[0].Changed()) != 0 {
			t.Fatalf("after the deploy: %+v", differences[0])
		}
	})
}

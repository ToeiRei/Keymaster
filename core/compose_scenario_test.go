// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestChangingTagsKeepsTheOthersAndSkipsUnchangedAndMissing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("old", "mine"), Key("bob").Tagged("new")
		web, db := Account("web").Tagged("old"), Account("db")
		km.Given(alice, bob, web, db)

		km.Try().ChangeTags([]string{" New "}, []string{"old"}, alice, bob, Key("ghost")).ShouldSucceed()
		km.Try().ChangeTags(nil, []string{"old"}, web, db).ShouldSucceed()

		km.ShouldHave(alice.Tagged("mine", "new"), bob, web.Tagged(), db)
		km.Audit().ShouldBe(
			Entry("public_key.tags").Exactly("id", alice, "added", "new", "removed", "old"),
			Entry("account.tags").Exactly("id", web, "added", "", "removed", "old"),
		)
	})
}

func TestARefusedTagChangeChangesNoRecord(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice"), Key("bob")
		km.Given(alice, bob)

		km.Try().ChangeTags([]string{"x"}, []string{"x"}, alice).ShouldFailWith("tags.change.both")
		km.Try().ChangeTags([]string{"bad tag"}, nil, alice, bob).ShouldFailWith("errors.client.tag_invalid")

		km.ShouldHave(alice, bob)
		km.Audit().ShouldBeEmpty()
	})
}

func TestAddingWithABadTagAddsNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")

		km.Try().Add(alice.Tagged("bad tag")).ShouldFailWith("errors.client.tag_invalid")
		km.Try().Add(web.Tagged("bad tag")).ShouldFailWith("errors.client.tag_invalid")

		km.Keys().ShouldBeEmpty()
		km.Accounts().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestAddingStoresTheRecordWithItsTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("a"), Account("web").Tagged("b")

		km.Try().Add(alice).ShouldSucceed()
		km.Try().Add(web).ShouldSucceed()

		km.ShouldHave(alice, web)
	})
}

func TestActivatingSeveralAccountsIsAllOrNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db := Account("web"), Account("db")
		km.Given(web, db)

		km.Try().SetActive(false, web, Account("ghost")).ShouldFailWith("errors.client.account_not_found")
		km.ShouldHave(web, db)
		km.Audit().ShouldBeEmpty()

		km.Try().SetActive(false, web, db).ShouldSucceed()
		km.ShouldHave(web.Inactive(), db.Inactive())
	})
}

func TestDeletingSeveralRulesIsAllOrNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		one, two := Rule(alice, web), Rule(alice, AllAccounts)
		km.Given(alice, web, one, two)

		km.Try().Delete(one, two, Rule(AllKeys, web)).ShouldFailWith("errors.client.rule_not_found")
		km.ShouldHave(one, two)
		km.Audit().ShouldBeEmpty()

		km.Delete(one, two)
		km.ShouldNotHave(one, two)
	})
}

func TestEditingATagIntoAnotherKeepsTheOthersMetadata(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Tagged("lab")
		km.Given(alice, Tag("lab"), Tag("test").Colored("red").Described("kept"))

		km.Try().EditTag("lab", Tag("test")).ShouldSucceed()

		km.ShouldHave(alice.Tagged("test"), Tag("test").Colored("red").Described("kept").Used(1, 0, 0))
	})
}

func TestMergingTagsIsAllOrNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("a"), Account("web").Tagged("b")
		km.Given(alice, web)

		km.Try().MergeTags("c", "a", "nobody").ShouldFailWith("errors.client.tag_not_found")
		km.ShouldHave(alice, web)

		km.Try().MergeTags("c", "a", "b").ShouldSucceed()
		km.ShouldHave(alice.Tagged("c"), web.Tagged("c"))
	})
}

func TestDeletingATagTakesItsRulesAlong(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("lab", "mine"), Key("bob").Tagged("lab")
		web, db := Account("web").Tagged("os:debian"), Account("db")
		byKey, byAccount := Rule(KeysTagged("lab"), db), Rule(alice, AccountsTagged("lab"))
		other := Rule(KeysTagged("mine"), AccountsTagged("os:debian"))
		km.Given(alice, bob, web, db, byKey, byAccount, other, Tag("lab").Colored("red"))

		km.Try().DeleteTags("lab", "nobody").ShouldFailWith("errors.client.tag_not_found")
		km.ShouldHave(alice, bob, byKey, byAccount)
		km.Audit().ShouldBeEmpty()

		km.Try().DeleteTags("lab").ShouldSucceed()

		km.ShouldHave(alice.Tagged("mine"), Key("bob"), web, other)
		km.ShouldNotHave(Tag("lab"))
		km.Rules().ShouldBe(other)
		km.KeysFor(db).ShouldBe()
		km.KeysFor(web).ShouldBe(alice)
		km.Audit().ShouldBe(Entry("tag.delete").With("name", "lab"))
	})
}

func TestChangingRulesIsAllOrNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web, db := Key("alice"), Account("web"), Account("db")
		onWeb, onDb := Rule(alice, web), Rule(alice, db)
		km.Given(alice, web, db, onWeb)

		km.Try().ChangeRules([]RuleSpec{onDb}, []RuleSpec{onWeb, Rule(AllKeys, web)}).ShouldFailWith("errors.client.rule_not_found")
		km.Try().ChangeRules([]RuleSpec{onDb, onDb}, []RuleSpec{onWeb}).ShouldFailWith("errors.client.rule_exists")
		km.Rules().ShouldBe(onWeb)
		km.Audit().ShouldBeEmpty()

		km.Try().ChangeRules([]RuleSpec{onDb}, []RuleSpec{onWeb}).ShouldSucceed()
		km.Rules().ShouldBe(onDb)
	})
}

func TestChangingRulesCanReplaceOne(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		lapsed := Rule(alice, web).Until(Ago(Hour))
		km.Given(alice, web, lapsed)

		km.Try().ChangeRules([]RuleSpec{Rule(alice, web)}, []RuleSpec{lapsed}).ShouldSucceed()

		km.Rules().IncludingExpired().ShouldBe(Rule(alice, web))
	})
}

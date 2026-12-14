// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"strings"
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestTagsAreStoredNormalizedAndSorted(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)

		km.SetTags(alice, "Nitrokey", "  Mine ", "mine")
		km.SetTags(web, "site:Berlin", "os:debian")

		km.ShouldHave(alice.Tagged("mine", "nitrokey"), web.Tagged("os:debian", "site:berlin"))
		km.Tags().ShouldBe(Tag("mine"), Tag("nitrokey"), Tag("os:debian"), Tag("site:berlin"))
	})
}

func TestInvalidTagsAreRefusedAndChangeNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("mine"), Account("web")
		km.Given(alice, web)

		km.Try().SetTags(alice, "fine", "bad tag").ShouldFailWith("errors.client.tag_invalid")
		km.Try().SetTags(alice, "-dash-first").ShouldFailWith("errors.client.tag_invalid")
		km.Try().SetTags(alice, "  ").ShouldFailWith("errors.client.tag_empty")
		km.Try().SetTags(web, strings.Repeat("x", 65)).ShouldFailWith("errors.client.tag_too_long")
		km.Try().SetTags(Key("ghost"), "mine").ShouldFailWith("errors.client.public_key_not_found")
		km.Try().SetTags(Account("ghost"), "mine").ShouldFailWith("errors.client.account_not_found")

		km.ShouldHave(alice, web)
		km.Audit().ShouldBeEmpty()
	})
}

func TestSettingTagsIsAuditedWithWhatChanged(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("a", "b"), Account("web").Tagged("prod")
		km.Given(alice, web)

		km.Update(alice.Tagged("b", "c"), web.Tagged())

		km.ShouldHave(alice.Tagged("b", "c"), web.Tagged())
		km.Audit().ShouldContain(Entry("public_key.tags").Exactly("id", alice, "added", "c", "removed", "a"))
		km.Audit().ShouldContain(Entry("account.tags").Exactly("id", web, "added", "", "removed", "prod"))
	})
}

func TestSettingTheSameTagsAgainWritesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("a", "b"), Account("web").Tagged("prod")
		km.Given(alice, web)

		km.SetTags(alice, "B", "a", "b")
		km.SetTags(web, " prod ")

		km.Audit().ShouldBeEmpty()
	})
}

func TestTaggingAnAccountBringsAndTakesTheKeysOfItsRules(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		ansible, web := Key("ansible").Tagged("ansible"), Account("web")
		debian := Rule(KeysTagged("ansible"), AccountsTagged("os:debian"))
		km.Given(ansible, web, Deployed(web))

		km.Create(debian)
		km.ShouldBeClean(web) // a rule for a tag nobody has changes nothing

		km.Update(web.Tagged("os:debian", "site:berlin"))
		km.ShouldBeDirty(web)
		km.DirtyAccounts().ShouldBe(web)
		km.AccessOf(web).ShouldBe(Access(ansible).Via(debian))

		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(ansible)
		km.ShouldBeClean(web)

		km.Update(web.Tagged("site:berlin"))
		km.ShouldBeDirty(web)
		km.AccessOf(web).ShouldBeEmpty()
	})
}

func TestAKeyTaggedAfterARuleReachesTheAccountsOnTheNextDeploy(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice"), Key("bob").Tagged("admins")
		web, db := Account("web").Tagged("prod"), Account("db")
		km.Given(alice, bob, web, db, Rule(KeysTagged("admins"), AccountsTagged("prod")), Deployed(web, db))

		km.Update(alice.Tagged("admins"))

		km.DirtyAccounts().ShouldBe(web)
		km.ShouldBeClean(db)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(alice, bob)
	})
}

func TestTagMetadataIsListedWithWhatUsesTheTag(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("mine", "nitrokey"), Key("bob").Tagged("nitrokey")
		web := Account("web").Tagged("os:debian")
		km.Given(alice, bob, web, Rule(KeysTagged("mine"), AccountsTagged("os:debian")), Rule(KeysTagged("lab"), web))

		km.Create(Tag("Mine").Described("  my own keys, all of them "), Tag("os:debian").Colored("#ABC"), Tag("empty").Colored("Blue"))

		km.ShouldHave(
			Tag("mine").Described("my own keys, all of them").Used(1, 0, 1),
			Tag("os:debian").Colored("#aabbcc").Used(0, 1, 1),
			Tag("nitrokey").Used(2, 0, 0),
			Tag("lab").Used(0, 0, 1),
			Tag("empty").Colored("blue").Used(0, 0, 0),
		)
		km.Tags().ShouldBe(Tag("mine"), Tag("os:debian"), Tag("nitrokey"), Tag("lab"), Tag("empty"))
		km.Audit().ShouldBe(
			Entry("tag.update").Exactly("name", "mine", "color", "", "description", "my own keys, all of them"),
			Entry("tag.update").Exactly("name", "os:debian", "color", "#aabbcc", "description", ""),
			Entry("tag.update").Exactly("name", "empty", "color", "blue", "description", ""),
		)
	})
}

func TestTheAutoColorIsNoColor(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Given(Tag("lab").Colored("red").Described("the lab"))

		km.Update(Tag("lab").Colored("auto").Described("the lab"))

		km.ShouldHave(Tag("lab").Described("the lab"))
	})
}

func TestInvalidTagMetadataIsRefused(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Try().Create(Tag("lab").Colored("purple")).ShouldFailWith("errors.client.tag_color_invalid")
		km.Try().Create(Tag("lab").Colored("#abcd")).ShouldFailWith("errors.client.tag_color_invalid")
		km.Try().Create(Tag("lab").Described("one\nline")).ShouldFailWith("errors.client.tag_description_invalid")
		km.Try().Create(Tag("lab").Described("bell\a")).ShouldFailWith("errors.client.tag_description_invalid")
		km.Try().Create(Tag("bad tag").Colored("red")).ShouldFailWith("errors.client.tag_invalid")

		km.Tags().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestUpdatingATagWithNothingClearsItsMetadata(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Tagged("mine")
		km.Given(alice, Tag("mine").Colored("green").Described("my keys"), Tag("lab").Colored("red"))

		km.Update(Tag("mine"), Tag("lab"))

		km.ShouldHave(Tag("mine").Used(1, 0, 0)) // still in use
		km.ShouldNotHave(Tag("lab"))             // nothing left of it
		km.Audit().ShouldBe(
			Entry("tag.update").Exactly("name", "mine", "color", "", "description", ""),
			Entry("tag.update").Exactly("name", "lab", "color", "", "description", ""),
		)
	})
}

func TestUpdatingATagToWhatItIsWritesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Given(Tag("lab").Colored("red").Described("the lab"))

		km.Update(Tag("Lab").Colored(" RED ").Described(" the lab "))

		km.Audit().ShouldBeEmpty()
	})
}

func TestRenamingATagMovesItEverywhere(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("mine", "nitrokey"), Account("web").Tagged("mine")
		km.Given(alice, web, Rule(KeysTagged("mine"), AccountsTagged("mine")), Tag("mine").Colored("green"))

		km.RenameTag("Mine", "Yours")

		km.ShouldHave(
			alice.Tagged("nitrokey", "yours"),
			web.Tagged("yours"),
			Rule(KeysTagged("yours"), AccountsTagged("yours")),
			Tag("yours").Colored("green").Used(1, 1, 1),
		)
		km.ShouldNotHave(Tag("mine"), Rule(KeysTagged("mine"), AccountsTagged("mine")))
		km.Audit().ShouldBe(Entry("tag.rename").Exactly("from", "mine", "to", "yours", "mergedRules", ""))
	})
}

func TestRenamingOntoATagInUseMergesTheTwo(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("mine", "nitrokey"), Key("bob").Tagged("mine")
		web := Account("web").Tagged("os:debian")
		mine := Rule(KeysTagged("mine"), AccountsTagged("os:debian")).Until(Ago(Hour))
		nitrokey := Rule(KeysTagged("nitrokey"), AccountsTagged("os:debian"))
		km.Given(alice, bob, web, mine, nitrokey,
			Tag("mine").Colored("green").Described("my keys"), Tag("nitrokey").Colored("red"))

		km.RenameTag("mine", "nitrokey")

		km.ShouldHave(
			alice.Tagged("nitrokey"),
			bob.Tagged("nitrokey"),
			// the merged rule lasts as long as the longer of both
			Rule(KeysTagged("nitrokey"), AccountsTagged("os:debian")),
			// the tag keeps its own color and takes the description it lacked
			Tag("nitrokey").Colored("red").Described("my keys").Used(2, 0, 1),
		)
		km.Rules().IncludingExpired().ShouldBe(Rule(KeysTagged("nitrokey"), AccountsTagged("os:debian")))
		km.ShouldNotHave(Tag("mine"))
		km.Audit().ShouldBe(Entry("tag.rename").With("from", "mine", "to", "nitrokey", "mergedRules", Ids(Former(nitrokey))))
		km.KeysFor(web).ShouldBe(alice, bob)
	})
}

func TestRenamingATagNothingUsesFails(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Tagged("mine")
		km.Given(alice)

		km.Try().RenameTag("nobody", "mine").ShouldFailWith("errors.client.tag_not_found")
		km.Try().RenameTag("mine", "bad tag").ShouldFailWith("errors.client.tag_invalid")
		km.RenameTag("mine", " MINE ") // the same tag: nothing to do

		km.ShouldHave(alice)
		km.Audit().ShouldBeEmpty()
	})
}

func TestATagWithOnlyMetadataCanBeRenamed(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Given(Tag("lab").Described("the lab"))

		km.RenameTag("lab", "workshop")

		km.ShouldHave(Tag("workshop").Described("the lab").Used(0, 0, 0))
		km.ShouldNotHave(Tag("lab"))
	})
}

func TestDeletingRecordsDropsTheirTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("mine"), Account("web").Tagged("prod")
		km.Given(alice, web, Rule(KeysTagged("mine"), AllAccounts))

		km.Delete(alice, web)

		km.ShouldHave(Tag("mine").Used(0, 0, 1))
		km.ShouldNotHave(Tag("prod"))
		km.Tags().ShouldBe(Tag("mine"))
	})
}

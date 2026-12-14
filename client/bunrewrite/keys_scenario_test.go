// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestKeysKeepEverythingTheyWereCreatedWith(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Described("laptop").Expires(In(30 * Day))
		ops := Key("ops").Tagged("admins", "oncall")

		km.Create(alice, ops)

		km.ShouldHave(alice, ops)
		km.Keys().ShouldBe(alice, ops)
		km.Audit().ShouldBe(
			Entry("public_key.create").Exactly("id", alice, "algorithm", "ssh-ed25519", "data", alice.Data(), "comment", "alice", "description", "laptop", "expiresAt", In(30*Day)),
			Entry("public_key.create").With("id", ops, "comment", "ops", "expiresAt", Never),
			Entry("public_key.tags").Exactly("id", ops, "added", "admins, oncall", "removed", ""),
		)
	})
}

func TestKeysMayShareACommentAndAreListedByComment(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		rackOne := Key("rack-one").Comment("root@PVE").Described("rack one")
		rackTwo := Key("rack-two").Comment("root@PVE").Described("rack two")
		zed, alpha := Key("zed"), Key("alpha").Comment("Alpha")

		km.Create(zed, rackOne, alpha, rackTwo)

		km.ShouldHave(rackOne, rackTwo)
		km.Keys().ShouldBeInOrder(alpha, rackOne, rackTwo, zed)
	})
}

func TestUpdatingAKeyReplacesItsAttributes(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Expires(In(Day)).Tagged("laptops", "staff")
		km.Given(alice)

		renamed := alice.Comment("alice2").Described("new laptop").Expires(Never).Tagged("admins", "staff")
		km.Update(renamed)

		km.ShouldHave(renamed)
		km.Audit().ShouldBe(
			Entry("public_key.update").Exactly("id", alice, "comment", "alice2", "description", "new laptop", "expiresAt", Never),
			Entry("public_key.tags").Exactly("id", alice, "added", "admins", "removed", "laptops"),
		)
	})
}

func TestDeletingKeysRemovesTheRulesNamingThem(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("admins"), Key("bob")
		web := Account("web")
		km.Given(alice, bob, web, Rule(alice, web), Rule(bob, web), Rule(KeysTagged("admins"), web))

		km.Delete(alice)

		km.ShouldNotHave(alice, Rule(alice, web))
		km.Keys().ShouldBe(bob)
		km.Rules().IncludingExpired().ShouldBe(Rule(bob, web), Rule(KeysTagged("admins"), web))
		km.KeysFor(web).ShouldBe(bob)
		km.Audit().ShouldBe(Entry("public_key.delete").Exactly("ids", Ids(alice), "rules", Ids(Rule(alice, web))))
	})
}

func TestDeletingAKeyThatDoesNotExistDeletesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice")
		km.Given(alice)

		km.Try().Delete(alice, Key("ghost")).ShouldFailWith("errors.client.public_keys_delete_missing")

		km.Keys().ShouldBe(alice)
		km.Audit().ShouldBeEmpty()
	})
}

func TestAMalformedKeyIsRefused(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Try().CreateKeyFromLine("not a key").ShouldFailWith(Containing("invalid public key"))
		km.Try().CreateKeyFromLine("ssh-ed25519 !!!").ShouldFailWith(Containing("invalid public key"))

		km.Keys().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestAKeyDeletedAndCreatedAgainIsAuditedUnderBothIds(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice")
		km.Given(alice)

		km.Delete(alice)
		km.Create(alice)

		km.ShouldHave(alice)
		km.Audit().ShouldBe(
			Entry("public_key.delete").With("ids", Ids(Former(alice))),
			Entry("public_key.create").With("id", alice),
		)
	})
}

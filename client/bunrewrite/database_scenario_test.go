// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"context"
	"testing"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestATransactionCommitsEverythingTogether(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops, web := Key("alice"), Key("ops").Tagged("admins"), Account("web")

		km.InTransaction(func(tx *Keymaster) error {
			tx.Create(alice, ops, web, Rule(alice, web).Until(In(Day)), Rule(KeysTagged("admins"), AllAccounts))
			tx.Deactivate(web)
			return nil
		})

		km.ShouldHave(alice, ops, web.Inactive(), Rule(alice, web).Until(In(Day)), Rule(KeysTagged("admins"), AllAccounts))
		km.Audit().ShouldBe(
			Entry("public_key.create").With("id", alice),
			Entry("public_key.create").With("id", ops),
			Entry("account.create").With("id", web),
			Entry("public_key.tags").With("id", ops, "added", "admins"),
			Entry("rule.create").With("publicKeyId", alice, "accountId", web, "expiresAt", In(Day)),
			Entry("rule.create").With("publicKeyTag", "admins", "allAccounts", true),
			Entry("account.set_active").With("id", web, "active", false),
		)
	})
}

func TestARolledBackTransactionLeavesNothingBehind(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, web := Key("alice"), Key("bob"), Account("web")
		km.Given(bob)

		km.InTransaction(func(tx *Keymaster) error {
			tx.Create(alice, web, Rule(alice, web))
			tx.Update(bob.Tagged("admins"))
			tx.Delete(bob)
			return ErrRollback
		})

		km.ShouldNotHave(alice, web, Rule(alice, web), Tag("admins"))
		km.ShouldHave(bob)
		km.Keys().ShouldBe(bob)
		km.Accounts().ShouldBeEmpty()
		km.Rules().IncludingExpired().ShouldBeEmpty()
		km.Tags().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestAFailingTransactionReportsItsError(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(web)

		km.Try().InTransaction(func(tx *Keymaster) error {
			tx.Create(alice)
			return tx.Try().Activate(Account("ghost")).Err()
		}).ShouldFailWith("errors.client.account_not_found")

		km.ShouldNotHave(alice)
		km.Audit().ShouldBeEmpty()
	})
}

func TestASecondClientCannotOpenADatabaseInUse(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice")
		km.Given(alice)

		km.Try().Open().ShouldFailWith(db.ErrLocked)

		km.ShouldHave(alice)
	})
}

func TestMaintainingTheDatabaseKeepsItsData(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Described("laptop"), Account("web")
		web = web.Tagged("prod")
		km.Given(alice, web, Rule(alice, AccountsTagged("prod")).Until(In(Day)), Tag("prod").Colored("red"))

		km.Maintain()

		km.ShouldHave(alice, web, Rule(alice, AccountsTagged("prod")).Until(In(Day)), Tag("prod").Colored("red").Used(0, 1, 1))
		km.Audit().ShouldBeEmpty()
	})
}

func TestACancelledCallChangesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		cancelled := km.Cancelled()

		cancelled.Try().Create(Key("bob")).ShouldFailWith(context.Canceled)
		cancelled.Try().Delete(alice).ShouldFailWith(context.Canceled)
		cancelled.Try().Deploy(web).ShouldFailWith(context.Canceled)
		cancelled.Try().ListKeys().ShouldFailWith(context.Canceled)
		cancelled.Try().ListAccounts().ShouldFailWith(context.Canceled)
		cancelled.Try().ListRules().ShouldFailWith(context.Canceled)
		cancelled.Try().ListTags().ShouldFailWith(context.Canceled)
		cancelled.Try().SetTags(alice, "admins").ShouldFailWith(context.Canceled)

		km.Keys().ShouldBe(alice)
		km.ShouldHave(alice)
		km.Target(web).ShouldNotHaveBeenContacted()
		km.Audit().ShouldBeEmpty()
	})
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestRulesGiveKeysToAccounts(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, ops := Key("alice"), Key("bob"), Key("ops")
		web, db := Account("web"), Account("db")
		km.Given(alice, bob, ops, web, db, Rule(alice, web).Until(In(Day)), Rule(ops, AllAccounts))

		km.KeysFor(web).ShouldBe(alice, ops)
		km.KeysFor(db).ShouldBe(ops)
		km.AccountsFor(alice).ShouldBe(web)
		km.AccountsFor(bob).ShouldBeEmpty()
		km.AccountsFor(ops).ShouldBe(web, db)
		km.Rules().ShouldBe(Rule(alice, web).Until(In(Day)), Rule(ops, AllAccounts))
		km.ShouldHave(Rule(alice, web).Until(In(Day)), Rule(ops, AllAccounts))
		km.AccessOf(web).ShouldBe(
			Access(alice).Until(In(Day)).Via(Rule(alice, web).Until(In(Day))),
			Access(ops).ForAllAccounts().Via(Rule(ops, AllAccounts)),
		)
		km.AccessOf(db).ShouldBe(Access(ops).ForAllAccounts().Via(Rule(ops, AllAccounts)))

		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(alice.Until(In(Day)), ForAllAccounts(ops))
	})
}

func TestRulesByTagReachEveryKeyAndAccountWithTheTag(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, carol := Key("alice").Tagged("admins"), Key("bob").Tagged("admins", "nitrokey"), Key("carol")
		web, db, mail := Account("web").Tagged("prod"), Account("db").Tagged("prod"), Account("mail")
		admins, everyone := Rule(KeysTagged("admins"), AccountsTagged("prod")), Rule(AllKeys, mail)
		km.Given(alice, bob, carol, web, db, mail, admins, everyone)

		km.KeysFor(web).ShouldBe(alice, bob)
		km.KeysFor(mail).ShouldBe(alice, bob, carol)
		km.AccountsFor(alice).ShouldBe(web, db, mail)
		km.AccountsFor(carol).ShouldBe(mail)
		km.AccessOf(db).ShouldBe(Access(alice).Via(admins), Access(bob).Via(admins))
		km.AccessOf(mail).ShouldBe(Access(alice).Via(everyone), Access(bob).Via(everyone), Access(carol).Via(everyone))

		km.DeployAll(web, mail)
		km.Target(web).ShouldHaveReceived(alice, bob)
		km.Target(mail).ShouldHaveReceived(alice, bob, carol)
	})
}

func TestAKeyAndAnAccountCreatedLaterAreReachedByTheirTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("admins"), Account("web").Tagged("prod")
		km.Given(Rule(KeysTagged("admins"), AccountsTagged("prod")))

		km.Create(alice, web)

		km.KeysFor(web).ShouldBe(alice)
		km.ShouldBeDirty(web)
	})
}

func TestExpiredRulesAndKeysAreHiddenUnlessAskedFor(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		live, soon, gone := Key("live"), Key("soon"), Key("gone")
		lapsed := Key("lapsed").Expires(Ago(2 * Day))
		ops, retired := Key("ops"), Key("retired").Expires(Ago(Hour))
		web, other := Account("web"), Account("other")
		km.Given(live, soon, gone, lapsed, ops, retired, web, other,
			Rule(live, web), Rule(soon, web).Until(In(Hour)), Rule(gone, web).Until(Ago(Hour)), Rule(lapsed, web),
			Rule(ops, AllAccounts), Rule(retired, AllAccounts))

		km.Rules().ShouldBe(Rule(live, web), Rule(soon, web).Until(In(Hour)), Rule(lapsed, web),
			Rule(ops, AllAccounts), Rule(retired, AllAccounts))
		km.Rules().IncludingExpired().ShouldBe(Rule(live, web), Rule(soon, web).Until(In(Hour)), Rule(gone, web).Until(Ago(Hour)),
			Rule(lapsed, web), Rule(ops, AllAccounts), Rule(retired, AllAccounts))

		// a key reaches an account while both it and its rule live
		km.KeysFor(web).ShouldBe(live, soon, ops)
		km.KeysFor(web).IncludingExpired().ShouldBe(live, soon, gone, lapsed, ops, retired)
		km.AccountsFor(gone).ShouldBeEmpty()
		km.AccountsFor(gone).IncludingExpired().ShouldBe(web)
		km.AccountsFor(retired).ShouldBeEmpty()
		km.AccountsFor(retired).IncludingExpired().ShouldBe(web, other)
		km.AccessOf(web).ShouldBe(
			Access(live).Via(Rule(live, web)),
			Access(soon).Until(In(Hour)).Via(Rule(soon, web).Until(In(Hour))),
			Access(ops).ForAllAccounts().Via(Rule(ops, AllAccounts)),
		)

		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops), live, soon.Until(In(Hour)))
	})
}

func TestADeployedKeyExpiresWithTheEarlierOfRuleAndKey(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		shortKey := Key("short-key").Expires(In(Hour))
		shortRule := Key("short-rule").Expires(In(Day))
		web := Account("web")
		km.Given(shortKey, shortRule, web, Rule(shortKey, web).Until(In(Day)), Rule(shortRule, web).Until(In(Hour)))

		km.Deploy(web)

		km.Target(web).ShouldHaveReceived(shortKey.Until(In(Hour)), shortRule.Until(In(Hour)))
		km.AccessOf(web).ShouldBe(
			Access(shortKey).Until(In(Hour)).Via(Rule(shortKey, web).Until(In(Day))),
			Access(shortRule).Until(In(Hour)).Via(Rule(shortRule, web).Until(In(Hour))),
		)
	})
}

func TestAKeyGivenTwiceLastsAsLongAsItsLatestRule(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("admins"), Account("web")
		direct, byTag := Rule(alice, web).Until(In(Hour)), Rule(KeysTagged("admins"), web).Until(In(Day))
		km.Given(alice, web, direct, byTag)

		km.Deploy(web)

		km.AccessOf(web).ShouldBe(Access(alice).Until(In(Day)).Via(direct, byTag))
		km.Target(web).ShouldHaveReceived(alice.Until(In(Day)))
	})
}

func TestChangingARuleIsAudited(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		if km.Engine() == Postgres {
			t.Skip("client bug: audit times read back from postgres keep the local zone, not UTC")
		}
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)

		km.Create(Rule(alice, web))
		km.Update(Rule(alice, web).Until(In(Day)))
		km.ShouldHave(Rule(alice, web).Until(In(Day)))
		km.Delete(Rule(alice, web))

		km.ShouldNotHave(Rule(alice, web))
		km.Audit().ShouldBe(
			Entry("rule.create").Exactly("id", Rule(alice, web), "publicKeyId", alice, "accountId", web, "expiresAt", Never),
			Entry("rule.update").Exactly("id", Rule(alice, web), "publicKeyId", alice, "accountId", web, "expiresAt", In(Day)),
			Entry("rule.delete").Exactly("id", Rule(alice, web), "publicKeyId", alice, "accountId", web, "expiresAt", In(Day)),
		)
	})
}

func TestARuleUpdatedToItsOwnExpiryIsNotAudited(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, web := Key("alice"), Key("bob"), Account("web")
		km.Given(alice, bob, web, Rule(alice, web).Until(In(Day)), Rule(bob, web))

		km.Update(Rule(alice, web).Until(In(Day)), Rule(bob, web))

		km.Rules().ShouldBe(Rule(alice, web).Until(In(Day)), Rule(bob, web))
		km.Audit().ShouldBeEmpty()
	})
}

func TestARuleByTagsIsAuditedWithItsTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Create(Rule(KeysTagged("admins"), AccountsTagged("prod")), Rule(KeysTagged("ops"), AllAccounts), Rule(AllKeys, AccountsTagged("lab")))

		km.Audit().ShouldBe(
			Entry("rule.create").With("publicKeyTag", "admins", "accountTag", "prod"),
			Entry("rule.create").With("publicKeyTag", "ops", "allAccounts", "true"),
			Entry("rule.create").With("allKeys", "true", "accountTag", "lab"),
		)
	})
}

func TestARuleExistsOnce(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Rule(KeysTagged("admins"), web))

		km.Try().Create(Rule(alice, web).Until(In(Day))).ShouldFailWith("errors.client.rule_exists")
		km.Try().Create(Rule(KeysTagged(" Admins"), web)).ShouldFailWith("errors.client.rule_exists")

		km.Rules().ShouldBe(Rule(alice, web), Rule(KeysTagged("admins"), web))
		km.Audit().ShouldBeEmpty()
	})
}

func TestARuleMustNameSomething(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)

		km.Try().Create(Rule(AllKeys, AllAccounts)).ShouldFailWith("errors.client.rule_all_to_all")
		km.Try().CreateRule(client.Rule{PublicKeyId: 1, PublicKeyTag: "admins", AccountTag: "prod"}).ShouldFailWith("errors.client.rule_key_side")
		km.Try().CreateRule(client.Rule{PublicKeyTag: "admins", AccountId: 1, AccountTag: "prod"}).ShouldFailWith("errors.client.rule_account_side")
		km.Try().Create(Rule(KeysTagged("bad tag"), web)).ShouldFailWith("errors.client.tag_invalid")
		km.Try().Create(Rule(Key("ghost"), web)).ShouldFailWith("errors.client.public_key_not_found")
		km.Try().Create(Rule(alice, Account("ghost"))).ShouldFailWith("errors.client.account_not_found")

		km.Rules().IncludingExpired().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestARuleThatDoesNotExistCannotBeChanged(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)

		km.Try().Update(Rule(alice, web).Until(In(Day))).ShouldFailWith("errors.client.rule_not_found")
		km.Try().Delete(Rule(alice, web)).ShouldFailWith("errors.client.rule_not_found")

		km.Audit().ShouldBeEmpty()
	})
}

func TestDeletingAKeyRemovesTheRulesNamingIt(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("admins"), Key("bob")
		web := Account("web")
		km.Given(alice, bob, web, Rule(alice, web), Rule(alice, AllAccounts), Rule(bob, web), Rule(KeysTagged("admins"), web))

		km.Delete(alice)

		km.ShouldNotHave(Rule(alice, web), Rule(alice, AllAccounts))
		km.Rules().ShouldBe(Rule(bob, web), Rule(KeysTagged("admins"), web))
		km.Audit().ShouldBe(Entry("public_key.delete").Exactly("ids", Ids(alice), "rules", Ids(Rule(alice, web), Rule(alice, AllAccounts))))
	})
}

func TestDeletingAnAccountRemovesTheRulesNamingIt(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice")
		web, db := Account("web").Tagged("prod"), Account("db")
		km.Given(alice, web, db, Rule(alice, web), Rule(AllKeys, web), Rule(alice, db), Rule(alice, AccountsTagged("prod")))

		km.Delete(web)

		km.ShouldNotHave(Rule(alice, web), Rule(AllKeys, web))
		km.Rules().ShouldBe(Rule(alice, db), Rule(alice, AccountsTagged("prod")))
		km.Audit().ShouldBe(Entry("account.delete").Exactly("ids", Ids(web), "rules", Ids(Rule(alice, web), Rule(AllKeys, web))))
	})
}

func TestRulesChangedInAFailedTransactionAreRolledBack(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, web := Key("alice"), Key("bob"), Account("web")
		km.Given(alice, bob, web, Rule(alice, web))

		km.Try().InTransaction(func(tx *Keymaster) error {
			tx.Create(Rule(bob, web))
			tx.Update(Rule(alice, web).Until(In(Day)))
			tx.Delete(Rule(alice, web))
			return tx.Try().Create(Rule(bob, web)).Err()
		}).ShouldFailWith("errors.client.rule_exists")

		km.Rules().ShouldBe(Rule(alice, web))
		km.ShouldNotHave(Rule(bob, web))
		km.Audit().ShouldBeEmpty()
	})
}

func TestRulesRolledBackOnPurposeLeaveNothingBehind(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)

		km.Try().InTransaction(func(tx *Keymaster) error {
			tx.Create(Rule(alice, web), Rule(KeysTagged("admins"), AllAccounts))
			tx.Rules().ShouldBe(Rule(alice, web), Rule(KeysTagged("admins"), AllAccounts))
			return ErrRollback
		}).ShouldFailWith(ErrRollback)

		km.Rules().IncludingExpired().ShouldBeEmpty()
		km.KeysFor(web).ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

func TestARuleByTagReachesManyKeys(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		var keys []KeySpec
		var refs []KeyRef
		facts := []Fact{web, Rule(KeysTagged("bulk"), web)}
		for i := range 501 {
			key := Key(fmt.Sprintf("bulk-%03d", i)).Tagged("bulk")
			keys, refs, facts = append(keys, key), append(refs, key), append(facts, key)
		}
		km.Given(facts...)

		km.KeysFor(web).ShouldBe(keys...)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(refs...)

		km.Delete(Rule(KeysTagged("bulk"), web))
		km.KeysFor(web).ShouldBeEmpty()
		km.ShouldBeDirty(web)
	})
}

func TestARuleWhoseTagWasRenamedIsFoundByItsNewName(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Tagged("old"), Account("web")
		km.Given(alice, web, Rule(KeysTagged("old"), web))

		km.RenameTag("old", "new")

		km.Try().Delete(Rule(KeysTagged("old"), web)).ShouldFailWith("errors.client.rule_not_found")
		km.ShouldHave(alice.Tagged("new"), Rule(KeysTagged("new"), web))
		km.ShouldNotHave(Rule(KeysTagged("old"), web))
		km.AccessOf(web).ShouldBe(Access(alice).Via(Rule(KeysTagged("new"), web)))
	})
}

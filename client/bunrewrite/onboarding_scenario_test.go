// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

const restricted = `command="backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIrestricted backup@web`

func TestOnboardingImportsOnlyTheSelectedKeys(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, eve := Key("alice"), Key("eve")
		bob := Key("bob").Described("known already")
		carol := Key("carol").Comment(" ")
		ops := Key("ops")
		web := Account("web").Described("web server")
		km.Given(ops, bob, Rule(ops, AllAccounts))
		km.Target(web).Authorizes(alice, bob.Comment("bob@laptop"), carol, eve)
		km.Target(web).Unrepresentable(restricted)

		inspection := km.Inspect(web)

		inspection.ShouldFind(alice, bob.Comment("bob@laptop"), carol, eve)
		inspection.ShouldSkip(restricted)
		inspection.ShouldHaveWipedCredentials()

		km.Onboard(inspection, alice, bob, carol, carol)

		carolNamed := carol.Comment("root@web.example")
		km.ShouldHave(web, alice, bob, carolNamed)
		km.Keys().ShouldBe(ops, alice, bob, carol)
		km.KeysFor(web).ShouldBe(ops, alice, bob, carol)
		km.Rules().ShouldBe(Rule(ops, AllAccounts), Rule(alice, web), Rule(bob, web), Rule(carol, web))
		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops), alice, bob, carolNamed)
		km.Target(web).ShouldHaveSerial(0)
		km.ShouldBeClean(web)
		km.Audit().ShouldBe(
			Entry("public_key.create").With("id", alice, "comment", "alice", "expiresAt", Never),
			Entry("rule.create").With("publicKeyId", alice, "accountId", web, "expiresAt", Never),
			Entry("rule.create").With("publicKeyId", bob, "accountId", web),
			Entry("public_key.create").With("id", carol, "comment", "root@web.example"),
			Entry("rule.create").With("publicKeyId", carol, "accountId", web),
			Entry("account.onboard").Exactly("id", web, "username", "root", "host", "web.example", "port", 22,
				"description", "web server", "connector", stub.Key, "tags", "", "importedKeys", Ids(alice, bob, carol), "skippedLines", 1),
		)
	})
}

func TestOnboardingGivesNoOwnRuleToKeysARuleAlreadyGives(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops := Key("alice"), Key("ops")
		web := Account("web")
		km.Given(ops, Rule(ops, AllAccounts))
		km.Target(web).Authorizes(alice, ops)

		km.Onboard(km.Inspect(web), alice, ops)

		km.ShouldHave(alice, ops)
		km.Rules().ShouldBe(Rule(ops, AllAccounts), Rule(alice, web))
		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops), alice)
		km.ShouldBeClean(web)
	})
}

func TestOnboardingATaggedAccountReliesOnTheRulesForItsTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		ansible, fresh := Key("ansible").Tagged("ansible"), Key("fresh")
		web := Account("web")
		debian := Rule(KeysTagged("ansible"), AccountsTagged("os:debian"))
		km.Given(ansible, debian)
		km.Target(web).Authorizes(ansible, fresh)

		km.Onboard(km.Inspect(web.Tagged("OS:Debian")), ansible, fresh)

		km.ShouldHave(web.Tagged("os:debian"), ansible, fresh)
		km.Rules().ShouldBe(debian, Rule(fresh, web))
		km.AccessOf(web).ShouldBe(Access(ansible).Via(debian), Access(fresh).Via(Rule(fresh, web)))
		km.Target(web).ShouldHaveReceived(ansible, fresh)
		km.ShouldBeClean(web)
		km.Audit().ShouldContain(Entry("account.onboard").With("id", web, "tags", "os:debian", "importedKeys", Ids(fresh)))
	})
}

func TestAKeyARuleGivesOnlyForAWhileGetsARuleOfItsOwn(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		me := Key("me").Tagged("mine")
		web := Account("web")
		forADay := Rule(KeysTagged("mine"), AccountsTagged("web")).Until(In(Day))
		km.Given(me, forADay)
		km.Target(web).Authorizes(me)

		km.Onboard(km.Inspect(web.Tagged("web")), me)

		km.Rules().ShouldBe(forADay, Rule(me, web))
		km.AccessOf(web).ShouldBe(Access(me).Via(forADay, Rule(me, web)))
		km.ShouldBeClean(web)
	})
}

func TestABadTagDoesNotUseUpTheInspection(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Target(web).Authorizes(alice)
		inspection := km.Inspect(web.Tagged("not a tag!"))

		km.Try().Onboard(inspection, alice).ShouldFailWith("errors.client.tag_invalid")

		km.Try().Onboard(inspection, alice).ShouldFailWith("errors.client.tag_invalid")
		km.Accounts().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
		km.CancelOnboarding(inspection)
	})
}

func TestOnboardingNamesKeysWithoutACommentAfterTheAccount(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		empty, blank := Key("empty").Comment(""), Key("blank").Comment(" ")
		dupA, dupB := Key("dup-a").Comment("dup"), Key("dup-b").Comment("dup")
		stored := Key("stored").Comment("dup")
		deploy := Account("deploy").User("deploy").Host("host.example")
		km.Given(stored)
		km.Target(deploy).Authorizes(empty, blank, dupA, dupB)

		km.Onboard(km.Inspect(deploy), empty, blank, dupA, dupB)

		named := "deploy@host.example"
		km.ShouldHave(empty.Comment(named), blank.Comment(named), dupA, dupB, stored)
		km.ShouldBeClean(deploy)
	})
}

func TestOnboardingNamesKeysAfterTheAccountWithItsPort(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		empty := Key("empty").Comment("")
		forge := Account("forge").User("git").Host("forge.example").Port(2222)
		km.Target(forge).Authorizes(empty)

		km.Onboard(km.Inspect(forge), empty)

		km.ShouldHave(empty.Comment("git@forge.example:2222"))
	})
}

func TestAnInspectionIsUsedOnce(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Target(web).Authorizes(alice)
		inspection := km.Inspect(web)
		km.Onboard(inspection, alice)

		km.Try().Onboard(inspection, alice).ShouldFailWith("errors.client.onboarding_not_found")

		km.Accounts().ShouldBe(web)
	})
}

func TestAnAccountIsOnboardedOnce(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)

		km.Try().Inspect(web).ShouldFailWith("errors.client.account_exists")

		km.Target(web).ShouldNotHaveBeenContacted()
	})
}

func TestTheSameUserIsOnboardedOnAnotherPort(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		forge := Account("forge").Host("web.example").Port(2222)
		km.Given(web)

		km.Onboard(km.Inspect(forge))

		km.Accounts().ShouldBe(web, forge)
	})
}

func TestAHostIsNotInspectedOnPortZero(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web").Port(0)

		km.Try().Inspect(web).ShouldFailWith("errors.client.port_invalid")

		km.Target(web).ShouldNotHaveBeenContacted()
	})
}

func TestACancelledOnboardingChangesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Target(web).Authorizes(alice)
		inspection := km.Inspect(web)

		km.CancelOnboarding(inspection)

		km.Try().Onboard(inspection, alice).ShouldFailWith("errors.client.onboarding_not_found")
		km.Accounts().ShouldBeEmpty()
		km.Keys().ShouldBeEmpty()
		km.Target(web).ShouldAuthorize(alice)
		km.Audit().ShouldBeEmpty()
	})
}

func TestOnboardingNeedsCredentials(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")

		km.Try().InspectWith(web, nil).ShouldFailWith("errors.connector.no_bootstrap_credentials")

		km.Accounts().ShouldBeEmpty()
	})
}

func TestOnboardingIsToldWhatIsKnownAboutTheHost(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		root := Account("root").Host("shared.example")
		backup := Account("backup").User("backup").Host("shared.example")
		otherPort := Account("other-port").User("web").Host("shared.example").Port(2222)
		otherHost := Account("other-host")
		otherConnector := Account("admin").User("admin").Host("shared.example").OnAnotherConnector()
		km.Given(root, backup, otherPort, otherHost, otherConnector, Deployed(root, backup, otherPort, otherHost, otherConnector))
		deploy := Account("deploy").User("deploy").Host("shared.example")

		inspection := km.Inspect(deploy)

		km.Target(deploy).LastCall(stub.OpBeginOnboarding).ShouldKnowAbout(root, backup)
		km.CancelOnboarding(inspection)
	})
}

func TestOnboardingIsToldAboutAccountsNeverDeployed(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		root := Account("root").Host("shared.example")
		backup := Account("backup").User("backup").Host("shared.example")
		km.Given(root, backup)
		deploy := Account("deploy").User("deploy").Host("shared.example")

		inspection := km.Inspect(deploy)

		km.Target(deploy).LastCall(stub.OpBeginOnboarding).ShouldKnowAbout(root, backup)
		km.CancelOnboarding(inspection)
	})
}

func TestOnboardingWithABootstrapKey(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		bootstrap := km.BootstrapKey()

		inspection := km.InspectWith(web, &client.BootstrapCredentials{PrivateKey: bootstrap.PrivateKey})

		inspection.ShouldHaveWipedCredentials()
		km.Target(web).LastCall(stub.OpBeginOnboarding).ShouldLogInWith("key")
		km.CancelOnboarding(inspection)
		km.Try().BootstrapKey("no-such-connector").ShouldFailWith(Containing("no registered connector"))
	})
}

func TestAKeyDeletedEarlierIsFoundAgainWhenOnboardingBringsItBack(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice)
		km.Delete(alice)
		km.Target(web).Authorizes(alice)

		km.Onboard(km.Inspect(web), alice)

		km.ShouldHave(web, alice)
		km.Rules().ShouldBe(Rule(alice, web))
	})
}

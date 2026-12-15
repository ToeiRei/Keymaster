// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestAccountsKeepEverythingTheyWereCreatedWith(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web").User("deploy").Port(2222).Described("web server").Tagged("prod", "web")
		old := Account("old").Inactive()

		km.Create(web, old)

		km.ShouldHave(web, old)
		km.Accounts().ShouldBe(web, old)
	})
}

func TestUpdatingAnAccountReplacesItsDescriptionAndTags(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		mail := Account("mail").Host("10.0.0.5").Described("mail server").Tagged("mail", "prod")
		km.Given(mail)

		retired := mail.Described("mail server (old)").Tagged("mail", "retired")
		km.Update(retired)

		km.ShouldHave(retired)
		km.Audit().ShouldContain(Entry("account.tags").Exactly("id", mail, "added", "retired", "removed", "prod"))
	})
}

func TestAMovedAccountIsDeployedToItsNewTarget(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		moved := web.Host("web2.example").Port(2222).Described("moved")
		km.Update(moved)
		km.Deploy(moved)

		km.ShouldHave(moved)
		km.Target(moved).ShouldHaveReceived(alice)
		km.Target(web).ShouldNotHaveBeenContacted()
	})
}

func TestAUserHasOneAccountPerHostAndPort(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, mail := Account("web"), Account("mail")
		km.Given(web, mail)

		km.Try().Create(Account("web-again").Host("web.example")).ShouldFailWith("errors.client.account_exists")
		km.Try().Update(mail.Host("web.example")).ShouldFailWith("errors.client.account_exists")
		km.Accounts().ShouldBe(web, mail)
		km.Audit().ShouldBeEmpty()

		forge := Account("forge").Host("web.example").Port(2222) // e.g. Gitea's own sshd
		km.Create(forge)
		km.Accounts().ShouldBe(web, mail, forge)
	})
}

func TestAnAccountNeedsAPortAnSSHServerCanListenOn(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)

		km.Try().Create(Account("zero").Port(0)).ShouldFailWith("errors.client.port_invalid")
		km.Try().Create(Account("high").Port(65536)).ShouldFailWith("errors.client.port_invalid")
		km.Try().Update(web.Port(0)).ShouldFailWith("errors.client.port_invalid")
		km.Accounts().ShouldBe(web)
		km.Audit().ShouldBeEmpty()
	})
}

func TestAccountsAreListedByAddressThenHostname(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		ten, nine := Account("ten").Host("10.0.0.10"), Account("nine").Host("10.0.0.9")
		beta, alpha := Account("beta").Host("Beta.example"), Account("alpha").Host("alpha.example")

		km.Create(beta, ten, alpha, nine)

		km.Accounts().ShouldBeInOrder(nine, ten, alpha, beta)
	})
}

func TestNewAccountsAreDirtyUntilDeployed(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db := Account("web"), Account("db")
		km.Given(web, db)

		km.DirtyAccounts().ShouldBe(web, db)
		km.Deploy(web)

		km.ShouldBeClean(web)
		km.ShouldBeDirty(db)
		km.DirtyAccounts().ShouldBe(db)
	})
}

func TestDeactivatedAccountsAreNotListedAsDirty(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db := Account("web"), Account("db")
		km.Given(web, db)

		km.Deactivate(db)

		km.ShouldHave(db.Inactive())
		km.DirtyAccounts().ShouldBe(web)

		km.Activate(db)

		km.ShouldHave(db)
		km.DirtyAccounts().ShouldBe(web, db)
		km.Audit().ShouldBe(
			Entry("account.set_active").Exactly("id", db, "active", false),
			Entry("account.set_active").Exactly("id", db, "active", true),
		)
	})
}

func TestAnAccountThatDoesNotExistCannotBeActivated(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Try().Activate(Account("ghost")).ShouldFailWith("errors.client.account_not_found")

		km.Audit().ShouldBeEmpty()
	})
}

func TestDeletingAccountsRemovesTheRulesNamingThem(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice"), Key("bob")
		web, db := Account("web").Tagged("prod"), Account("db").Tagged("prod")
		km.Given(alice, bob, web, db, Rule(alice, web), Rule(bob, web), Rule(bob, db), Rule(alice, AccountsTagged("prod")))

		km.Delete(web)

		km.ShouldNotHave(web, Rule(alice, web), Rule(bob, web))
		km.Accounts().ShouldBe(db)
		km.Keys().ShouldBe(alice, bob)
		km.Rules().IncludingExpired().ShouldBe(Rule(bob, db), Rule(alice, AccountsTagged("prod")))
		km.AccountsFor(alice).ShouldBe(db)
		km.Audit().ShouldBe(Entry("account.delete").With("ids", Ids(web), "rules", Ids(Rule(alice, web), Rule(bob, web))))
	})
}

func TestUpdatingAnAccountCanDeactivateAndActivateIt(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)

		km.Update(web.Inactive())
		km.ShouldHave(web.Inactive())

		km.Update(web)
		km.ShouldHave(web)
	})
}

func TestDeletingAnAccountThatDoesNotExistDeletesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))

		km.Try().Delete(web, Account("ghost")).ShouldFailWith("errors.client.accounts_delete_missing")

		km.Accounts().ShouldBe(web)
		km.Rules().ShouldBe(Rule(alice, web))
		km.Audit().ShouldBeEmpty()
	})
}

func TestTheStubConnectorIsOffered(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.ShouldOfferConnectors(stub.Key, "ssh")
		km.ShouldAskForSecretFields(stub.Key, "world", "target", "gen")
		km.Try().SecretFields("nope").ShouldFailWith(Containing("no registered connector"))
	})
}

func TestABootstrapKeyComesFromTheConnector(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.ShouldHandOutBootstrapKey(stub.BootstrapPrivateKey, stub.BootstrapAuthorizedKey)
		km.Try().BootstrapKey("nope").ShouldFailWith(Containing("no registered connector"))

		km.Audit().ShouldBeEmpty()
	})
}

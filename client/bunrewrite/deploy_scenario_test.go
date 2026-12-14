// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"context"
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestBulkDeployReportsTheTargetThatIsDown(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops := Key("alice"), Key("ops")
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(alice, ops, web, db, mail, Rule(ops, AllAccounts), Rule(alice, web), Rule(alice, db))
		km.Target(db).Down()

		deploy := km.Try().DeployAll(web, db, mail)

		deploy.ShouldSucceedFor(web, mail)
		deploy.ShouldFailFor(db, stub.ErrDown)
		deploy.Progress().ShouldFinish(web, db, mail)
		deploy.Progress().ShouldHaveReported(db, "client.status.error")
		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops), alice)
		km.Target(mail).ShouldHaveReceived(ForAllAccounts(ops))
		km.DirtyAccounts().ShouldBe(db)
		km.Audit().ShouldContain(Entry("account.deploy.requested").Exactly("accountIds", Ids(web, db, mail)))
		km.Audit().ShouldContain(Entry("account.deploy").With("accountId", db, "connection", "root@db.example:22", "connector", "stub", "result", "error", "error", AnyValue))
		km.Audit().ShouldContain(Entry("account.deploy").With("accountId", web, "result", "success", "keyCount", 2))
		km.Audit().ShouldContain(Entry("account.deploy").With("accountId", mail, "result", "success", "keyCount", 1))
	})
}

func TestDeployWritesTheKeysRulesGiveWithTheirComments(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice := Key("alice").Comment("alice@laptop")
		bob, ops := Key("bob"), Key("ops")
		web := Account("web").User("deploy").Port(2222)
		km.Given(alice, bob, ops, web, Rule(alice, web), Rule(ops, AllAccounts))

		km.Deploy(web)

		km.Target(web).ShouldHaveReceived(alice, ForAllAccounts(ops))
		km.Target(web).ShouldHaveSerial(0)
		km.Target(web).ShouldHaveSeen(stub.OpDeploy)
		km.Target(web).LastCall(stub.OpDeploy).ShouldUseGeneration(0)
		km.Audit().ShouldBe(
			Entry("account.deploy.requested").Exactly("accountIds", Ids(web)),
			Entry("account.deploy").Exactly("accountId", web, "connection", "deploy@web.example:2222", "connector", "stub", "result", "success", "keyCount", 2),
		)
	})
}

func TestANewAccountIsDirtyUntilItIsDeployed(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web, db := Key("alice"), Account("web"), Account("db")
		km.Given(alice, web, db, Rule(alice, web))

		km.ShouldBeDirty(web, db)
		km.DirtyAccounts().ShouldBe(web, db)

		km.Deploy(web)

		km.ShouldBeClean(web)
		km.DirtyAccounts().ShouldBe(db)
	})
}

func TestChangingWhatAnAccountReceivesMakesItDirtyAgain(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice"), Key("bob")
		web, db := Account("web"), Account("db")
		km.Given(alice, bob, web, db, Rule(alice, web), Deployed(web, db))
		km.ShouldBeClean(web, db)

		km.Update(alice.Comment("alice@new-laptop"))
		km.ShouldBeDirty(web)
		km.ShouldBeClean(db)
		km.DeployAll(web)
		km.ShouldBeClean(web)

		km.Create(Rule(bob, web))
		km.DirtyAccounts().ShouldBe(web)
		km.Deploy(web)

		km.Create(Rule(bob, AllAccounts))
		km.DirtyAccounts().ShouldBe(web, db)
		km.DeployAll(web, db)
		km.DirtyAccounts().ShouldBeEmpty()
		km.Target(db).ShouldHaveReceived(ForAllAccounts(bob))

		km.Delete(Rule(alice, web))
		km.ShouldBeDirty(web)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(ForAllAccounts(bob))
		km.ShouldBeClean(web, db)
	})
}

func TestAnExpiredKeyStopsBeingDeployed(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		km.Update(alice.Expires(Ago(Hour)))

		km.ShouldBeDirty(web)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived()
		km.ShouldBeClean(web)
	})
}

func TestOnlyActiveAccountsAreListedAsDirty(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db := Account("web"), Account("db").Inactive()
		km.Given(web, db)

		km.DirtyAccounts().ShouldBe(web)
		km.ShouldBeDirty(db)

		km.Activate(db)
		km.DirtyAccounts().ShouldBe(web, db)
		km.Deactivate(web)
		km.DirtyAccounts().ShouldBe(db)
	})
}

func TestAFailedDeployKeepsTheAccountDirty(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		km.Target(web).FailNext(stub.OpDeploy, stub.ErrScripted)

		deploy := km.Try().Deploy(web)

		deploy.ShouldFailWith(stub.ErrScripted)
		deploy.Progress().ShouldFinish(web)
		deploy.Progress().ShouldHaveReported(web, "client.status.error")
		km.ShouldBeDirty(web)
		km.Audit().ShouldBe(
			Entry("account.deploy.requested").Exactly("accountIds", Ids(web)),
			Entry("account.deploy").Exactly("accountId", web, "connection", "root@web.example:22", "connector", "stub", "result", "error", "error", Containing("scripted failure")),
		)

		km.Deploy(web)
		km.ShouldBeClean(web)
		km.Target(web).ShouldHaveReceived(alice)
	})
}

func TestAnUnreachableTargetKeepsWhatItHadUntilItIsBack(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob, web := Key("alice"), Key("bob"), Account("web")
		km.Given(alice, bob, web, Rule(alice, web), Deployed(web))
		km.Create(Rule(bob, web))
		km.Target(web).Down()

		km.Try().Deploy(web).ShouldFailWith(stub.ErrDown)

		km.Target(web).ShouldAuthorize(alice)
		km.ShouldBeDirty(web)

		km.Target(web).Up()
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(alice, bob)
	})
}

func TestACancelledBulkDeployTouchesNoTarget(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(web, db, mail)

		km.Cancelled().Try().DeployAll(web, db, mail).ShouldFailWith(context.Canceled)

		km.Target(web).ShouldNotHaveBeenContacted()
		km.Target(db).ShouldNotHaveBeenContacted()
		km.Target(mail).ShouldNotHaveBeenContacted()
		km.DirtyAccounts().ShouldBe(web, db, mail)
	})
}

func TestADeployAsksTheUserWhatTheTargetWantsToKnow(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		km.Target(web).Asks("trust host key?", "yes", "no")
		km.Answering(Choose(0))

		km.Deploy(web)

		km.ShouldHaveAsked("trust host key?")
		km.Target(web).ShouldHaveReceived(alice)
		km.ShouldBeClean(web)
	})
}

func TestADeployTheUserAbortsChangesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		km.Target(web).Asks("trust host key?", "yes", "no")
		km.Answering(Abort())

		km.Try().Deploy(web).ShouldFailWith(stub.ErrAborted)

		km.ShouldHaveAsked("trust host key?")
		km.Target(web).ShouldAuthorize()
		km.ShouldBeDirty(web)
		km.Audit().ShouldContain(Entry("account.deploy").With("accountId", web, "result", "error"))
	})
}

func TestRulesByTagReachKeysAndAccountsTaggedLater(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice").Tagged("admins"), Key("bob")
		web, db := Account("web").Tagged("prod"), Account("db")
		km.Given(alice, bob, web, db, Rule(KeysTagged("admins"), AccountsTagged("prod")), Deployed(web, db))
		km.Target(web).ShouldAuthorize(alice)
		km.Target(db).ShouldAuthorize()

		km.Update(bob.Tagged("admins"))
		km.Update(db.Tagged("prod"))

		km.DirtyAccounts().ShouldBe(web, db)
		km.DeployAll(web, db)
		km.Target(web).ShouldHaveReceived(alice, bob)
		km.Target(db).ShouldHaveReceived(alice, bob)
		km.DirtyAccounts().ShouldBeEmpty()
	})
}

func TestAKeyReachesAnAccountUntilItsLastPathExpires(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, bob := Key("alice"), Key("bob").Expires(In(2*Hour))
		web := Account("web").Tagged("prod")
		direct, byTag := Rule(alice, web).Until(In(Hour)), Rule(alice, AccountsTagged("prod")).Until(In(Day))
		km.Given(alice, bob, web, direct, byTag, Rule(bob, web).Until(In(Day)))

		km.Deploy(web)

		km.Target(web).ShouldHaveReceived(alice.Until(In(Day)), bob.Until(In(2*Hour)))
		km.AccessOf(web).ShouldBe(
			Access(alice).Until(In(Day)).Via(direct, byTag),
			Access(bob).Until(In(2*Hour)).Via(Rule(bob, web).Until(In(Day))),
		)
	})
}

func TestAKeyForAllAccountsIsMarkedSoEvenWithItsOwnRule(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		ops, web := Key("ops"), Account("web")
		km.Given(ops, web, Rule(ops, web), Rule(ops, AllAccounts).Until(In(Day)))

		km.Deploy(web)

		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops))
		km.AccessOf(web).ShouldBe(Access(ops).ForAllAccounts().Via(Rule(ops, web), Rule(ops, AllAccounts).Until(In(Day))))
	})
}

func TestAnExpiredRuleStopsGivingItsKeys(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		km.Update(Rule(alice, web).Until(Ago(Hour)))

		km.AccessOf(web).ShouldBeEmpty()
		km.KeysFor(web).ShouldBeEmpty()
		km.KeysFor(web).IncludingExpired().ShouldBe(alice)
		km.ShouldBeDirty(web)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived()
	})
}

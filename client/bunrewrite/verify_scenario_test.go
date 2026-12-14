// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestADeployedTargetVerifies(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops := Key("alice"), Key("ops")
		web := Account("web")
		km.Given(alice, ops, web, Rule(alice, web), Rule(ops, AllAccounts), Deployed(web))

		km.Verify(web)

		km.ShouldBeClean(web)
		km.Target(web).ShouldHaveSeen(stub.OpVerify)
		km.Audit().ShouldBe(
			Entry("account.verify.requested").Exactly("accountIds", Ids(web)),
			Entry("account.verify").Exactly("accountId", web, "connection", "root@web.example:22", "connector", "stub", "result", "success", "keyCount", 2),
		)
	})
}

func TestATargetChangedByHandFailsVerificationAndBecomesDirty(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, mallory := Key("alice"), Key("mallory")
		web := Account("web")
		km.Given(alice, mallory, web, Rule(alice, web), Deployed(web))
		km.Target(web).ChangedByHand(alice, mallory)

		verify := km.Try().Verify(web)

		verify.ShouldFailWith("errors.client.out_of_sync")
		verify.Progress().ShouldHaveReported(web, "client.status.error")
		km.ShouldBeDirty(web)
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", web, "result", "error", "error", AnyValue))

		km.Deploy(web)
		km.Target(web).ShouldHaveReceived(alice)
		km.Verify(web)
		km.ShouldBeClean(web)
	})
}

func TestAnUnreachableTargetCannotBeVerified(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))
		km.Target(web).Down()

		km.Try().Verify(web).ShouldFailWith(stub.ErrDown)

		km.ShouldBeClean(web)
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", web, "result", "error"))
	})
}

func TestBulkVerifyReportsEachTargetOnItsOwn(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, mallory, ops := Key("alice"), Key("mallory"), Key("ops")
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(alice, mallory, ops, web, db, mail, Rule(alice, web), Rule(ops, AllAccounts), Deployed(web, db, mail))
		km.Target(db).ChangedByHand(ops, mallory)
		km.Target(mail).Down()

		verify := km.Try().VerifyAll(web, db, mail)

		verify.ShouldSucceedFor(web)
		verify.ShouldFailFor(db, "errors.client.out_of_sync")
		verify.ShouldFailFor(mail, stub.ErrDown)
		verify.Progress().ShouldFinish(web, db, mail)
		verify.Progress().ShouldHaveReported(db, "client.status.error")
		km.DirtyAccounts().ShouldBe(db)
		km.Audit().ShouldContain(Entry("account.verify.requested").Exactly("accountIds", Ids(web, db, mail)))
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", web, "result", "success", "keyCount", 2))
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", db, "result", "error"))
		km.Audit().ShouldContain(Entry("account.verify").With("accountId", mail, "result", "error"))
	})
}

func TestVerifyingAfterARotationFindsTheOldKeyStillThere(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web, Deployed(web))
		km.Target(web).FailNext(stub.OpDeploy, stub.ErrScripted)
		km.Try().Rotate(web, "").ShouldFailWith("errors.client.rotate_cleanup_pending")

		km.Try().Verify(web).ShouldFailWith("errors.client.out_of_sync")

		km.Target(web).ShouldAcceptSystemKeys(0, 1)
		km.Deploy(web)
		km.Verify(web)
		km.Target(web).ShouldAcceptSystemKeys(1)
	})
}

func TestAVerifiedTargetIsCheckedAgainstTheRulesOfNow(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web").Tagged("prod")
		km.Given(alice, web, Rule(alice, AccountsTagged("prod")), Deployed(web))

		km.Update(web.Tagged("staging"))

		km.Try().Verify(web).ShouldFailWith("errors.client.out_of_sync")
		km.ShouldBeDirty(web)
		km.Deploy(web)
		km.Target(web).ShouldHaveReceived()
		km.Verify(web)
		km.ShouldBeClean(web)
	})
}

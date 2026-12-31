// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestRotationReplacesTheSystemKey(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		km.Rotate(web, "ssh-rsa")

		km.ShouldUseSecretGeneration(web, 1)
		km.Target(web).ShouldHaveSeen(stub.OpRotate, stub.OpDeploy)
		km.Target(web).LastCall(stub.OpRotate).ShouldAskForKeyType("ssh-rsa")
		km.Target(web).LastCall(stub.OpDeploy).ShouldUseGeneration(1)
		km.Target(web).ShouldAcceptSystemKeys(1)
		km.Target(web).ShouldHaveReceived(alice)
		km.ShouldBeClean(web)
		km.Audit().ShouldBe(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.rotate_key").Exactly("accountId", web, "connection", "root@web.example:22", "connector", stub.Key, "serial", 2, "result", "success"),
		)
	})
}

func TestEveryNewSystemKeyIsANewVersion(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Deployed(web))
		km.ShouldHaveKeyVersion(web, 1)
		km.Target(web).ShouldHaveSerial(1)

		km.Rotate(web, "")
		km.Rotate(web, "")
		km.ShouldHaveKeyVersion(web, 3)
		km.Target(web).ShouldHaveSerial(3)
		km.ShouldBeClean(web)

		// other changes keep the key, and so its version
		km.Create(Rule(alice, web))
		km.Update(web.Described("edited"))
		km.Deploy(web)
		km.ShouldHaveKeyVersion(web, 3)
		km.Target(web).ShouldHaveSerial(3)

		km.ReplaceSecret(web, 7)
		km.ShouldHaveKeyVersion(web, 4)
		km.ShouldBeDirty(web)
		km.Audit().ShouldContain(Entry("account.update").With("id", web, "serial", 4))
	})
}

func TestAFailedRotationKeepsTheSecret(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web, Deployed(web))
		km.Target(web).FailNext(stub.OpRotate, stub.ErrScripted)

		km.Try().Rotate(web, "").ShouldFailWith(stub.ErrScripted)

		km.ShouldUseSecretGeneration(web, 0)
		km.ShouldHaveKeyVersion(web, 1)
		km.Target(web).ShouldHaveSeen(stub.OpRotate)
		km.Target(web).ShouldAcceptSystemKeys(0)
		km.ShouldBeClean(web)
		km.Audit().ShouldBe(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.rotate_key").With("accountId", web, "result", "error", "error", Containing("scripted failure")),
		)
	})
}

func TestRotationKeepsBothKeysWhenTheFinalDeployFails(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))
		km.Target(web).FailNext(stub.OpDeploy, stub.ErrScripted)

		km.Try().Rotate(web, "").ShouldFailWith("errors.client.rotate_cleanup_pending")

		km.ShouldUseSecretGeneration(web, 1)
		km.Target(web).ShouldHaveSeen(stub.OpRotate, stub.OpDeploy)
		km.Target(web).LastCall(stub.OpDeploy).ShouldUseGeneration(1)
		km.Target(web).ShouldAcceptSystemKeys(0, 1)
		km.ShouldHaveKeyVersion(web, 2)
		km.Target(web).ShouldHaveSerial(2)
		km.ShouldBeDirty(web)
		km.Audit().ShouldBe(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.rotate_key").With("accountId", web, "serial", 2, "result", "partial"),
		)

		km.Deploy(web)

		km.Target(web).ShouldAcceptSystemKeys(1)
		km.ShouldBeClean(web)
	})
}

func TestRotationRemovesTheNewKeyWhenItCannotBeStored(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.OnlyDirect("the guard refuses changes while a rotation runs")
		web := Account("web")
		km.Given(web, Deployed(web))
		// During runs on the client's goroutine, where a test must not stop
		km.Target(web).During(stub.OpRotate, func() { km.Try().Delete(web).ShouldSucceed() })

		km.Try().Rotate(web, "").ShouldFailWith("errors.client.rotate_store")

		km.Target(web).ShouldHaveSeen(stub.OpRotate, stub.OpDeploy)
		km.Target(web).LastCall(stub.OpDeploy).ShouldUseGeneration(0)
		km.Target(web).ShouldAcceptSystemKeys(0)
		km.Target(web).ShouldHaveSerial(1)
		km.ShouldNotHave(web)
		km.Audit().ShouldContain(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.delete"),
			Entry("account.rotate_key").With("accountId", web, "result", "error"),
		)
	})
}

func TestRotatingAllKeysGoesOnAfterAFailure(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(web, db, mail, Deployed(web), Deployed(db), Deployed(mail))
		km.Target(db).Down()

		rotation := km.Try().RotateAll(web, db, mail)

		rotation.ShouldSucceedFor(web, mail)
		rotation.ShouldFailFor(db, stub.ErrDown)
		rotation.Progress().ShouldFinish(web, db, mail)
		km.ShouldUseSecretGeneration(web, 1)
		km.ShouldUseSecretGeneration(db, 0)
		km.ShouldUseSecretGeneration(mail, 1)
		km.ShouldHaveKeyVersion(db, 1)
		km.Audit().ShouldContain(Entry("account.rotate_key").With("accountId", web, "result", "success"))
		km.Audit().ShouldContain(Entry("account.rotate_key").With("accountId", db, "result", "error"))
	})
}

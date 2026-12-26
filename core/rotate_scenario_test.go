// Copyright (c) 2026 Keymaster Team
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
			Entry("account.rotate_key").Exactly("accountId", web, "connection", "root@web.example:22", "connector", stub.Key, "result", "success"),
		)
	})
}

func TestAFailedRotationKeepsTheSecret(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web, Deployed(web))
		km.Target(web).FailNext(stub.OpRotate, stub.ErrScripted)

		km.Try().Rotate(web, "").ShouldFailWith(stub.ErrScripted)

		km.ShouldUseSecretGeneration(web, 0)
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
		km.ShouldBeDirty(web)
		km.Audit().ShouldBe(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.rotate_key").With("accountId", web, "result", "partial"),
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
		km.ShouldNotHave(web)
		km.Audit().ShouldContain(
			Entry("account.rotate_key.requested").Exactly("accountId", web),
			Entry("account.delete"),
			Entry("account.rotate_key").With("accountId", web, "result", "error"),
		)
	})
}

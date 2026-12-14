// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestDecommissioningRemovesKeymasterAndKeepsTheOtherKeys(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		km.Decommission(web)

		km.Target(web).ShouldHaveSeen(stub.OpDecommission)
		km.Target(web).ShouldAcceptSystemKeys()
		km.Target(web).ShouldAuthorize(alice)
		km.ShouldNotHave(web, Rule(alice, web))
		km.Keys().ShouldBe(alice)
		km.Audit().ShouldBe(
			Entry("account.decommission.requested").Exactly("accountId", web, "force", false),
			Entry("account.decommission").Exactly("accountId", web, "connection", "root@web.example:22", "connector", stub.Key, "force", false, "result", "success"),
			Entry("account.delete"),
		)
	})
}

func TestAFailedDecommissionKeepsTheAccount(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web, Deployed(web))
		km.Target(web).Down()

		km.Try().Decommission(web).ShouldFailWith(stub.ErrDown)

		km.ShouldHave(web)
		km.Audit().ShouldBe(
			Entry("account.decommission.requested").Exactly("accountId", web, "force", false),
			Entry("account.decommission").With("accountId", web, "force", false, "result", "error"),
		)
	})
}

func TestAForcedDecommissionDeletesTheAccountOfAnUnreachableTarget(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web, Deployed(web))
		km.Target(web).Down()

		km.ForceDecommission(web)

		km.ShouldNotHave(web)
		km.Audit().ShouldBe(
			Entry("account.decommission.requested").Exactly("accountId", web, "force", true),
			Entry("account.decommission").With("accountId", web, "force", true, "result", "error"),
			Entry("account.delete"),
		)
	})
}

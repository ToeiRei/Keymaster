// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	. "github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

func TestATransferHandsOverATemporaryKeyAndDeactivatesTheAccount(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web").Port(2222).Described("server")
		km.Given(alice, web, Rule(alice, web), Deployed(web))

		transfer := km.Transfer(web, Hour)

		transfer.ShouldBeInstalled()
		km.ShouldHave(web.Inactive())
		km.Target(web).ShouldHaveSeen(stub.OpPrepareTransfer, stub.OpCommit)
		km.Audit().ShouldBe(
			Entry("account.transfer.requested").Exactly("accountId", web, "expiresAt", AnyValue),
			Entry("account.set_active"),
			Entry("account.transfer").Exactly("accountId", web, "connection", "root@web.example:2222", "connector", stub.Key, "expiresAt", AnyValue, "result", "success"),
		)
	})
}

func TestATransferNeedsAValidLifetime(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)

		for _, ttl := range []time.Duration{0, -time.Hour, client.MaxTransferTTL + time.Second} {
			km.Try().Transfer(web, ttl).ShouldFailWith("errors.client.transfer_ttl_invalid")
		}

		km.ShouldHave(web)
		km.Target(web).ShouldNotHaveBeenContacted()
		km.Audit().ShouldBeEmpty()
	})
}

func TestATransferThatCannotBeWrittenOutRemovesTheKey(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)

		km.Try().TransferInto(web, Hour, FailingWriter()).ShouldFailWith(ErrWriteFailed)

		km.ShouldHave(web)
		km.Target(web).ShouldHaveSeen(stub.OpPrepareTransfer, stub.OpAbort)
		km.Target(web).ShouldHoldTransferKeys(0)
		km.Audit().ShouldContain(Entry("account.transfer").With("accountId", web, "result", "error", "expiresAt", AnyValue))
		km.Audit().ShouldNotContain(Entry("account.transfer").With("cleanup", AnyValue), Entry("account.set_active"))
	})
}

func TestATransferThatCannotBePreparedChangesNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)
		km.Target(web).FailNext(stub.OpPrepareTransfer, stub.ErrScripted)

		km.Try().Transfer(web, Hour).ShouldFailWith(stub.ErrScripted)

		km.ShouldHave(web)
		km.Target(web).ShouldHaveSeen(stub.OpPrepareTransfer)
		km.Target(web).ShouldHoldTransferKeys(0)
		km.Audit().ShouldContain(Entry("account.transfer").With("accountId", web, "result", "error"))
	})
}

func TestATransferKeyThatCannotBeRemovedIsReported(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)
		km.Target(web).FailAbort(stub.ErrScripted)

		transfer := km.Try().TransferInto(web, Hour, FailingWriter())

		transfer.ShouldFailWith(ErrWriteFailed)
		transfer.ShouldFailWith(stub.ErrScripted)
		km.ShouldHave(web)
		km.Target(web).ShouldHaveSeen(stub.OpPrepareTransfer, stub.OpAbort)
		km.Target(web).ShouldHoldTransferKeys(1)
		km.Audit().ShouldContain(Entry("account.transfer").With("accountId", web, "result", "error", "expiresAt", AnyValue, "cleanup", "failed"))
	})
}

func TestAnInactiveAccountCannotBeTransferred(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web").Inactive()
		km.Given(web)

		km.Try().Transfer(web, Hour).ShouldFailWith(Containing("inactive"))

		km.Target(web).ShouldNotHaveBeenContacted()
		km.Audit().ShouldBeEmpty()
	})
}

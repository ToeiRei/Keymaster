// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"fmt"
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestEveryChangeToAnAccountIsAuditedWithoutItsSecret(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web").Described("web server")
		moved := web.Host("web2.example").Port(2222).Described("moved")

		km.Create(web)
		km.Update(moved)
		km.Deactivate(web)
		km.Delete(web)

		km.Audit().ShouldBe(
			Entry("account.create").Exactly("id", web, "username", "root", "host", "web.example", "port", 22,
				"description", "web server", "connector", "stub", "connectorSecret", Redacted("world", "target", "gen")),
			Entry("account.update").Exactly("id", web, "username", "root", "host", "web2.example", "port", 2222,
				"description", "moved", "connector", "stub", "connectorSecret", Redacted("world", "target", "gen")),
			Entry("account.set_active").Exactly("id", web, "active", false),
			Entry("account.delete").Exactly("ids", Ids(web), "rules", Ids()),
		)
	})
}

func TestTheAuditLogIsPagedNewestFirst(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		created := createManyAccountsAtOnce(km)

		km.Audit().ShouldBe(created...)
		first := km.AuditPage(0, 5)
		first.ShouldBe(created[49], created[48], created[47], created[46], created[45])
		km.AuditPage(first.Entries()[4].Id, 5).ShouldBe(created[44], created[43], created[42], created[41], created[40])
	})
}

func TestTheAuditLogIsPagedToItsEnd(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		created := createManyAccountsAtOnce(km)
		logs := km.AuditPage(0, 0).Entries()

		km.AuditPage(logs[47].Id, 0).ShouldBe(created[1], created[0])
		km.AuditPage(logs[49].Id, 10).ShouldBeEmpty()
	})
}

func TestNewEntriesDoNotShiftTheNextAuditPage(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		created := createManyAccountsAtOnce(km)
		first := km.AuditPage(0, 5).Entries()
		km.Create(Account("late"))

		km.AuditPage(first[4].Id, 5).ShouldBe(created[44], created[43], created[42], created[41], created[40])
	})
}

// createManyAccountsAtOnce creates 50 accounts within about the same
// millisecond, so their audit entries tie on time, and returns their
// entries oldest first.
func createManyAccountsAtOnce(km *Keymaster) []EntrySpec {
	facts := make([]Fact, 50)
	created := make([]EntrySpec, 50)
	for i := range facts {
		account := Account(fmt.Sprintf("host%02d", i))
		facts[i] = account
		created[i] = Entry("account.create").With("id", account)
	}
	km.Create(facts...)
	return created
}

func TestEveryImportIsAudited(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		snapshot := km.Export()

		other := km.Another()
		other.Import(snapshot, Merge)
		other.Import(snapshot, Full)

		other.Audit().ShouldBe(
			Entry("data.import").Exactly("mode", "merge", "publicKeys", 1, "accounts", 1, "rules", 1),
			Entry("data.import").Exactly("mode", "full", "publicKeys", 1, "accounts", 1, "rules", 1),
		)
	})
}

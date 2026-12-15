// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

// backupWorld is a bit of everything a snapshot has to carry.
var (
	backupAlice  = Key("alice").Described("rack 1").Expires(In(30 * Day)).Tagged("admins")
	backupOps    = Key("ops")
	backupWeb    = Account("web").Port(2222).Described("web server").Tagged("os:debian")
	backupOld    = Account("old").Inactive()
	backupAdmins = Tag("admins").Colored("green").Described("my keys")
	backupRules  = []RuleSpec{
		Rule(backupOps, AllAccounts),
		Rule(backupAlice, backupWeb).Until(In(2 * Hour)),
		Rule(backupAlice, backupOld).Until(Ago(Hour)),
		Rule(KeysTagged("admins"), AccountsTagged("os:debian")).Until(In(2 * Day)),
	}
)

func givenBackupWorld(km *Keymaster) {
	km.Given(backupAlice, backupOps, backupWeb, backupOld, backupAdmins,
		backupRules[0], backupRules[1], backupRules[2], backupRules[3])
}

// shouldHoldBackupWorld checks km holds backupWorld as declared.
func shouldHoldBackupWorld(km *Keymaster) {
	km.Keys().ShouldBe(backupAlice, backupOps)
	km.Accounts().ShouldBe(backupWeb, backupOld)
	km.ShouldHave(backupAlice, backupOps, backupWeb, backupOld, backupAdmins)
	km.Rules().IncludingExpired().ShouldBe(backupRules...)
	km.Tags().ShouldBe(Tag("admins"), Tag("os:debian"))
}

// shouldBeARestoreOf checks km holds backupWorld under the ids of source.
func shouldBeARestoreOf(km, source *Keymaster) {
	shouldHoldBackupWorld(km)
	km.ShouldHaveSameIdsAs(source, backupAlice, backupOps, backupWeb, backupOld)
}

func TestAnImportRestoresEverythingIntoAnotherDatabase(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		givenBackupWorld(km)
		snapshot := km.Export(WithAudit())

		other := km.Another()
		other.Import(snapshot)

		shouldBeARestoreOf(other, km)
		// km restores its own snapshot too, so both logs end in the same import
		km.Import(snapshot)
		other.Audit().All().ShouldEqual(km.Audit().All())
	})
}

func TestARestoredDatabaseKeepsWorking(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		givenBackupWorld(km)
		snapshot := km.Export(WithAudit())

		other := km.Another()
		other.Import(snapshot)

		// new ids come after the restored ones
		fresh, mail := Key("fresh"), Account("mail")
		other.Create(fresh, mail, Rule(fresh, mail))
		other.ShouldHave(fresh, mail, backupAlice, backupWeb)

		// the restored secret still logs in
		other.Deploy(backupWeb)
		other.Target(backupWeb).ShouldHaveReceived(ForAllAccounts(backupOps), backupAlice.Until(In(2*Day)))
	})
}

func TestAnImportReplacesWhatWasThere(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		givenBackupWorld(km)
		snapshot := km.Export()

		other := km.Another()
		stranger, gone := Key("stranger").Tagged("strange"), Account("gone")
		other.Given(stranger, gone, Rule(stranger, gone), Tag("strange").Colored("red"))
		other.Import(snapshot)

		other.ShouldNotHave(stranger, gone, Tag("strange"))
		shouldHoldBackupWorld(other)
	})
}

func TestAnImportWithoutAnAuditLogKeepsTheCurrentOne(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		givenBackupWorld(km)
		snapshot := km.Export()

		other := km.Another()
		other.Given(Account("own"))
		other.Import(snapshot)

		other.Audit().All().ShouldBe(
			Entry("account.create").With("host", "own.example"),
			Entry("data.import").Exactly("publicKeys", 2, "accounts", 2, "rules", 4),
		)
	})
}

func TestAnImportWithAnAuditLogReplacesTheCurrentOne(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		a, b, c := Account("a"), Account("b"), Account("c")
		km.Given(a, b, c)
		snapshot := km.Export(AuditMax(2))

		other := km.Another()
		other.Given(Account("own"))
		other.Import(snapshot)

		other.Audit().All().ShouldBe(
			Entry("account.create").With("host", "b.example"),
			Entry("account.create").With("host", "c.example"),
			Entry("data.import").Exactly("publicKeys", 0, "accounts", 3, "rules", 0),
		)
	})
}

func TestTheAuditLogIsExportedOnlyWhenAskedFor(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Given(Account("a"), Account("b"), Account("c"))

		plain := km.Snapshot(km.Export())
		plain.ShouldHaveVersion(2)
		plain.ShouldCarryNoAuditLog()

		whole := km.Snapshot(km.Export(WithAudit()))
		whole.ShouldHaveVersion(3)
		whole.ShouldCarryAuditEntries(3)

		km.Snapshot(km.Export(AuditMax(2))).ShouldCarryAuditEntries(2)
		km.Snapshot(km.Export(AuditSince(In(Day)))).ShouldCarryAuditEntries(0)
		km.Snapshot(km.Export(AuditSince(Ago(Day)))).ShouldCarryAuditEntries(3)
	})
}

func TestAnAuditLogSinceTheFutureRestoresAnEmptyAuditLog(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.Given(Account("a"))
		snapshot := km.Export(AuditSince(In(Day)))

		other := km.Another()
		other.Given(Account("own"))
		other.Import(snapshot)

		other.Audit().All().ShouldBe(Entry("data.import"))
		other.Accounts().ShouldBe(Account("a"))
	})
}

func TestASnapshotWithoutKeyDescriptionsStillImports(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice").Described("rack 1"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		older := km.Export().WithoutKeyField("Description")

		other := km.Another()
		other.Import(older)

		other.ShouldHave(alice.Described(""), web, Rule(alice, web))
	})
}

func TestBrokenOrForeignSnapshotsAreRefusedAndChangeNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web, Rule(alice, web))
		snapshot := km.Export(WithAudit())

		for _, refused := range []struct {
			snapshot Snapshot
			reason   string
		}{
			{Snapshot("not json"), "errors.client.backup_invalid"},
			{snapshot.WithVersion(99), "errors.client.backup_version"},
			{snapshot.WithVersion(1), "errors.client.backup_legacy"},
			{snapshot.WithMigration(""), "errors.client.backup_schema_invalid"},
			{snapshot.WithMigration("99999999999999"), "errors.client.backup_schema_unknown"},
		} {
			km.Try().Import(refused.snapshot).ShouldFailWith(refused.reason)
		}

		km.Keys().ShouldBe(alice)
		km.Accounts().ShouldBe(web)
		km.Rules().ShouldBe(Rule(alice, web))
		km.Audit().ShouldBeEmpty()
	})
}

func TestASnapshotMovesBetweenEveryPairOfEngines(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		givenBackupWorld(km)
		snapshot := km.Export(WithAudit())
		// km restores its own snapshot too, so every log ends in the same import
		km.Import(snapshot)

		for _, engine := range Engines() {
			other := km.AnotherOn(engine)
			other.Import(snapshot)

			shouldBeARestoreOf(other, km)
			other.Audit().All().ShouldEqual(km.Audit().All())
		}
	})
}

func TestTheLinksAndGlobalKeysOfAnOlderSnapshotBecomeRules(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops, web := Key("alice"), Key("ops"), Account("web")
		km.Given(alice, ops, web)
		older := km.Export().Edited(func(document map[string]any) {
			for _, key := range records(document, "public_keys") {
				key["IsGlobal"] = key["Data"] == ops.Data()
			}
			document["links"] = []any{map[string]any{
				"AccountId": idIn(document, "accounts", "Host", "web.example"), "PublicKeyId": idIn(document, "public_keys", "Data", alice.Data()),
				"ExpiresAt": map[string]any{"Time": In(Day), "Valid": true},
			}}
		})

		other := km.Another()
		other.Import(older)

		other.Rules().ShouldBe(Rule(ops, AllAccounts), Rule(alice, web).Until(In(Day)))
	})
}

func TestAnImportNormalizesTheTagsItCarries(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)
		edited := km.Export().Edited(func(document map[string]any) {
			aliceId := idIn(document, "public_keys", "Data", alice.Data())
			document["public_key_tags"] = []any{
				map[string]any{"PublicKeyId": aliceId, "Tag": "Mine"},
				map[string]any{"PublicKeyId": aliceId, "Tag": "mine"},
			}
			document["rules"] = []any{snapshotRule(aliceId, nil, "Web")}
		})

		other := km.Another()
		other.Import(edited)

		other.ShouldHave(alice.Tagged("mine"))
		other.Rules().ShouldBe(Rule(alice, AccountsTagged("web")))
	})
}

func TestSnapshotsWithBadTagsOrRulesAreRefusedAndChangeNothing(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, web := Key("alice"), Account("web")
		km.Given(alice, web)
		snapshot := km.Export()
		aliceId := idIn(snapshot.Field, "public_keys", "Data", alice.Data())
		webId := idIn(snapshot.Field, "accounts", "Host", "web.example")

		for _, refused := range []struct {
			what   string
			edit   func(map[string]any)
			reason string
		}{
			{"an invalid key tag", func(d map[string]any) {
				d["public_key_tags"] = []any{map[string]any{"PublicKeyId": aliceId, "Tag": "two words"}}
			}, "errors.client.tag_invalid"},
			{"a control character in a tag description", func(d map[string]any) {
				d["tags"] = []any{map[string]any{"Name": "x", "Color": "", "Description": "\x1b]52;c;x\x07"}}
			}, "errors.client.tag_description_invalid"},
			{"an invalid tag color", func(d map[string]any) {
				d["tags"] = []any{map[string]any{"Name": "x", "Color": "chartreuse", "Description": ""}}
			}, "errors.client.tag_color_invalid"},
			{"a rule naming an account and a tag", func(d map[string]any) {
				d["rules"] = []any{snapshotRule(aliceId, webId, "web")}
			}, "errors.client.rule_account_side"},
			{"a rule for a key that is not there", func(d map[string]any) {
				d["rules"] = []any{snapshotRule(99, nil, "")}
			}, "errors.client.backup_invalid"},
			{"a tag of a key that is not there", func(d map[string]any) {
				d["public_key_tags"] = []any{map[string]any{"PublicKeyId": 99, "Tag": "admins"}}
			}, "errors.client.backup_invalid"},
			{"a tag of an account that is not there", func(d map[string]any) {
				d["account_tags"] = []any{map[string]any{"AccountId": 99, "Tag": "web"}}
			}, "errors.client.backup_invalid"},
			{"a link without a key", func(d map[string]any) {
				d["links"] = []any{map[string]any{"AccountId": webId, "PublicKeyId": 0}}
			}, "errors.client.backup_invalid"},
			{"an account on a port above 65535", func(d map[string]any) {
				records(d, "accounts")[0]["Port"] = 65536
			}, "errors.client.port_invalid"},
		} {
			t.Log(refused.what)
			km.Try().Import(snapshot.Edited(refused.edit)).ShouldFailWith(refused.reason)
		}

		km.Keys().ShouldBe(alice)
		km.Accounts().ShouldBe(web)
		km.Rules().ShouldBeEmpty()
		km.Tags().ShouldBeEmpty()
		km.Audit().ShouldBeEmpty()
	})
}

// Older versions stored port 0, which connected on 22.
func TestAnAccountOnPortZeroIsRestoredOn22(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		web := Account("web")
		km.Given(web)
		snapshot := km.Export().Edited(func(d map[string]any) {
			records(d, "accounts")[0]["Port"] = 0
		})

		km.Import(snapshot)

		km.Accounts().ShouldBe(web)
	})
}

// records are the rows of a table in a snapshot document.
func records(document map[string]any, table string) []map[string]any {
	rows, _ := document[table].([]any)
	var records []map[string]any
	for _, row := range rows {
		if record, ok := row.(map[string]any); ok {
			records = append(records, record)
		}
	}
	return records
}

// idIn is the id of the row of a table in a snapshot document whose field
// holds value; document is a document or a [Snapshot.Field].
func idIn[D map[string]any | func(string) any](document D, table, field string, value any) any {
	var rows map[string]any
	switch d := any(document).(type) {
	case map[string]any:
		rows = d
	case func(string) any:
		rows = map[string]any{table: d(table)}
	}
	for _, record := range records(rows, table) {
		if record[field] == value {
			return record["ID"]
		}
	}
	panic("no " + table + " row with that " + field)
}

// snapshotRule is a rule row of a snapshot: for the key keyId, to the
// account accountId (nil for none) or accounts tagged accountTag.
func snapshotRule(keyId, accountId any, accountTag string) map[string]any {
	account := map[string]any{"Valid": false}
	if accountId != nil {
		account = map[string]any{"Int64": accountId, "Valid": true}
	}
	return map[string]any{"ID": 1, "PublicKeyId": map[string]any{"Int64": keyId, "Valid": true}, "PublicKeyTag": "",
		"AccountId": account, "AccountTag": accountTag, "ExpiresAt": map[string]any{"Valid": false}}
}

<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# clienttest

Scenario tests for `client.Client`. They run on every database engine, and the
`stub` connector stands in for real hosts.

```go
func TestBulkDeployReportsTheTargetThatIsDown(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		alice, ops := Key("alice"), Key("ops")
		web, db, mail := Account("web"), Account("db"), Account("mail")
		km.Given(alice, ops, web, db, mail, Rule(ops, AllAccounts), Rule(alice, web), Rule(alice, db))
		km.Target(db).Down()

		deploy := km.Try().DeployAll(web, db, mail)

		deploy.ShouldSucceedFor(web, mail)
		deploy.ShouldFailFor(db, stub.ErrDown)
		km.Target(web).ShouldHaveReceived(ForAllAccounts(ops), alice)
		km.DirtyAccounts().ShouldBe(db)
	})
}
```

## Scope

Scenarios test what the client promises through its interface: records,
tags and rules, dirty tracking, deploy and verify, onboarding, rotation, transfer,
decommissioning, backups and the audit log. The connector is not under test:
how an SSH connector writes `authorized_keys` is the connector's job, so the
stub only records what the client hands to it.

Some tests need the internals of `core`, such as statement counts, SQL
fault injection, legacy schemas or unexported functions. They stay white-box
tests in `package core`, next to the scenarios.

## Running

```sh
go test ./core/                                  # sqlite, postgres and mysql
KEYMASTER_TEST_DATABASES=sqlite go test ./core/  # without Docker
KEYMASTER_TEST_DATABASES=postgres go test ./core/ -run TestBulkDeploy
```

- **Locally**, scenarios run on all three engines. Postgres and MySQL start once
  per test binary in [testcontainers](https://golang.testcontainers.org/), and
  every scenario gets its own fresh database. Without Docker the run fails; set
  `KEYMASTER_TEST_DATABASES=sqlite` to skip the containers on purpose.
- **On GitHub Actions** (`GITHUB_ACTIONS=true`), scenarios run on SQLite only.
- **Parallelism:** scenarios run in parallel. On Postgres and MySQL, at most 8
  run at once, each holding one slot however many databases it opens with
  `km.Another()`. Databases opened on another engine with `km.AnotherOn`
  take no slot there.
- **Windows:** the harness points the testcontainers reaper at the Docker
  Desktop socket by itself.
- **Race detector (`-race`):** it needs cgo. Run the tests in a `golang`
  container with `-v /var/run/docker.sock:/var/run/docker.sock` and
  `TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal`.

A package with scenarios calls `clienttest.Main` from its `TestMain`, with a
factory that opens the client under test (see `core/main_test.go`). Further
ways to it, there through client and server over HTTP/1.1 and HTTP/2, run every
scenario again on SQLite.
`clienttest` does not import any client implementation.

## Anatomy of a scenario

`Run` runs the scenario as a parallel subtest per engine, named `sqlite`,
`postgres` and `mysql`. Every scenario follows three steps:

1. **Given:** declare the world with `km.Given(...)`: specs, and the facts
   `Deployed(accounts...)` and `Verified(accounts...)`. Afterwards the audit
   log and the targets count as empty: expectations only see what the
   scenario does next. `km.Mark()` takes such a mark at any later step, for
   `km.Audit().Since(mark)`.
2. **Act:** call an action. It must succeed unless it is called through
   `km.Try()`.
3. **Check:** call `Should…` expectations. They compare against what the
   scenario declared, and they name records by their aliases when they fail.

## Specs and aliases

Specs are immutable values. Every modifier returns a changed copy.

| Spec | Defaults | Modifiers |
|---|---|---|
| `Key("alice")` | comment `alice`, untagged, never expires | `.Tagged(tags...)`, `.Expires(t)`, `.Described(s)`, `.Comment(s)` |
| `Account("web")` | `root@web.example:22`, active, untagged | `.User(u)`, `.Host(h)`, `.Port(p)`, `.Described(s)`, `.Inactive()`, `.Active()`, `.OnAnotherConnector()`, `.Tagged(tags...)` |
| `Rule(alice, web)` | never expires | `.Until(t)` |
| `Tag("web")` | no color, no description | `.Colored(c)`, `.Described(s)`, `.Used(keys, accounts, rules)` (for `ShouldHave`) |
| `Access(alice)` | never expires, through no rule | `.Until(t)`, `.Via(rules...)`, `.ForAllAccounts()` (for `km.AccessOf(a)`) |

- **The alias is a record's identity.** Key material is derived from the alias,
  so `Key("alice")` is the same key in every database and in every
  `km.Another()`.
- **Natural identity covers records the client created itself**, as onboarding
  and imports do. The harness finds them by key material, or by user and host.
- **Rules have sides.** The key side is a key, `KeysTagged("admins")` or
  `AllKeys`; the account side is an account, `AccountsTagged("web")` or
  `AllAccounts`. A rule's sides are its identity, so `km.Update(rule.Until(t))`
  and `km.Delete(rule)` find it. `km.Try().CreateRule(client.Rule{...})` is for
  sides no spec can express.
- **Tags are declared as the client stores them:** normalized and sorted.
  Normalization is tested with `km.SetTags(spec, "  Web ")`, which passes tags
  as written, against a literal expected spec.
- **What a target receives** is a list of `KeyRef`: a key never expires,
  `alice.Until(t)` expires at `t`, and `ForAllAccounts(k)` marks a key a rule
  for all accounts gives.

## Time

- `Now` is fixed when the package loads, as whole seconds in UTC; every engine
  stores that exactly.
- `In(d)` and `Ago(d)` refuse offsets below a minute. The client compares
  expiries with its own clock, so a scenario must stay clear of that boundary.
- `Never` is the zero time.
- Matchers compare times with `time.Equal` and never round what the client
  returned.

## Actions

| Must succeed | Expected to fail, or the outcome is the point |
|---|---|
| `km.Given`, `km.Create`, `km.Update`, `km.Delete` | `km.Try().Create`, `.Update`, `.Delete`, `.CreateKeyFromLine` |
| `km.Activate`, `km.Deactivate`, `km.SetTags(spec, tags...)`, `km.RenameTag(old, new)` | `km.Try().Activate`, `.SetTags`, `.RenameTag`, `.CreateRule(client.Rule{...})` |
| `km.Deploy`, `km.DeployAll`, `km.Verify`, `km.VerifyAll` | `km.Try().Deploy`, `.DeployAll`, `.Verify`, `.VerifyAll` |
| (each in one call) | `km.Try().Add(fact)`, `.ChangeTags(add, remove, facts...)`, `.SetActive(active, accounts...)`, `.EditTag(name, tag)`, `.MergeTags(keep, others...)`, `.DeleteTags(names...)` |
| `km.Rotate`, `km.Decommission`, `km.ForceDecommission` | `km.Try().Rotate`, `.Decommission`, `.ForceDecommission` |
| `km.Inspect`, `km.InspectWith`, `km.Onboard`, `km.CancelOnboarding` | `km.Try().Inspect`, `.InspectWith`, `.Onboard`, `.OnboardSelecting` |
| `km.Transfer` | `km.Try().Transfer`, `.TransferInto(a, ttl, FailingWriter())` |
| `km.Export`, `km.Import(s)` | `km.Try().Export`, `.Import` |
| `km.InTransaction(fn)` (return `ErrRollback` to roll back) | `km.Try().InTransaction` |
| `km.Maintain`, `km.BootstrapKey` | `km.Try().Open()` (a second client on the same database), `.BootstrapKey(c)`, `.SecretFields(c)` |
| (lists are expectations, below) | `km.Try().ListKeys()`, `.ListAccounts()`, `.ListRules()`, `.ListTags()` |

- **`Try()` results must be checked.** Each one has to be checked with
  `ShouldSucceed`, `ShouldFail` or `ShouldFailWith(want)`, or the test fails.
  `want` is an `error` (compared with `errors.Is`), an i18n message id such as
  `"errors.client.out_of_sync"`, or `Containing("text")`.
- **Calls on several accounts report per account:** check them with
  `ShouldSucceedFor(...)` and `ShouldFailFor(a, want)`.
- **`km.Update(spec)` writes the whole intent:** a key or an account with its
  tags and whether it is active, a rule's expiry, a tag's metadata. Unchanged
  tags write no audit entry.
- **`km.Try().Create(facts...)` creates in one transaction**, so a failure,
  such as a bad tag, leaves nothing behind. With `Deployed` or `Verified`
  among the facts there is no transaction.
- **A second onboarding attempt** after a failed one takes the same inspection
  as another spec of the same target: `km.Onboard(inspection.As(web.Tagged("web")), keys...)`.
- **`km.Another()` and `km.AnotherOn(engine)`** open a fresh database that
  reaches the same targets, for backups.
- **`km.Cancelled()`** is `km` with a cancelled context.
- **Export options:** `WithAudit()`, `AuditMax(n)` and `AuditSince(t)`.
  `km.Try().Export(...)` returns the snapshot and its result. After an
  import that brings an audit log, `km.Audit()` starts at the import. To build
  snapshots an older or foreign version would write, edit them with
  `s.WithVersion(n)`, `.WithMigration(id)`, `.WithoutKeyField(f)`, or with
  `.Edited(fn)` on the JSON document.

## Scripting targets

`km.Target(account)` is that account's stub target.

| Call | Effect |
|---|---|
| `.Down()` / `.Up()` | every call fails with `stub.ErrDown` |
| `.FailNext(stub.OpDeploy, err)` | the next deploy fails with `err`; failures queue up |
| `.ChangedByHand(keys...)` | the host drifts; verify reports it as out of sync. Keys are `KeyRef`s, as for `ShouldHaveReceived` |
| `.Authorizes(keys...)`, `.Unrepresentable(lines...)` | what onboarding finds |
| `.Asks("question", "yes", "no")` | the next call asks the user; script the answer with `km.Answering(Choose(0))` or `Abort()` |
| `.During(stub.OpRotate, fn)` | runs `fn` after the call took effect, before it returns to the client. `fn` may run on a goroutine of the client, where a test must not stop: use `Try()` forms there, not the actions that must succeed |
| `.FailAbort(err)` | aborting a transfer fails |

Targets accept system keys by generation. A new account holds generation 0,
and every rotation adds the next generation. A deploy keeps only the
generation it logged in with, and decommissioning removes all generations.

## Expectations

| Area | Expectations |
|---|---|
| Records | `km.ShouldHave(specs...)` checks every declared attribute of keys and accounts (tags included), both as `Get*` and as the list endpoints return it, of rules (expiry) through `ListRules`, and of tags (metadata, `.Used` counts) through `ListTags`; `km.ShouldNotHave(specs...)` |
| Lists | `km.Keys()`, `.Accounts()`, `.DirtyAccounts()`, `.KeysFor(a)`, `.AccountsFor(k)`, then `.ShouldBe(...)` (any order), `.ShouldBeInOrder(...)` or `.ShouldBeEmpty()`; `.KeysFor` and `.AccountsFor` take `.IncludingExpired()` (the others refuse it: the client has nothing to leave out). `km.Rules()` (with `.IncludingExpired()`) and `km.Tags()` (by name) have `.ShouldBe` and `.ShouldBeEmpty` |
| Access | `km.AccessOf(a).ShouldBe(Access(alice).Until(t).Via(rules...))`, every value declared |
| Dirty state | `km.ShouldBeDirty(...)` / `ShouldBeClean(...)` ask both `IsAccountDirty` and `ListAccountsDirty`; pass an account declared `.Inactive()` to expect it off the list |
| Targets | `.ShouldHaveReceived(keys...)` checks the last deploy or onboarding: comments, `ForAllAccounts` and expiries as declared; also `.ShouldHaveSerial(n)`, `.ShouldAcceptSystemKeys(gens...)`, `.ShouldHaveSeen(ops...)`, `.ShouldNotHaveBeenContacted()`, `.ShouldAuthorize(keys...)` (what the host holds now), `.ShouldHoldTransferKeys(n)`, and `.LastCall(op)` with `.ShouldUseGeneration(n)`, `.ShouldAskForKeyType(t)`, `.ShouldKnowAbout(accounts...)` (the caches handed to onboarding, empty for accounts never deployed), `.ShouldLogInWith(credential)` |
| Secrets | `km.ShouldUseSecretGeneration(a, n)` |
| Audit log | `km.Audit()` (since the mark) or `km.Audit().All()`, with `.ShouldBe(entries...)` (exact sequence), `.ShouldContain(...)` (ordered subsequence), `.ShouldNotContain(...)` or `.ShouldEqual(other)` (same ids, actions and details); `km.AuditPage(after, limit)` pages newest first below the entry `after`, like the client |
| Progress | `run.Progress().ShouldFinish(...)`, `.ShouldHaveReported(a, "client.status.error")`; reading the progress does not check the outcome |
| Onboarding | `inspection.ShouldFind(keys...)`, `.ShouldSkip(lines...)`, `.ShouldHaveWipedCredentials()`, `.Progress()` |
| Transfers | `transfer.ShouldBeInstalled()` (the written key is the one on the target), `.Key()` |
| Snapshots | `km.Snapshot(s).ShouldHaveVersion(n)`, `.ShouldCarryNoAuditLog()`, `.ShouldCarryAuditEntries(n)`; `s.Field(name)` for the rest |
| Connectors | `km.ShouldOfferConnectors(keys...)`, `km.ShouldAskForSecretFields(c, fields...)`, `km.ShouldHandOutBootstrapKey(private, authorized)` |
| Questions | `km.ShouldHaveAsked(questions...)`, or `km.Asked()` |

Audit entries:

- `Entry("rule.create").With("publicKeyId", alice, "accountId", web, "expiresAt", Never)` matches
  some of an entry's details; `.Exactly(...)` matches all of them, in order.
- Imports write `data.import`, so expect it after `km.Import`.
- Values can be a string, int, bool, time, a key, account or rule spec
  (rendered as its id now, or its last id once it is gone) or one of these
  matchers: `Ids(specs...)` (in any order), `Former(spec)` (the id a spec had
  before it was created again, or before a tag rename merged its rule away),
  `Redacted(fields...)`, `AnyValue`, `Containing(s)`.
- Bulk deploys write their entries concurrently. Check those with one
  `ShouldContain` call per entry.

## Built-in invariants

Every scenario also checks, without writing anything for it, that:

- every `Try()` result was checked, and every scripted answer was used;
- no question came without a scripted answer;
- every call on several accounts ends at progress 1 for each account, and no
  progress report changed after it was sent;
- no onboarding session was left open;
- no call reached a target with another target's secret or another world's
  context;
- every audit entry names its referer, host and user, and none leaks the stub
  secret.

## Rules

1. **Exactly one call site per client method.** `calls.go` is the only file
   that calls the client. `calls_test.go` fails when `client.Client` and
   `calls` differ in their methods; that no other file calls the client is
   for review to keep.
2. **Expect what was declared.** Never compute an expected value the way the
   client would, such as an effective expiry, which accounts a rule
   reaches, the dirty state or a merge result. Write the value down:
   `ShouldHaveReceived(ops, soon.Until(In(Hour)))`, not a helper that works the
   expiry out.
3. **The stub remembers and replays.** It has no policy beyond its own cache
   and the scripted queue.
4. **Scenarios never read tables.** Anything that needs SQL is a white-box test.
5. **Order only when it is the point:** use `ShouldBeInOrder` with a literal
   list.

## When the client interface changes

1. `calls.go` stops compiling, or `calls_test.go` names the method that lacks a
   call site. Fix the call site.
2. A new parameter becomes a spec field with a neutral default, so scenarios
   that do not care stay unchanged.
3. A new method gets an action (and its `Try()` form) or an expectation. Then
   add scenarios.

## The stub

- **Routing:**
  - `stub.NewWorld` registers the state of one scenario, its world.
  - Accounts carry their world and target in the secret (`stub.SecretValues`).
  - Onboarding carries no secret yet, so it is routed by the world in the
    context (`stub.WithWorld`).
- **Isolation:** parallel scenarios never share targets, and nothing changes
  the global connector registry. The stub is registered as `stub.Key`, and
  again as `stub.OtherKey` for what the client keeps apart by connector.
- **Known caches:** onboarding records the target of each cache it is handed,
  or `stub.NeverDeployed` for an empty one.
- **Cache:** the stub's cache is a fingerprint of records, serial and system
  key generation. It is independent of record order, so `VerifyOffline`
  drives the client's real dirty tracking.
- **Self-check:** a secret used against the wrong target fails with
  `stub.ErrCrossWired`. Every scenario checks for that.

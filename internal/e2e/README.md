<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# End-to-end tests

These tests build Keymaster and use it as you would: commands on this machine, real SSH
servers in Docker. Whether a deploy worked is not read from Keymaster's output; the test
logs in to the host with the keys and sees who gets in.

```sh
make e2e
go test -tags e2e ./internal/e2e -run TestTheLifeOfAnAccount/dropbear -v
```

They need Go, Docker and the `docker` command, and network access for images, packages and the last
release. The first run downloads the distributions and takes longer.

They run on your machine only, not on GitHub: the farm is too big for that. Without the `e2e` tag,
`go test ./...` leaves them out. Run them before a release and after changes to how Keymaster
works on hosts.

## The farm

`farm` in `harness_test.go` lists the servers: Debian, Ubuntu (18.04 for an old OpenSSH), Alpine,
AlmaLinux, Fedora, openSUSE and Arch with the OpenSSH they ship, Dropbear, OpenWrt, TinySSH, and OpenSSH with
its keys in another file or locked down. To add a distribution, add a line with its image; the
Dockerfiles are in `hosts`.

**Nothing stays behind:** containers, networks, volumes and the images built here are removed after
the run. If it is cut off, the reaper of testcontainers does it; only a
`keymaster-e2e...` folder stays in the temporary directory then. Only Docker's build cache stays, so
the next run is fast, and the images of the databases and the reaper.

## Fuzzing

`TestWeirdNames` makes up usernames, descriptions, tags and key comments (line breaks, quotes, terminal
codes, scripts of all kinds, Keymaster's own markers, foreign key lines) and takes each through the
life of an account. Keymaster may refuse a name. If it accepts one, everything has to work as with
any other: the right people get in and nobody else, lists show one line for each entry, a backup
brings everything back. It only runs when asked to, for as long as you like:

```sh
make fuzz FUZZTIME=8h
```

```powershell
$env:KEYMASTER_E2E_FUZZ = "8h"; go test -tags e2e -count=1 -parallel 8 -timeout 0 -run TestWeirdNames ./internal/e2e
```

Findings go to `internal/e2e/fuzz.log` at once, up to three of each kind, and a little later the smallest
names that still show it; stopping the run loses nothing. Set `KEYMASTER_E2E_FUZZ_SEED` to the seed of a finding to
try that case again on all four servers. Keep the computer from going to sleep.

## The tests

| Test | What it protects |
|---|---|
| `TheLifeOfAnAccount` | deploy, taking access away, rotation, drift and decommissioning, on the whole farm |
| `TheSystemKeyGetsNoShell` | Keymaster's own key opens no shell once deployed, on all but TinySSH, which cannot restrict a key |
| `KeymasterKnowsWhereKeysComeFrom` | keys in other files the server reads are noticed, and there is no warning about those it ignores |
| `ARotationTheHostRefusesIsUndone` | a new key that does not work never replaces the old one |
| `AKeyTypeTheHostDoesNotKnowIsNeverInstalled` | an unsupported key type stops before the host is touched |
| `AnotherHostKeyStopsADeploy` | nothing is written to a host that is not the known one |
| `AStrictHostDoesNotBlockKeymaster` | OpenSSH's default `PerSourcePenalties` leave Keymaster alone, with many runs or many accounts |
| `AHostThatIsDownDoesNotStopTheOthers` | one dead host does not hold up the rest |
| `AnOutageLocksNobodyOut` | the connection dies after every single packet of a deploy and a rotation; people still get in, and Keymaster can repair the host |
| `AnUpgradeKeepsTheHosts` | hosts deployed by the last release work on after the upgrade |
| `MovingToAnotherDatabaseKeepsTheHosts` | the same after `migrate` to PostgreSQL or MySQL |
| `WhatALostDeviceDidIsUndoneOnTheHost` | the container image, two paired devices, and a rollback that reaches the host |
| `ADeviceCannotGiveAccessWithoutThePassword` | a paired device alone cannot hand out access |
| `WeirdNames` | see above; skipped unless asked for |

Every test has its own hosts and database. What the client promises on every database is tested in
[`client/clienttest`](../../client/clienttest/README.md), with a stub instead of hosts; put a test
here only if it needs a real host or the real program.

After a release, set `lastRelease` in `installations_test.go`.

Not covered: the TUI and the GUI, onboarding (it has no command), entering the server's
password (it needs a terminal), and a host that loses power during a write.

The other tests turn `PerSourcePenalties` off where the server knows them, as the logins that
have to fail would get the test blocked.

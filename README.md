<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 🔑 Keymaster

[![CI](https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml/badge.svg)](https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml)
[![Coverage](coverage.svg)](coverage.svg)
[![Release](https://img.shields.io/github/v/tag/ToeiRei/Keymaster?label=release)](https://github.com/ToeiRei/Keymaster/releases)
[![Go](https://img.shields.io/badge/go-1.27.5-blue.svg)](https://golang.org)
[![PkgGoDev](https://pkg.go.dev/badge/github.com/toeirei/keymaster/v2)](https://pkg.go.dev/github.com/toeirei/keymaster/v2)
[![License](https://img.shields.io/github/license/ToeiRei/Keymaster)](LICENSE)

**The right SSH keys on the right hosts. Nothing to install on them.**

Keymaster keeps track of who may log in where, and writes the `authorized_keys`
files of your hosts over SSH. Start with one program and one file. When
you outgrow that, add a server; the way you work stays the same.

> A tool should do the job without making you manage the tool itself.

## Quickstart

1. Download Keymaster from the [releases page](https://github.com/ToeiRei/Keymaster/releases), or:

   ```sh
   go install github.com/toeirei/keymaster/v2@latest
   ```

2. Run `keymaster`. It creates its database, `keymaster.db`, in the current
   directory; [choose another place](DOCUMENTATION.md#configuration) if you like.

3. Under **Accounts**, add a login such as `root@web1` and pick which of its
   keys to keep.

   **This rewrites `authorized_keys`: keys you do not pick are removed.** Keep
   another way into the host. [More on onboarding](DOCUMENTATION.md#onboarding-an-account)

4. Add public keys, give them to accounts, and deploy.

## What it does

- **Rules instead of lists.** Give one key to one host, or everything tagged
  `admins` to everything tagged `os:debian`, with an end date if you want.
- **Careful with your hosts.** After a deploy, Keymaster checks that it can still log
  in, and puts the old file back if not.
- **Finds changes made by hand.** `keymaster audit` compares hosts with what
  should be there; run it from cron.
- **Rotates its own keys.** Each onboarded account has its own, limited to file transfer where
  the SSH server supports it.
- **Not only OpenSSH.** Dropbear works too, and Keymaster can
  [test what a host supports](DOCUMENTATION.md#testing-a-host).
- **Remembers.** An audit log of what changed, and backups you can restore.

## Grows with you

| You have | You use |
|---|---|
| A few machines | Keymaster and its SQLite file. No setup |
| Many hosts | Tags and rules, and the [commands](DOCUMENTATION.md#deployment-and-audit) in scripts and cron |
| Several databases | [Profiles](DOCUMENTATION.md#profiles) (next release) |
| Several devices | [Keymaster on a server](DOCUMENTATION.md#keymaster-on-a-server) (next release): one place works on the database and the hosts, your devices connect to it |
| A database server already | PostgreSQL or MySQL; [`migrate`](DOCUMENTATION.md#backups-restore-and-database-migration) copies everything over |

Work in the terminal interface, with commands, or from the next release on in a
[window](DOCUMENTATION.md#graphical-interface) (`keymaster -g`).

## Know before you use it

- Keymaster stores the private keys it logs in with **unencrypted** in its database
  and backups. Protect both, and read the
  [security notes](DOCUMENTATION.md#system-key-and-security). Your users' private
  keys are never stored.
- It manages keys, not people: it creates no users and is no identity provider.
  The [FAQ](FAQ.md) says where its scope ends.

## More

- [Documentation](DOCUMENTATION.md), [FAQ](FAQ.md) and [changelog](CHANGELOG.md)
- Found a bug? **Help → Report a bug** in Keymaster prepares a report. For
  vulnerabilities, see [SECURITY.md](SECURITY.md).
- Want to help? Start with [CONTRIBUTING.md](CONTRIBUTING.md) and open an issue
  before larger changes. Translations are welcome, too: they are in [`locales/`](locales/).
  We have a [Code of Conduct](CODE_OF_CONDUCT.md).

MIT licensed, see [LICENSE](LICENSE). Third-party licenses are in [NOTICE.md](NOTICE.md).

<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/keymaster-dark.svg">
    <img alt="Keymaster" src="docs/logo/keymaster-light.svg" width="380">
  </picture>
</h1>

<p align="center">A lightweight, agentless SSH key manager that just does the job.</p>

<p align="center">
  <a href="https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml/badge.svg"></a>
  <a href="coverage.svg"><img alt="Coverage" src="coverage.svg"></a>
  <a href="https://github.com/ToeiRei/Keymaster/releases"><img alt="Release" src="https://img.shields.io/github/v/tag/ToeiRei/Keymaster?label=release"></a>
  <a href="https://golang.org"><img alt="Go" src="https://img.shields.io/badge/go-1.27.5-blue.svg"></a>
  <a href="https://pkg.go.dev/github.com/toeirei/keymaster/v2"><img alt="PkgGoDev" src="https://pkg.go.dev/badge/github.com/toeirei/keymaster/v2"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/ToeiRei/Keymaster"></a>
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#core-features">Features</a> ·
  <a href="#the-interface">Interface</a> ·
  <a href="DOCUMENTATION.md">Documentation</a> ·
  <a href="FAQ.md">FAQ</a> ·
  <a href="#contributing">Contributing</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo/window-dark.png">
  <img alt="The dashboard of Keymaster's graphical interface with example data" src="docs/logo/window-light.png">
</picture>

## What is Keymaster?

Keymaster centralizes control of your `authorized_keys` files. Fed up with
complex configuration management tools or manually scattering keys across your
fleet? Keymaster is for you. It uses a SQLite database as the source of truth
and an SSH "system key" for each managed account to maintain access. No agents
to install on remote hosts, no complex server setup.

See the [documentation](DOCUMENTATION.md) for the full guide and the
[FAQ](FAQ.md) for what Keymaster manages and where its scope ends.

## Core Features

<table>
<tr>
<td width="50%" valign="top">

**Agentless deployment**<br>
Uses standard SSH/SFTP to connect to hosts and manage `authorized_keys` files.
No remote agents required.

</td>
<td width="50%" valign="top">

**Automatic system key hardening**<br>
Adds SFTP-only restrictions to its own system key on deployment, when
supported by the SSH server.

</td>
</tr>
<tr>
<td valign="top">

**Modern interactive TUI**<br>
A beautiful and responsive terminal UI built with `lipgloss` that makes key
management intuitive and efficient.

</td>
<td valign="top">

**Graphical interface**<br>
`keymaster -g` opens the same features in a window on Windows, Linux and
Apple-silicon Macs; on Windows, a double-click is enough.

</td>
</tr>
<tr>
<td valign="top">

**Key rotation**<br>
`rotate-key` installs and tests a new per-account key before removing the old
one.

</td>
<td valign="top">

**Fleet-wide actions**<br>
Deploy key updates or `audit` your entire fleet for configuration drift with a
single command.

</td>
</tr>
<tr>
<td valign="top">

**Guided onboarding**<br>
Adding a host verifies its host key, lets you keep the keys already on it and
never stores the login credential you used.

</td>
<td valign="top">

**Database portability**<br>
`backup` accounts, keys, tags and rules to compressed JSON, `restore` them, or
`migrate` them from SQLite to PostgreSQL/MySQL. The audit log can be included,
trimmed by age or count.

</td>
</tr>
<tr>
<td valign="top">

**Scriptable CLI**<br>
Manage keys and accounts, deploy, audit, and run maintenance commands from
scripts.

</td>
<td valign="top">

**Flexible backend**<br>
Start with the default zero-config SQLite database, and migrate to PostgreSQL
or MySQL as your needs grow.

</td>
</tr>
<tr>
<td valign="top">

**Custom SSH key paths**<br>
An account can keep its keys in another file than `~/.ssh/authorized_keys`, as
some SFTP servers need. See
[Custom SSH authorized-keys paths](DOCUMENTATION.md#custom-ssh-authorized-keys-paths).

</td>
<td valign="top">

**Admin passkeys**<br>
Sign in to the admin UI of a server with a passkey instead of its password. See
[Admin passkeys](DOCUMENTATION.md#admin-passkeys).

</td>
</tr>
<tr>
<td colspan="2" valign="top">

**Use it from anywhere**<br>
Run `keymaster serve` at home, on a machine or
[in a container](DOCUMENTATION.md#in-a-container), and manage your hosts from
any paired device.

</td>
</tr>
</table>

**Multi-language support:** the interface is fully internationalized. We are
actively looking for translators! See [Contributing](#contributing).

## The Interface

Keymaster comes with a terminal interface (TUI) and a
[graphical one](DOCUMENTATION.md#graphical-interface) with the same pages.
The dashboard shows key-management status and recent activity at a glance.

| | Start it with |
| --- | --- |
| Terminal | `keymaster` |
| Window | `keymaster --graphical` or `keymaster -g` |

<details>
<summary>More of the window: accounts and analytics</summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo/accounts-dark.png">
  <img alt="The list of accounts with their tags, status and last contact, with example data" src="docs/logo/accounts-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo/analytics-dark.png">
  <img alt="Deploys and verifies of a year in the graphical interface, with example data" src="docs/logo/analytics-light.png">
</picture>

</details>

<details>
<summary>The dashboard in the terminal</summary>

```text
🔑 Keymaster
An agentless SSH key manager that just does the job.
─────────────────────────────────────────────────────────────────────────────────────────────────────
▌Dashboard     System Status
 Public Keys
 Accounts      Managed Accounts: 33/33 (active/total)
 Verify        Public Keys:      15 (4 for all accounts)
 Deploy
 Audit Log     Deployment Status
 Settings
 Help          Current: 33
               Dirty:    0

               Security Posture

               Key-Type Spread: ecdsa-sha2-nistp256: 1, ssh-ed25519: 7, ssh-rsa: 7

               Recent Activity

               Time          Action          Details
               Dec 13 15:34  Unassign Key    account="Docker (SuSE MicroOS) (current)" publicKeyId="r
               Dec 13 15:36  Unassign Key    account="Jettison (current)" publicKeyId="root@ansible (
               Dec 13 15:38  Verify Account  account="Jettison (current)" result=error error="remote 
               Dec 13 15:38  Verify Account  account="Docker (SuSE MicroOS) (current)" result=error e
               Dec 13 15:39  Deploy Account  accounts="Jettison (current), Docker (SuSE MicroOS) (cur
               Dec 13 15:39  Deploy Account  account="Jettison (current)" result=success keyCount=4 c
               Dec 13 15:39  Deploy Account  account="Docker (SuSE MicroOS) (current)" result=success 


─────────────────────────────────────────────────────────────────────────────────────────────────────
↑/k up • ↓/j down • →/enter open • r reload • q quit • ? help
```

</details>

In **Audit Log**, select an entry and press Enter to inspect its complete
recorded details. Scroll with the arrow keys or `j`/`k`, and close with Esc.
Press `f` to filter activity. The dashboard's activity filter is configurable
under **Settings**; filtering does not delete audit entries.

## Quickstart

1. **Install:** download a prebuilt binary from the
   [releases page](https://github.com/ToeiRei/Keymaster/releases), or install with Go:

   ```sh
   go install github.com/toeirei/keymaster/v2@latest
   ```

2. **Start Keymaster:**

   ```sh
   keymaster       # terminal interface
   ```

   The default SQLite database is `keymaster.db` in the **current working
   directory**. See [configuration](DOCUMENTATION.md#configuration) to choose
   a persistent location.

3. **Add your first account:** Open **Accounts** and add an
   existing remote login, host, port, and optional description. Choose a
   one-time login method, verify the host key, and select the existing keys
   you want to keep. Keymaster installs and verifies its system key.

   > [!WARNING]
   > **Onboarding rewrites `authorized_keys`:** unselected keys and skipped
   > lines are removed. Review the selection and keep independent recovery
   > access. See [onboarding](DOCUMENTATION.md#onboarding-an-account) for details.

4. **Manage access:** Add or import public keys, give them to accounts with rules, and
   deploy changes from the TUI or the GUI. For CLI commands, backups, transfers, and
   troubleshooting, see the [documentation](DOCUMENTATION.md).

### A Note on Security & The System Key

> [!IMPORTANT]
> Keymaster stores its system private keys and other connector secrets
> unencrypted in the database and backups. Restrict access to both and keep
> independent recovery access. The system key's SFTP restrictions are not a
> filesystem sandbox. Read the [security guidance](DOCUMENTATION.md#system-key-and-security)
> before use.

## Philosophy

This tool was born out of frustration. Existing solutions for SSH key management often felt like using a sledgehammer to crack a nut—requiring complex configuration, server daemons, and constant management. This is especially true for smaller teams or homelabs where simplicity is paramount.

Keymaster is different. It's built on a simple premise:

> A tool should do the job without making you manage the tool itself.

It's designed for sysadmins and developers who want a straightforward, reliable way to control SSH access without the overhead. It's powerful enough for a fleet but simple enough for a home lab.

## Contributing

Keymaster is an open-source project, and contributions are always welcome! Whether it's reporting a bug, submitting a feature request, or writing code, we appreciate your help.

We are particularly looking for help with **translations**. If you speak a language other than English, you can contribute by opening a pull request that adds or improves a file in [`locales/`](locales/).

Use **Help → Report a bug** in the TUI to prepare a bug report.
Review the draft for sensitive information before submitting it on GitHub.
For vulnerabilities, follow the private reporting process in [SECURITY.md](SECURITY.md).

Please read our [**Contributing Guidelines**](CONTRIBUTING.md) for details on our code conventions and the development process. All contributors are expected to follow our [**Code of Conduct**](CODE_OF_CONDUCT.md).

---

## License

This project is licensed under the MIT License - see the `LICENSE` file for details. For a detailed list of third-party dependencies and their license texts, please see the `NOTICE.md` file.

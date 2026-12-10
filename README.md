# 🔑 Keymaster

[![CI](https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml/badge.svg)](https://github.com/ToeiRei/Keymaster/actions/workflows/ci.yml)
[![Coverage](coverage.svg)](coverage.svg)
[![Release](https://img.shields.io/github/v/tag/ToeiRei/Keymaster?label=release)](https://github.com/ToeiRei/Keymaster/releases)
[![Go](https://img.shields.io/badge/go-1.27.4-blue.svg)](https://golang.org)
[![PkgGoDev](https://pkg.go.dev/badge/github.com/toeirei/keymaster)](https://pkg.go.dev/github.com/toeirei/keymaster)
[![License](https://img.shields.io/github/license/ToeiRei/Keymaster)](LICENSE)

A lightweight, agentless SSH key manager that just does the job.

## What is Keymaster?

Keymaster centralizes control of your `authorized_keys` files. Fed up with
complex configuration management tools or manually scattering keys across your
fleet? Keymaster is for you. It uses a simple SQLite database as the source of
truth and a single "system key" per managed account to rewrite and
version-control access. No agents to install on remote hosts, no complex server
setup.

## Core Features

- **Modern Interactive TUI:** A beautiful and responsive terminal UI built with
    `lipgloss` that makes key management intuitive and efficient.
- **Agentless Deployment:** Uses standard SSH/SFTP to connect to hosts and manage
    `authorized_keys` files. No remote agents required.
- **Automatic System Key Hardening:** Enforces the principle of least privilege by
    automatically applying strict, SFTP-only restrictions to its own system key
    on every deployment. This is a critical, zero-config security feature.
- **Database Portability:** Easily `backup` your entire database to a compressed
    JSON file, `restore` it for disaster recovery, or `migrate` seamlessly from
    SQLite to PostgreSQL/MySQL.
- **Robust Operations:**
  - **Safe Key Rotation:** `rotate-key` installs and tests the new key before
      the old one is dropped, so a failed rotation keeps the host reachable.
  - **Fleet-Wide Actions:** Deploy key updates or `audit` your entire fleet for
      configuration drift with a single command.
  - **Guided Onboarding:** Adding a host verifies its host key, lets you keep
      the keys already on it and never stores the login credential you used.
- **Scriptable CLI:** All core features are available as command-line arguments,
    making Keymaster perfect for automation.
- **Flexible Backend:** Start with the default zero-config SQLite database, and
    migrate to PostgreSQL or MySQL as your needs grow.
- **Multi-Language Support:** The TUI is fully internationalized. We are actively
    looking for translators! You can see the current status and contribute here:

[![Translation status](https://weblate.stargazer.at/widget/keymaster/multi-auto.svg)](https://weblate.stargazer.at/engage/keymaster/)

## The Interface

Keymaster features a modern, intuitive Terminal User Interface (TUI) that makes managing your keys a pleasure. The dashboard gives you a complete overview of your fleet's security posture at a glance.

```text
   🔑 Keymaster

An agentless SSH key manager that just does the job.
╭──────────────────────────────╮  ╭────────────────────────────────────────────────────────────────────────╮
│                              │  │                                                                        │
│  Navigation                  │  │  System Status                                                         │
│                              │  │                                                                        │
│  ▸ Manage Accounts           │  │  Managed Accounts: 22 (22 active)                                      │
│    Manage Public Keys        │  │       Public Keys: 8 (4 global)                                        │
│    Assign Keys to Accounts   │  │        System Key: Active (Serial #3)                                  │
│    Rotate System Keys        │  │                                                                        │
│    Deploy to Fleet           │  │                                                                        │
│    View Audit Log            │  │  Deployment Status                                                     │
│    Audit Hosts               │  │                                                                        │
│    View Accounts by Tag      │  │  Hosts using current key: 21                                           │
│    Language                  │  │  Hosts using past key(s): 1                                            │
│                              │  │                                                                        │
│                              │  │                                                                        │
│                              │  │  Security Posture                                                      │
│                              │  │                                                                        │
│                              │  │  Key-Type Spread: ecdsa-sha2-nistp256: 2, ssh-ed25519: 4, ssh-rsa: 2   │
│                              │  │                                                                        │
│                              │  │                                                                        │
│                              │  │  Recent Activity                                                       │
│                              │  │                                                                        │
│                              │  │  09-30T17:35 ROTATE_SYSTEM_KEY new_serial: 3                           │
│                              │  │  09-30T00:51 TRUST_HOST hostname: 192.168.10.136                       │
│                              │  │  09-30T00:51 ADD_ACCOUNT account: root@192.168.10.136                  │
│                              │  │  09-30T00:49 TRUST_HOST hostname: 192.168.10.136                       │
│                              │  │  09-30T00:49 TRUST_HOST hostname: 192.168.10.136                       │
│                              │  │                                                                        │
╰──────────────────────────────╯  ╰────────────────────────────────────────────────────────────────────────╯
 j/k up/down: navigate   enter: select   q: quit   L: language                         
```

## Getting Started

1. **Installation:**

```sh
go install github.com/toeirei/keymaster@latest
```

2. **Initialize the Database:**
    Run Keymaster for the first time. It will automatically create `keymaster.db`
    and a default `keymaster.yaml` in the standard user configuration directory.
    - **Linux:** `~/.config/keymaster/`
    - **Windows:** `C:\Users\<user>\AppData\Roaming\keymaster\`
    - **macOS:** `~/Library/Application Support/keymaster/`

    For backward compatibility, it will also read an existing `.keymaster.yaml` from the current directory.

```sh
keymaster
```

3. **Add Your First Host:**
    - In the TUI, go to **"Accounts"** and add an account: user, host, port and
      an optional description.
    - Choose how Keymaster logs in this one time: your **SSH agent**, a
      **password** or a **private key** (both used once, never stored), or
      **add a key to the host yourself** (Keymaster shows the line to append to
      `authorized_keys`).
    - Confirm the host key fingerprint and pick which of the keys already on
      the host Keymaster should import and keep.
    - Keymaster then generates a key for this account, installs it with
      SFTP-only restrictions and writes the final `authorized_keys` file.

That's it! The host is now fully managed by Keymaster.

When upgrading an older database, account labels become descriptions. Labels
already discarded by an earlier upgrade cannot be recovered. Legacy account
tags are discarded during the upgrade.

## Usage

### Transfer an account

On the source instance, select the account in the TUI and press **t**, or run
`keymaster transfer create user@host --out transfer.key`. The TUI can display,
copy with **c**, or save the temporary private key. The source account is
deactivated but its existing key remains available until takeover.

On the receiving instance, add the account using **Private key (used once,
never stored)**, entering the host, user and port and supplying the temporary
private key. Review the existing-key selection and any warnings before
confirming. Successful onboarding replaces both the transfer key and the
source instance's key with the receiving instance's own key. Lines that the
onboarding screen reports as skipped are removed if you proceed.

The temporary key grants access to the host. Share it securely and delete saved
copies after use; a copied key remains in the clipboard until replaced. If
takeover fails, investigate before retrying or reactivating the source. A
database failure after the receiving instance changes the host can leave
neither instance able to connect; retain independent recovery access.

- **Interactive TUI (Default):**

```sh
keymaster
```

- **Deploy pending changes:**

```sh
# Deploy to every active account with pending changes
keymaster deploy

# Deploy to one account (id, host or user@host)
keymaster deploy user@host
```

- **Audit the fleet for drift (full file comparison):**

```sh
keymaster audit
```

- **Show what an account would receive:**

```sh
keymaster show-keys user@host
```

- **Rotate the key Keymaster uses for an account:**

```sh
keymaster rotate-key user@host

# Rotate every active account; failures do not stop the others
keymaster rotate-key --all
```

- **Import keys from a file:**

```sh
keymaster import /path/to/authorized_keys
```

- **Export SSH config:**

```bash
keymaster export-ssh-client-config ~/.ssh/config
```

- **Database Management:**

```sh
# Create a compressed backup
keymaster backup

# Restore from a backup (non-destructive by default)
keymaster restore ./keymaster-backup.json.zst

# Wipe the database and restore the backup exactly
keymaster restore ./keymaster-backup.json.zst --full

# Migrate from SQLite to PostgreSQL
keymaster migrate --type postgres --dsn "host=localhost user=keymaster dbname=keymaster"

# Run VACUUM/OPTIMIZE on the configured database
keymaster db-maintain
```

- **Decommission an account:**

```sh
# Remove Keymaster's key and header from the host (other keys stay), then
# delete the account
keymaster decommission user@hostname

# Delete the account even if the host cannot be cleaned up
keymaster decommission user@hostname --force

# Skip the confirmation prompt
keymaster decommission user@hostname --yes
```

### Verbose logging

Keymaster provides a persistent `-v` / `--verbose` flag for startup and
configuration diagnostics. Examples:

```sh
keymaster -v deploy
keymaster --verbose audit
```

### A Note on Security & The System Key

Keymaster is designed for simplicity, and part of that design involves storing its own "system" private key in the database. This is what allows Keymaster to be truly agentless—it can connect to your hosts from any machine that has access to the database, without needing a separate `~/.ssh` directory or SSH agent setup.

Here's how it works and what it means for security:

- **What is stored?** The database stores the *private* key Keymaster uses for
    each managed account and the *public* keys of all your users. User private keys
    are **never** seen, stored, or handled by Keymaster.
- **What is deployed?** When you deploy, Keymaster only pushes *public* keys to
    the `authorized_keys` file on remote hosts.
- **What's the risk?** The primary security consideration is the database file
    itself. If an attacker gains read access to your `keymaster.db` (or the
    equivalent in Postgres/MySQL), they will have the private key that grants
    access to all managed accounts.

**Treat your `keymaster.db` file as you would any sensitive secret, like a private key itself.** Ensure it has strict file permissions (e.g., `0600`) and is stored in a secure location. This trade-off—storing Keymaster's own private keys for the sake of simplicity—is central to the Keymaster model.

For details on reporting security vulnerabilities, please see our Security Policy.

### Automatic System Key Hardening

To minimize risk, Keymaster automatically applies strict restrictions to its system key upon every deployment. This prevents the key from being used for interactive shell access or other unintended purposes, even if the private key is compromised. This is not something you need to configure; Keymaster handles it for you to enforce the principle of least privilege.

When deployed, the Keymaster system key in the remote `authorized_keys` file will look like this,
below a header that records the serial, the key fingerprint and a hash of the user keys that
follow, plus a one-line shell command to check that hash on the host:

```text
# Keymaster Managed Keys (Serial: 1)
# Managed Key Fingerprint: SHA256:...
# Payload Hash: sha256:...
# Verify: h=$(sed '1,/^$/d' ~/.ssh/authorized_keys | ...) ...
command="internal-sftp",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAA... do not remove
```

**What these options do:**

- command="internal-sftp": The most critical restriction. It forces the key to only be used for SFTP sessions and prevents shell command execution.
- no-port-forwarding, no-x11-forwarding, no-agent-forwarding: Disables various forms of SSH tunneling to prevent the key from being used to pivot.
- no-pty: Prevents the allocation of a pseudo-terminal, reinforcing that no interactive session is possible.

## Philosophy

This tool was born out of frustration. Existing solutions for SSH key management often felt like using a sledgehammer to crack a nut—requiring complex configuration, server daemons, and constant management. This is especially true for smaller teams or homelabs where simplicity is paramount.

Keymaster is different. It's built on a simple premise:

> A tool should do the job without making you manage the tool itself.

It's designed for sysadmins and developers who want a straightforward, reliable way to control SSH access without the overhead. It's powerful enough for a fleet but simple enough for a home lab.

## Contributing

Keymaster is an open-source project, and contributions are always welcome! Whether it's reporting a bug, submitting a feature request, or writing code, we appreciate your help.

We are particularly looking for help with **translations**. If you speak a language other than English, you can easily contribute through our [Weblate project](https://weblate.stargazer.at/engage/keymaster/).

Please read our [**Contributing Guidelines**](CONTRIBUTING.md) for details on our code conventions and the development process. All contributors are expected to follow our [**Code of Conduct**](CODE_OF_CONDUCT.md).

---

## License

This project is licensed under the MIT License - see the `LICENSE` file for details. For a detailed list of third-party dependencies and their license texts, please see the `NOTICE.md` file.

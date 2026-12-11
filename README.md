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
fleet? Keymaster is for you. It uses a SQLite database as the source of truth
and an SSH "system key" for each managed account to maintain access. No agents
to install on remote hosts, no complex server setup.

## Core Features

- **Modern Interactive TUI:** A beautiful and responsive terminal UI built with
    `lipgloss` that makes key management intuitive and efficient.
- **Agentless Deployment:** Uses standard SSH/SFTP to connect to hosts and manage
    `authorized_keys` files. No remote agents required.
- **Automatic System Key Hardening:** Enforces the principle of least privilege by
    automatically applying strict, SFTP-only restrictions to its own system key
    on every deployment. This is a critical, zero-config security feature.
- **Database Portability:** `backup` accounts, keys and assignments to compressed
    JSON, `restore` them, or `migrate` them from SQLite to PostgreSQL/MySQL.
    The audit log is not included.
- **Robust Operations:**
  - **Key Rotation:** `rotate-key` installs and tests a new per-account key
      before removing the old one.
  - **Fleet-Wide Actions:** Deploy key updates or `audit` your entire fleet for
      configuration drift with a single command.
  - **Guided Onboarding:** Adding a host verifies its host key, lets you keep
      the keys already on it and never stores the login credential you used.
- **Scriptable CLI:** Manage keys and accounts, deploy, audit, and run
    maintenance commands from scripts.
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
───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Dashboard          System Status
 Public Keys
 Accounts           Managed Accounts: 19/19 (active/total)
 Audit Log          Public Keys:      10 (4 global)
 Deploy
 Settings           Deployment Status

                    Current: 19
                    Dirty:    0

                    Security Posture

                    Key-Type Spread: ecdsa-sha2-nistp256: 1, ssh-ed25519: 6, ssh-rsa: 3

                    Recent Activity

                     Time             Action                         Details
                     Dec 04 00:53     Verify Account                 account="Proxmox VE (current)" result=success keyCount=6 connection=root…
                     Dec 04 00:53     Verify Account                 account="TrueNAS (current)" result=success keyCount=6 connection=root@19…
                     Dec 04 00:53     Verify Account                 account="OpenClaw (current)" result=success keyCount=5 connection=root@1…
                     Dec 04 00:53     Verify Account                 account="Octoprint (current)" result=success keyCount=6 connection=root@…
                     Dec 04 00:53     Verify Account                 account="Docker (SuSE MicroOS) (current)" result=success keyCount=5 conn…
                     Dec 04 00:53     Verify Account                 account="OpenClaw Agent (current)" result=success keyCount=5 connection=…
                     Dec 04 00:53     Verify Account                 account="Webserver (current)" result=success keyCount=4 connection=root@…
                     Dec 04 00:53     Verify Account                 account="Terminalserver (Gentoo) (current)" result=success keyCount=4 co…
                     Dec 04 00:53     Verify Account                 account="Kerio (current)" result=success keyCount=5 connection=root@10.0…
                     Dec 04 00:53     Verify Account                 account="PostgreSQL (current)" result=success keyCount=5 connection=root…
                     Dec 04 00:53     Verify Account                 account="Redis (current)" result=success keyCount=5 connection=root@10.0…
───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
↑/k up • ↓/j down • →/enter open • ←/esc back • q quit • ? help
```

In **Audit Log**, select an entry and press Enter to inspect its complete
recorded details. Scroll with the arrow keys or `j`/`k`, and close with Esc.

## Getting Started

1. **Installation:**

```sh
go install github.com/toeirei/keymaster@latest
```

2. **Initialize the Database:**
    Run Keymaster for the first time. By default it creates `keymaster.db` in
    the **current working directory** and a `keymaster.yaml` in the user
    configuration directory:
    - **Linux:** `~/.config/keymaster/`
    - **Windows:** `C:\Users\<user>\AppData\Roaming\keymaster\`
    - **macOS:** `~/Library/Application Support/keymaster/`

    If `XDG_CONFIG_HOME` is set, the config is placed under
    `$XDG_CONFIG_HOME/keymaster/` instead. Configure `database.dsn` to use a
    different database location; the default `./keymaster.db` is relative to
    the working directory each time Keymaster runs. For backward compatibility,
    Keymaster also merges an existing `.keymaster.yaml` in that directory.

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
      SFTP-only restrictions and verifies it can connect.

    Review any skipped lines before confirming: onboarding rewrites
    `authorized_keys`, so unselected keys and skipped lines are removed. Keep
    independent recovery access in case onboarding or rollback fails.

That's it! The host is now fully managed by Keymaster.

When upgrading an older database, account labels become descriptions. Labels
already discarded by an earlier upgrade cannot be recovered. Legacy account
tags are discarded during the upgrade. Accounts migrated from a legacy shared
system key can still share that key; rotate each account to give it a new,
independent key.

## Usage

### Transfer an account

On the source instance, select the account in the TUI and press **t**, or run
`keymaster transfer create user@host --out transfer.key`. The TUI can display,
copy with **c**, or save the temporary private key. The source account is
deactivated but its existing key remains available until takeover.
The transfer key expires after 24 hours by default; the CLI's `--ttl` can set
another duration up to 720 hours. The target SSH server must support the
`expiry-time` authorized-keys option.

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

- **Show an account's active public keys:**

```sh
keymaster show-keys user@host
```

This lists linked and global user keys, not the system key, header, or
connector-specific options.

- **Rotate the key Keymaster uses for an account:**

```sh
keymaster rotate-key user@host

# Rotate every active account; failures do not stop the others
keymaster rotate-key --all
```

If the final cleanup fails, both old and new keys may remain authorized; retry
deployment after investigating. Keep independent recovery access in case a
rotation or its rollback fails.

- **Import keys from a file:**

```sh
keymaster import /path/to/authorized_keys
```

Imported keys are not assigned automatically. The importer does not preserve
`authorized_keys` options; do not rely on restrictions in the source file
being retained when those keys are deployed.

- **Export SSH config:**

```sh
# Writes a new generated file; do not overwrite an existing SSH config
keymaster export-ssh-client-config ./keymaster-ssh-config
```

The output file is overwritten if it already exists. Omit the filename to print
the generated config to stdout.

- **Database Management:**

```sh
# Create a compressed backup at the path used below
keymaster backup ./keymaster-backup.json.zst

# Restore from a backup (non-destructive by default)
keymaster restore ./keymaster-backup.json.zst

# Replace existing accounts, public keys and assignments from the backup
keymaster restore ./keymaster-backup.json.zst --full

# Migrate from SQLite to PostgreSQL
keymaster migrate --type postgres --dsn "host=localhost user=keymaster dbname=keymaster"

# Run VACUUM/OPTIMIZE on the configured database
keymaster db-maintain
```

Backups contain connector secrets, including system private keys, but **not**
the audit log. Protect them like the database. An existing backup output file
is overwritten; without an output path the name is
`keymaster-backup-YYYY-MM-DD.json.zst`.

`restore --full` replaces accounts, public keys and assignments after
confirmation; it does not restore the audit log. Migration also excludes the
audit log and replaces those records in the target database. Use a separate
target, then update `database.type` and `database.dsn` in your configuration.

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

Keymaster stores the SSH connector's private key for each account in the
database, allowing it to connect without a separate `~/.ssh` directory or SSH
agent. Newly onboarded SSH accounts receive their own generated Ed25519 key;
legacy accounts may still share a migrated key until rotated.

Here's how it works and what it means for security:

- **What is stored?** Account connector secrets are stored as plaintext in the
    database; generated Keymaster private keys are unencrypted. Imported
    user access keys are public keys. A password or private key supplied for
    guided onboarding is used temporarily and is not stored as the account's
    connector secret.
- **What is deployed?** When you deploy, Keymaster only pushes *public* keys to
    the `authorized_keys` file on remote hosts.
- **What's the risk?** Anyone who can read the database or a backup can obtain
    the stored connector secrets. A stolen system key grants SFTP access as
    its account and may allow changes to that account's `authorized_keys`.

**Treat the database, SQLite sidecar files, backups, and database credentials as
secrets.** Restrict access and file permissions (e.g., `0600` where supported)
and store them securely. The configuration can also contain database credentials.

For details on reporting security vulnerabilities, please see our Security Policy.

### Automatic System Key Hardening

For SSH accounts, Keymaster adds restrictions to its system public key on
deployment. On a server that honors these options, the key directly permits SFTP
only, not an interactive shell or forwarding. **This is not a filesystem
sandbox:** SFTP can access files allowed by the remote account's permissions,
including potentially `authorized_keys`. A compromised system key is still
dangerous.

When deployed, the Keymaster system key in the remote `authorized_keys` file will look like this,
below a header that records the serial, the key fingerprint and a hash of the
user-key payload, plus a one-line shell command to check that hash on the host.
The example is schematic; the actual header contains the full command and key:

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

The payload hash is a local consistency check, not a signature: someone able
to change the file can also change the recorded hash. `keymaster audit` compares
the remote file with the configuration rendered from the database, normalizing
line endings and trailing whitespace.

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

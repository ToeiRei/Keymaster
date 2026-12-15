# **Changelog**

_All notable changes to Keymaster are documented here. This project follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) and adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html)._

---

## [unreleased]

### Upgrading

- **Stop all older instances first.** Only one Keymaster instance can use a
  database at a time, and earlier versions ignore that lock. The database user
  needs the right to create the lock table.
- **Backups from 2.0.x cannot be restored.** Create a new backup after
  upgrading.
- Links and global keys become rules on first start, with the same expiry and
  without changing any host (see Changed).
- MySQL: times written by earlier versions stay shifted by the local time zone
  offset.
- **Hosts Keymaster only reached through your SSH agent now fail to deploy.**
  Deploys check that Keymaster's own key logs in, and put the old file back if
  it does not. Hosts whose sshd ignores `~/.ssh/authorized_keys`
  (`AuthorizedKeysFile` elsewhere, `AuthorizedKeysCommand`) never let that key
  in, so their deploys now fail where they used to report success.

### Added

- **Tags** for keys and accounts (`mine`, `nitrokey`, `os:debian`,
  `site:berlin`), each with an optional color and description. Lists show
  them as colored chips, can be filtered by them and grouped by tag or by the
  part before `:`.
- **Rules** give keys to accounts: one key, all keys with a tag or every
  key, to one account, all accounts with a tag, or every account, optionally
  until a date. They follow your tags: tag a new host `os:debian` and the
  next deploy puts the ansible key on it. **Effective keys** on an account
  (`account show` on the CLI) shows which keys reach it and why.
- Deploy and audit can target tags, also from cron:
  `keymaster audit --tag os:debian`. The TUI's deploy and verify pages have
  a tags field.
- Tag fields suggest the tags you already have and warn before you create
  a look-alike (`web-server` next to `webserver`). The **Tags** page shows
  look-alike tags and merges them into one in a single step.
- **Change tags** in the TUI's action menu of keys and accounts adds and
  removes tags on all checked ones at once, in one transaction.
- **Show public keys** from the key list's action menu: the authorized_keys
  lines of the checked keys, wrapped and scrollable, ready to copy. The edit
  form shows the key too.
- **One user on several ports of a host**, such as the system sshd and a
  Gitea sshd next to it: accounts are unique by user, host and port. The CLI
  takes `user@host:port` where `user@host` is ambiguous, and
  `export-ssh-client-config` gives the extra ports their own alias.
- **Choose the system key type:** `rotate-key --type ed25519|ecdsa-p384|ecdsa-p256|rsa|mldsa44-ed25519`.
  `ecdsa-p256` and 3072-bit `rsa` are for older and embedded SSH servers; an
  RSA system key now stays RSA when it is rotated. On a type change, Keymaster
  first checks the host's `server-sig-algs`. If the host sends no list,
  Keymaster asks, and without a terminal it stops. If the host refuses the key,
  the previous `authorized_keys` is restored. `mldsa44-ed25519` needs OpenSSH
  10.6 or later.
- **Hosts without OpenSSH** (Dropbear, TinySSH, wolfSSH, ...): each SSH
  account has a setting for how Keymaster's key is restricted on the host:
  `sftp` (the default, OpenSSH only), `sftp-server` with the path of an
  external sftp-server (Dropbear), `restricted` or `plain`. Keymaster's own
  lines are recognised in every form, so changing the setting, rotating and
  decommissioning keep working.
- Onboarding gives a new account a key type the host names in its
  `server-sig-algs` list, so hosts that refuse Ed25519 can be onboarded.
  Post-quantum keys are only picked when the host names them.
- **What runs on the host:** the account's edit page and `account show` list
  the SSH server, the key type it accepted and its `server-sig-algs` as of the
  last login, and suggest the key restriction known to work on that server.
  Account lists mark hosts that do not run OpenSSH (`SERVER` column on the
  CLI).
- **Analytics:** a new page with tiles for what needs attention, the SSH
  server software and versions your hosts run, the types of Keymaster's own
  keys, your key algorithms and key expiry, each row explained. Opening a
  row lists its accounts or keys; accounts can be deployed to or get a new
  system key right there. `keymaster account servers` lists the servers.
- **Attention:** Keymaster now counts failed contacts per host and points
  out hosts that keep failing or were not reached for 30 days, unfinished key
  rotations, weak key lines, logins that did not use Keymaster's key and
  servers it supports only on a best effort basis.
  `keymaster account health` lists them for scripts.
- **New dashboard:** tiles for attention, deployment, accounts and keys, and
  SSH servers, with recent activity below. It fits terminals down to 80x24 by
  leaving out the least important parts.
- **Test a host** with temporary keys (`keymaster probe <account>`, or
  **Test host** in the account menu): finds out which key types the host
  accepts and the strongest restriction of Keymaster's key that works there,
  then puts `authorized_keys` back as it was. It asks first and names how many
  logins may fail, since fail2ban and similar tools count them. Onboarding
  offers the same test before the account is added, and uses its result.
- Onboarding restricts Keymaster's key as the server allows: `sftp-server`
  on Dropbear, `plain` on TinySSH and wolfSSH, `sftp` elsewhere. The review
  page shows the key type and restriction before you finish, and warns when
  the key gets more than SFTP.
- **Action menu** for accounts and public keys: `m` opens a numbered list
  of what fits the selection; a digit picks an entry. Several accounts can be
  checked to deploy, verify, activate or deactivate them together, or to
  rotate their system key (with a choice of the new key type). Transfer moved
  from `t` into this menu. The accounts that public keys reach can be deployed
  or verified.
- Deleting several accounts at once removes Keymaster from each host; for
  hosts that could not be cleaned up you can delete the accounts anyway.
- Backups can include the audit log (`backup --audit`), limited to the last
  days (`--audit-days`) or the newest entries (`--audit-max`) to keep the file
  small. `migrate` copies the audit log too; a restore brings back the
  audit log of the backup.
- **Log file:** Keymaster now keeps a log of what it did, to help when
  something goes wrong. It starts a new file every day and deletes old ones
  after a week; where it goes and how long it is kept can be changed in
  `keymaster.yaml`. A problem with the log never stops Keymaster from working.
  Use `-v` (up to `-vvv`) to see more on the terminal.
- `key add` and `import` warn about certificates and RSA keys under 2048 bits.
  The key is still stored.
- The TUI header shows the version: the release tag, or the short commit
  for other builds (with `*` if the working tree was modified).
- The TUI's help menu links to the documentation and the FAQ, and drafts a
  feature request next to the bug report. Links open in your browser, or you
  can copy them or scan them as a QR code.
- **Database** page in the TUI: back up to a file, restore from one, or
  migrate into another database, with or without the audit log.

### Changed

- **Links are rules now.** Upgrading turns each link into a rule for its key
  and account, with the same expiry, without changing any host.
  `account assign-key` and `unassign-key` still work but are deprecated: use
  `rule add --key … --account …` and `rule delete`. The key and account forms
  edit tags; give keys to accounts on the **Rules** page, which picks keys and
  accounts from a grouped, searchable list with descriptions and how many keys
  or accounts each tag has. The lists count the rules naming each key or
  account.
- **Global keys are now rules for all accounts.** Upgrading converts them
  without changing any host. "Global" is called "all accounts" now:
  `key add --all-accounts`, `key list --all-accounts yes|no` and an
  ALL_ACCOUNTS column in `key list` and `account show`. `--global`,
  `key enable-global` and `disable-global` still work but are deprecated.
- Key counts and `account show` now include keys that reach an account
  through rules, and no longer count keys whose own expiry has passed.
- A second instance on the same database fails at startup. A crashed
  instance's lock expires after 60 seconds by the database clock. An instance
  that loses its lock stops using the database.
- Keymaster refuses a database that has migrations it does not know. Backup
  and restore require the live database's migrations to match, and restore
  rejects backups whose schema this version does not know.
- **Restore always replaces** the keys, accounts, tags and rules with the
  backup, after confirmation (`--yes` skips it; without it, a declined or
  unanswered question fails the command). Adding only what is missing is
  gone, and so is `restore --full`: drop the flag from scripts. A backup
  whose tags or rules name keys or accounts it does not contain is refused
  and changes nothing.
- **New TUI:** `keymaster` opens a redesigned interface: a menu beside the
  current page, a dashboard with recent activity, searchable and filterable
  lists, forms that ask before discarding changes, mouse support, and
  selectable color themes.
- Forms no longer look disabled while waiting for input: fields keep their
  normal colors when not focused, and only disabled fields are dimmed.
- Deploy and verify show progress in a scrolling list, grouped into accounts
  that had pending changes and accounts that were up to date. `enter` on a
  failed account shows the full error.
- TUI table columns size to their content: short values such as ports,
  dates and counts take only the room they need, long text gets the rest,
  and on narrow terminals the text columns share the width instead of
  pushing others off screen. Searching no longer changes column widths.
  Hosts are never cut, and count columns have short titles.
- The audit log and the dashboard's recent activity show each entry's
  details as a short readable line (`Web server · root@192.0.2.1:22 ·
  success · keys 6`) instead of `key=value` pairs; the entry popup still
  has them all.
- The audit entry popup lays its details out as aligned tables under the
  headings Subject, Outcome and Details instead of one long line.
- `-v` can be repeated (`-vv`, `-vvv`) to see more on the terminal. It no
  longer takes a value: write `-v` instead of `--verbose=true`.
- `keymaster debug` hides the database connection string and other secrets,
  so its output can go into a bug report as it is.
- **Performance:** key and account lists load their counts in far fewer
  queries, and finding accounts with pending changes takes fewer queries.

### Fixed

- A deploy can no longer lock Keymaster out of a host. When it changes how
  Keymaster logs in (the first deploy of an account, or a login through your
  SSH agent), Keymaster logs in again with its own key afterwards. If that
  fails, the previous `authorized_keys` is put back and the deploy is reported
  as failed. If the host stops answering in between, the error says so and
  the next deploy checks again.
- An account's port must be between 1 and 65535. The CLI accepted
  `--port 0`, which connected on 22; the upgrade and restoring an older
  backup turn such ports into 22.
- The dashboard and account lists no longer fail with "no secret is stored
  for this account" when one account has no key to reach its host, for
  example after upgrading a database that never had a system key. Actions
  that reach that host fail until you save a key for it.
- `rotate-key` keeps the type of the old key instead of always switching to
  Ed25519. RSA keys still become Ed25519.
- Public keys are decoded: invalid key data is rejected, FIDO keys (`sk-…`) are
  accepted, and DSA keys are rejected.
- MySQL: expiry and audit times are stored in UTC.
- A backup taken while keys or accounts change is consistent. Before, it
  could refer to a key or account it did not contain, and restoring it then
  failed.
- Ctrl+C, SIGTERM, or a closed terminal waits up to 10 seconds for open
  transactions and releases the lock. A second Ctrl+C quits at once.
- A command that fails now shows just the error, without the full help text.
  The help text still appears for a mistyped flag or argument, or a missing
  required one.
## [2.0.1] - 2026-12-12

### Added - 2.0.1

- Public keys can have an optional description, editable in the TUI and CLI.
  Different keys may share the same SSH comment.
- **In-app issue reporting:** draft bug reports and feature requests on GitHub
  with the Keymaster version, OS/architecture, and database type prefilled.
  If a browser cannot be opened, the TUI provides a link to copy.

### Fixed - 2.0.1

- Deploy and verify no longer stall when the fleet exceeds the worker limit;
  the Cancel button stays visible for long account lists. Cancelling stops
  queued work and prevents later SSH deployment steps.

## [2.0.0] - 2026-12-11

Keymaster 2.0 is a rewrite with a shared client and Bun ORM-backed database
layer, a new TUI, and a streamlined CLI.

### Upgrading

- **Back up your database before upgrading.** Existing databases are migrated
  on first start. Account labels become descriptions; legacy tags are removed.
- **Old backups cannot be restored by 2.0.** New backups contain accounts,
  public keys, and assignments, but not the audit log.
- `deploy` without an account now targets only active accounts with pending
  changes. `decommission` and `account delete` remove Keymaster's access from
  the host before deleting the account; `--force` deletes it even if cleanup
  fails.
- Removed `trust-host`, `audit-compare`, `transfer accept`, and the
  `decommission` flags `--keep-file`, `--tag`, and `--skip-remote`.
- MySQL 8.0.13+ or MariaDB 10.5.2+ is required.
- The Go module path is now `github.com/toeirei/keymaster/v2`. Install with
  `go install github.com/toeirei/keymaster/v2@latest` or use the release binaries.

### Highlights

- **Guided onboarding:** verify the host key and choose which existing keys to
  keep. Onboarding rewrites `authorized_keys`; unselected keys are removed.
- **Safer key management:** rotate account keys after verifying the replacement,
  or transfer an account using a temporary key. Migrated accounts that shared a
  system key continue to share it until rotated.
- **Clearer activity:** inspect audit entries and filter routine checks from the
  audit log and dashboard.
- **More useful CLI:** review keys with `show-keys`, and use database flags
  consistently across commands.

---

## **[1.5.1] – 2025‑12‑30**

A patch release focused on stability, diagnostics, and small workflow improvements.

### Added — 1.5.1

- **`debug` command** to inspect runtime configuration, flags, and environment.

### Changed — 1.5.1

- Improved configuration loading and default config generation.
- CI now enforces formatting and vetting checks.

### Fixed — 1.5.1

- Clearer error messages for broken configs.
- Test fixes for SSH key parsing.
- `.gitignore` cleanup to avoid hiding the main binary in development.

---

## **[1.5.0] – 2025‑11‑20**

A major update to the data layer and build pipeline.

### Added — 1.5.0

- **Build metadata** (commit SHA and build date) embedded in the binary.
- **`version` command** to display build information.
- **Comprehensive database tests** for the new Bun‑based data layer.
- **Automated CI/CD pipeline** for testing and building.

### Changed — 1.5.0

- **Database layer migrated to Bun**, improving consistency and type safety.
- Updated cryptography and other dependencies.

### Fixed — 1.5.0

- Duplicate CLI flag definitions.
- GitHub Actions permission issues.

---

## **[1.4.3] – 2025‑10‑14**

Focused on encrypted key handling and TUI workflow improvements.

### Added — 1.4.3

- **Interactive passphrase prompts** for encrypted system keys.
- **Tag autocompletion** in the account editor.

### Changed — 1.4.3

- Improved SSH authentication fallback behavior.

### Fixed — 1.4.3

- Account editing issues.
- Several TUI navigation and state bugs.
- Incorrect status messages after deployments.

---

## **[1.4.0] – 2025‑10‑01**

A major feature release introducing database portability, a more resilient bootstrap process, and dashboard enhancements.

### Added — 1.4.0

- **Backup, restore, and migrate commands** for full database portability.
- **Resilient bootstrap workflow** with temporary key cleanup and crash recovery.
- **Automatic cleanup of expired bootstrap sessions**.
- **Decommission command** to safely remove accounts.
- **Dashboard improvements** showing deployment status and key type breakdowns.

### Changed — 1.4.0

- Configuration files now follow platform‑specific standards.
- More robust host parsing.
- Completed German translations.

### Fixed — 1.4.0

- Config loading issues.
- TUI window size persistence.

### Security — 1.4.0

- Hardened bootstrap cleanup to prevent key replacement on untrusted hosts.

---

## **[1.3.5] – 2025‑09‑28**

### Added — 1.3.5

- Clipboard copy functionality for public keys and deployment views.

### Fixed — 1.3.5

- Critical SQLite race condition during concurrent deployments.
- Migration format issues.
- Layout issues with long lists.

---

## **[1.3.4] – 2025‑09‑26**

### Added — 1.3.4

- Completed German translations for all CLI and TUI views.

### Changed — 1.3.4

- Database migrations reorganized for reliability.
- CLI initialization improved for consistency.

### Fixed — 1.3.4

- Internationalization formatting issues.

---

## **[1.3.3] – 2025‑09‑24**

### Changed — 1.3.3

- Consolidated key generation logic.
- Enabled WAL mode for SQLite to improve concurrency.

### Fixed — 1.3.3

- More reliable duplicate‑key detection during import.

---

## **[1.3.2] – 2025‑09‑24**

### Changed — 1.3.2

- More stable language switching logic.

### Fixed — 1.3.2

- SSH agent fallback issues.
- TUI navigation in filtered views.

---

## **[1.3.1] – 2025‑09‑24**

### Added — 1.3.1

- Standard open‑source governance files.
- Additional code documentation.

### Fixed — 1.3.1

- Key assignment parameter bug.

---

## **[1.3.0] – 2025‑09‑23**

A major UI and UX overhaul.

### Added — 1.3.0

- Full TUI redesign with modern components.
- Dashboard view.
- Live filtering across all major lists.
- Tag autocompletion.

### Changed — 1.3.0

- Polished UI across all views.
- Streamlined workflows for key rotation and account editing.
- Improved confirmation dialogs.

### Fixed — 1.3.0

- Numerous layout issues.
- State synchronization bugs.
- Navigation inconsistencies.

---

## **[1.2.1] – 2025‑09‑23**

### Changed — 1.2.1

- Audit command now performs full content comparison.
- Import command provides clearer feedback.

### Fixed — 1.2.1

- GoReleaser workflow issues.
- Config discovery messaging.
- CLI parsing improvements.
- SFTP deployment compatibility.
- Build failures.
- `authorized_keys` formatting consistency.

### Security — 1.2.1

- Automatic hardening of system keys during deployment.

---

## **[1.2.0] – 2024‑09‑23**

A complete TUI overhaul and major usability improvements.

### Added — 1.2.0

- Modern TUI built with lipgloss.
- Dashboard view.
- Live filtering.
- Tag autocompletion.

### Changed — 1.2.0

- Modernized UI components.
- Streamlined workflows.
- Improved modals and audit log view.

### Fixed — 1.2.0

- Numerous layout and state issues.

---

## **[1.1.0] – 2025‑09‑22**

### Added — 1.1.0

- Tagging system.
- View by tag.
- Deploy to tag.
- Global public keys.
- Remote key import.
- Account labels.
- Key usage reports.
- Configuration file support.
- Experimental PostgreSQL/MySQL support.
- SSH agent integration.

### Changed — 1.1.0

- Automatic host trust on account creation.
- Improved SSH deployment resilience.

---

## **[1.0.0] – 2025‑09‑21**

Initial public release.

### Added — 1.0.0

- Account and key management.
- SQLite backend.
- System key rotation.
- Single‑host and fleet deployments.
- Host trust workflow.
- Drift detection.
- CLI and TUI interfaces.
- Audit logging.
- Account activation toggles.
- Weak key warnings.

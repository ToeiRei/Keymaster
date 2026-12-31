# **Changelog**

_All notable changes to Keymaster are documented here. This project follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) and adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html)._

---

## [Unreleased]

### Added - Unreleased

- **Graphical interface**: `keymaster --graphical` (or `-g`) opens Keymaster
  in a window, with the same pages as the TUI: dashboard, keys, accounts,
  analytics, tags and rules, verify and deploy, audit log, database, settings
  and help. On Windows, double-click `keymaster.exe`. On Linux,
  `contrib/keymaster.desktop` adds it to your application menu. With several
  profiles and none picked, it asks for one in its own window. The GUI has
  its own theme setting (`gui_theme`), which follows your desktop's light or
  dark mode by default. See
  [Graphical interface](DOCUMENTATION.md#graphical-interface).
- **A logo**: a key whose teeth come off and become the arms of a K. It opens
  the graphical interface, moves while something large loads, and is the icon
  of the window. With "reduce motion" set in your system it stands still.
- **Restart with Ctrl+R**, on macOS ⌘R: the graphical interface closes and
  opens again on the same profile. While a deploy or another step by step page
  is open, it asks first.
- **The audit log in pages of 50** in the graphical interface, loaded as you
  turn them, however long the log is. Search and filters look through all of
  it, not only what is on screen.
- **The rules in pages of 25** in the graphical interface, looking as before.
  A tag with more rules than that goes on on the next page.
- **Rounder corners in the graphical interface**, the larger a thing, the
  rounder: buttons, fields, menus, cards and dialogs.
- **Geist as the font of the graphical interface**, the same on macOS, Windows
  and Linux.
- **How long a key or rule still lasts**: lists in the graphical interface say
  "4 days" or "13 days ago"; point at it for the exact date.
- **Tags are changed where one sees them**: point at a tag on the page of an
  account or a key to remove it, or add one with "+ Tag". If someone would lose
  access by that, Keymaster asks first.
- **The page of an account** starts with the last contact, the last deploy, the
  next key that expires and the server. What needs attention has the button that
  helps, and the history is grouped by day.
- **The window keeps its size**: the graphical interface opens as large as it
  was when it was closed, also maximized (`gui_window`).
- **Testing a host shows how far it got**: to its name, over the network or to
  the login, with what helps and a button to try again.
- **Notices about an account are stacked**: the most important one is on top, a
  click lays them all out.
- **The types of a new system key are explained** when it is rotated: what each
  is for, how strong it is and which one is post-quantum.
- **Any period in the activity of analytics**: pick two days in a calendar, type
  them, or take the last 7 days, this month and others. The map of the year
  fills wide windows.
- **Back, forward and the navigation in the title bar**: go back to where you
  were, account by account, with ⌘← and ⌘→ on macOS, Alt+← and Alt+→ elsewhere.
  The button beside them, or Ctrl+B (⌘B), folds the navigation to its icons.
- **See what a deploy changes before it does**: in the graphical interface,
  Deploy and Verify take the whole window and go step by step. Keymaster reads
  the hosts first and shows, per account, per key or as the lines of
  `authorized_keys`, which keys come, go or change, and why. Accounts can be
  left out, and a key Keymaster does not know can be added instead of
  removed. Nothing is written until you agree. Adding one tells which other
  accounts a rule for all keys would give it to, and where it gets access for
  longer than now, a key that only looks like Keymaster's own is named as
  such, and Verify tells if a host takes keys from other files, too.
- **A new look for the graphical interface**: details open next to the list,
  lists can be filtered, grouped and sorted, the dashboard shows what needs
  attention, analytics shows activity over time, and the first start
  leads through the setup. Esc goes a step back in deploy, verify, the setup
  and a new rule. Rules are grouped by who gets access, or by where to, with
  how much each one reaches. Each rule tells in a sentence whom it lets in,
  and an account or a key tells why it has access. Tags can be added and deleted
  on their page. The database is changed in the menu at the end of the
  navigation, and the settings have an optional name, a picture and a pattern for the
  background.
- **Clients**: the page for paired laptops and phones has this name now, in the
  TUI and the GUI. The command is still `keymaster device`.
- **Use Keymaster in several places at once**: TUI, GUI and commands can work on
  the same database at the same time, instead of failing because the
  database is in use. While someone edits an entry or works on hosts, the
  others can look but not change it. A background process does the work and
  ends a minute after the last window closed; `keymaster server status` and
  `keymaster server stop` show and stop it. See
  [The background process](DOCUMENTATION.md#the-background-process).
- **Keymaster on a server**: `keymaster serve` offers your database to your other
  computers, so you can roll out accounts from anywhere. Devices log in with an
  SSH key (`keymaster device add`), and giving out access needs a password or
  PIN as well. On the device, `keymaster profile add home --server https://...`
  connects. See
  [Keymaster on a server](DOCUMENTATION.md#keymaster-on-a-server).
- **Give access with a few clicks**: in the TUI, press `l` on a key to check the
  accounts it goes to, or on an account to check its keys, and save them all
  at once. No need to write a rule for each. See
  [Tags and rules](DOCUMENTATION.md#tags-and-rules).
- **Delete tags**: the Tags page and `keymaster tag delete` take a tag off all
  keys and accounts at once, together with the rules using it.
- **Container image**: `ghcr.io/toeirei/keymaster` runs that server, with a compose
  file, and examples for Nginx and systemd in `contrib/`. See
  [In a container](DOCUMENTATION.md#in-a-container).
- **Admin UI for the server** (work in progress, bare bones for now): with `admin_listen` set, `keymaster server admin`
  prints a link to a page in your browser where you manage the devices of the
  server, see who uses it, make and restore backups, rotate all keys at once, move to another
  database, and read the log. With `admin_passkey_file` set, you can sign in with a passkey;
  changing the server password removes them all. See [Admin UI](DOCUMENTATION.md#admin-ui).
- **Scheduled backups**: with `server.backup.dir` set, the server writes one every day and
  keeps the last seven.
- **A client without a database**: the `client` build profile makes a smaller
  Keymaster for devices that only use a server.
- `KEYMASTER_DATABASE_DSN_FILE` reads the DSN from a file, such as a Docker
  secret.
- **Lock a device** with `keymaster device lock laptop`, or on the **Clients** page: it is out at
  once until you unlock it.
- **Undo what a device did**: if one is lost or stolen,
  `keymaster device remove laptop --rollback 24h` or the new **Clients** page cuts
  it off and takes back what it changed: exactly what the preview showed, or nothing.
- The audit log shows what a change was, from which value to which.
- `keymaster --version` lists the interfaces the binary contains.
- **Profiles**: one configuration can name several databases, for example
  one per database server you test against, or a throwaway database for an
  event that you delete afterwards. Pick one with `--profile` or
  `default_profile`; with several and none picked, the TUI asks at start.
  Manage them in **Settings → Manage profiles…** or with
  `keymaster profile list|add|set|rename|delete|default`. Each profile logs to
  its own file.
- **Friendly names for profiles**: `keymaster profile set event --label "Summer
  event"`, or the settings, give a profile a name that Keymaster shows in its
  place. The name for `--profile` stays the same.
- **The keys of the TUI work in the graphical interface too**: move with `j` and
  `k`, search with `/`, edit with `e`, save with Ctrl+S (⌘S) and more. **Help**
  lists them all.
- **An app for macOS**: `scripts/macos_app.sh` builds `Keymaster.app` for Macs
  with Apple silicon.
- The TUI header shows the profile and the database type you are working on.
- The settings page is easier to find your way around: framed sections with a
  short explanation per setting, a summary of your profiles, where the configuration
  and the log are, and after each change where it was saved.

- **Forgotten keys in other files**: many SSH servers read keys from more than
  one file, such as `authorized_keys2` on Debian and Ubuntu. Keymaster now tells you if
  a host has keys there, or if its server does not read the file Keymaster writes at
  all. It is only a warning. See [Keys in other files](DOCUMENTATION.md#keys-in-other-files).

### Changed - Unreleased

- **Linux binaries now need glibc**, because of the graphical interface: the
  release builds no longer run on musl-based systems such as Alpine. Build
  the `tui` profile there (see CONTRIBUTING.md) for a static binary with the
  CLI and TUI.
- **No graphical interface on Intel Macs.** The CLI and TUI work as before;
  `keymaster -g` reports that the GUI is not available.
- Your existing database setting becomes a profile named `default` and is
  saved that way the next time Keymaster writes the configuration. Nothing
  else changes, except that the log file is now `keymaster.default.log`
  instead of `keymaster.log`.
- **PostgreSQL 14 is no longer supported.** It may keep working, but
  the database driver is only tested with version 15 and newer.
- PostgreSQL connections with `sslmode=verify-ca` and no root certificate now
  also check that the server's certificate matches its host name. If Keymaster
  stops connecting, correct the host name in the DSN or set `sslrootcert`.

### Fixed - Unreleased

- Moving an account to another Keymaster no longer shows its private key on the
  screen, neither in the TUI nor in the graphical interface; you see its type
  and fingerprint.
- Newer SSH servers (OpenSSH 9.8 and later) no longer block Keymaster for a while when
  it works on many accounts of one host, or on the same account many times in a
  row; at most five logins to a host are under way at once. Adding many accounts of one host in a hurry can still trigger it.
- The serial of an account tells which version of Keymaster's key is on the
  host: it goes up with every rotation instead of staying 0. The TUI shows it on
  the edit page, and the audit log with each rotation. Existing accounts start
  counting at their next rotation; no host has to be deployed again. See
  [Rotating the system key](DOCUMENTATION.md#rotating-the-system-key).
- **A lost connection can no longer lock everyone out of a host.** While
  Keymaster replaced `authorized_keys`, there was a brief moment without the file. If
  the connection broke right then, nobody could log in, not even Keymaster. The
  file is now replaced in one step, on every server that can do so, such as
  OpenSSH.
- **A host that stops answering no longer blocks Keymaster.** It gets 30 seconds
  to log in (2 minutes with an SSH agent, which may ask you first) and 60
  seconds per step after that; until now it could hold up every change, even
  removing a key. Cancelling ends the connection at once,
  or, if keys were just being replaced, after finishing or undoing that.
- The audit log also has the entry of an operation that was cancelled.
- A file left in `.ssh` by a broken connection, also by an older version, is
  removed by a later deploy, once it is an hour old.
- If the host's disk is full, the old `authorized_keys` stays in place.
- Settings changed in the TUI are saved to the configuration file Keymaster
  was started with (`--config`, or `keymaster.yaml` in the working
  directory) instead of always to your user configuration, where they seemed
  to get lost.

- `keymaster version` no longer shows `commit: dev` when the commit is
  unknown (`go run`, `go install` of a release). Installs of a branch or
  commit show that commit, and all builds show it in short form.

## [2.1.0] - 2026-12-16

Keymaster 2.1 lets you say which keys belong where instead of assigning every
key to every account by hand: tags and rules decide which keys reach which
hosts, and every deploy follows them. It also learns what runs on your hosts,
supports SSH servers other than OpenSSH, and tells you which hosts need
attention.

### Before you upgrade

- **Stop every older Keymaster first.** Only one Keymaster can use a database
  at a time, and 2.0.x does not know about that. The database user needs the
  right to create a table (for the lock).
- **Make a new backup after upgrading.** 2.1 cannot restore backups made by
  2.0.x.
- **Links and global keys become rules** on first start, with the same expiry.
  No host is touched.
- **Hosts that Keymaster reached only through your SSH agent now fail to
  deploy.** After a deploy, Keymaster checks that its own key still logs in,
  and puts the old `authorized_keys` back if it does not. On hosts whose sshd
  does not read `~/.ssh/authorized_keys` (`AuthorizedKeysFile` elsewhere,
  `AuthorizedKeysCommand`) that check can never pass, so these deploys now
  fail where they used to report success.
- MySQL: times written by earlier versions stay shifted by your time zone
  offset; new ones are stored in UTC.

### Added

#### Tags and rules

- **Tags** for keys and accounts (`mine`, `nitrokey`, `os:debian`,
  `site:berlin`), each with an optional color and description. Lists show them
  as colored chips and can filter and group by them, or by the part before
  `:`.
- **Rules** give keys to accounts: one key, every key with a tag or all keys,
  to one account, every account with a tag or all accounts, optionally until a
  date. They follow your tags: tag a new host `os:debian` and the next deploy
  puts your ansible key on it.
- **Effective keys** shows which keys reach an account and why (`account show`
  on the CLI).
- Deploy and audit can target tags, also from cron:
  `keymaster audit --tag os:debian`. The deploy and verify pages have a tags
  field.
- Tag fields suggest the tags you already have and warn before you create a
  look-alike (`web-server` next to `webserver`). The **Tags** page lists
  look-alikes and merges them in one step.
- **Change tags** in the action menu adds and removes tags on all checked keys
  or accounts at once.

#### Knowing your hosts

- **What runs on the host:** Keymaster remembers the SSH server, the key type
  it accepted and its `server-sig-algs` from the last login. The account page
  and `account show` list them and suggest the key restriction known to work
  there. Account lists mark hosts that do not run OpenSSH (`SERVER` column on
  the CLI).
- **Attention:** Keymaster points out hosts that keep failing or were not
  reached for 30 days, unfinished key rotations, weak key lines, logins that
  did not use Keymaster's key, and servers it supports only on a best effort
  basis. `keymaster account health` lists them for scripts.
- **Analytics:** a page with tiles for what needs attention, the SSH servers
  and versions your hosts run, the types of Keymaster's own keys, and your key
  algorithms and expiry, each row explained. Open a row to see its accounts or
  keys, and deploy or rotate right there. `keymaster account servers` lists the
  servers.
- **Test a host** with temporary keys (`keymaster probe <account>`, or **Test
  host** in the account menu): finds the key types the host accepts and the
  strongest restriction of Keymaster's key that works there, then puts
  `authorized_keys` back as it was. It asks first and says how many logins may
  fail, since fail2ban and similar tools count them. Onboarding offers the same
  test and uses its result.

#### More SSH servers and key types

- **Hosts without OpenSSH** (Dropbear, TinySSH, wolfSSH, ...): each SSH account
  has a setting for how Keymaster's key is restricted on the host: `sftp` (the
  default, OpenSSH only), `sftp-server` with the path of an external
  sftp-server (Dropbear), `restricted` or `plain`. Changing it, rotating and
  decommissioning keep working.
- Onboarding restricts Keymaster's key as the server allows (`sftp-server` on
  Dropbear, `plain` on TinySSH and wolfSSH, `sftp` elsewhere) and picks a key
  type the host names in `server-sig-algs`, so hosts that refuse Ed25519 can be
  onboarded. Post-quantum keys are only picked when the host names them. The
  review page shows both and warns when the key gets more than SFTP.
- **One user on several ports of a host**, such as the system sshd and a
  Gitea sshd next to it: accounts are unique by user, host and port. The CLI
  takes `user@host:port` where `user@host` is ambiguous, and
  `export-ssh-client-config` gives the extra ports their own alias.
- **Choose the system key type:**
  `rotate-key --type ed25519|ecdsa-p384|ecdsa-p256|rsa|mldsa44-ed25519`.
  `ecdsa-p256` and 3072-bit `rsa` are for older and embedded SSH servers;
  `mldsa44-ed25519` needs OpenSSH 10.6 or later. Before changing the type,
  Keymaster checks the host's `server-sig-algs`; if the host sends none, it
  asks, and without a terminal it stops. If the host refuses the new key, the
  previous `authorized_keys` is restored.

#### TUI

- **New dashboard** with tiles for attention, deployment, accounts and keys,
  and SSH servers, and recent activity below. It fits terminals down to 80x24
  by leaving out the least important parts.
- **Action menu** for accounts and keys: `m` opens a numbered list of what
  fits the selection, and a digit picks an entry. Each entry keeps its
  number, and both lists share 1 to 3 (deploy, verify, change tags), so
  `m` `3` always changes tags. Check several accounts to deploy, verify,
  activate, deactivate or rotate them together. Transfer moved here from `t`.
  From keys, you can deploy to or verify the accounts they reach.
- **Show public keys** from the key list's action menu: the authorized_keys
  lines of the checked keys, wrapped and scrollable, ready to copy. The edit
  form shows the key too.
- **Database** page: back up to a file, restore from one, or migrate into
  another database, with or without the audit log.
- The header shows the version: the release tag, or the short commit for other
  builds (with `*` if the working tree was modified).
- The help menu links to the documentation and the FAQ, and drafts a feature
  request next to the bug report. Links open in your browser, or you can copy
  them or scan them as a QR code.

#### Everything else

- Deleting several accounts at once removes Keymaster from each host; accounts
  whose host could not be cleaned up can be deleted anyway.
- Backups can include the audit log (`backup --audit`), limited to the last
  days (`--audit-days`) or the newest entries (`--audit-max`). `migrate`
  copies the audit log too, and a restore brings back the backup's.
- **Log file:** Keymaster keeps a log of what it did, to help when something
  goes wrong: a new file every day, old ones deleted after a week. Both can be
  changed in `keymaster.yaml`. A problem with the log never stops Keymaster.
  `-v` (up to `-vvv`) shows more on the terminal.
- `key add` and `import` warn about certificates and RSA keys under 2048 bits.
  The key is still stored.

### Changed

- **Links are rules now:** a link becomes a rule for its key and account with
  the same expiry. Give keys to accounts on the **Rules** page, which picks
  keys and accounts from a grouped, searchable list; the key and account forms
  edit tags. Lists count the rules naming each key or account.
- **"Global" is now "all accounts":** global keys became rules for all
  accounts. Use `key add --all-accounts` and `key list --all-accounts yes|no`;
  `key list` and `account show` have an ALL_ACCOUNTS column.
- Key counts and `account show` include keys that reach an account through
  rules, and no longer count keys whose own expiry has passed.
- **One Keymaster per database.** A second instance fails at startup. The lock
  of a crashed instance expires after 60 seconds, and an instance that loses
  its lock stops using the database.
- Keymaster refuses a database written by a newer version. Backup and restore
  need the database to be on the same version as Keymaster, and restore
  rejects backups from a newer version.
- **Restore always replaces** the keys, accounts, tags and rules with the
  backup, after you confirm. `--yes` skips the question; without it, a
  declined or unanswered question fails the command. A backup whose tags or
  rules name keys or accounts it does not contain is refused and changes
  nothing.
- **Redesigned TUI:** a menu beside the current page, searchable and
  filterable lists, forms that ask before discarding changes, mouse support
  and color themes. Table columns fit their content, hosts are never cut, and
  searching no longer moves the columns.
- Deploy and verify show progress in a scrolling list, split into accounts
  with changes and accounts already up to date. `enter` on a failed account
  shows the full error.
- The audit log and recent activity show each entry as a short readable line
  (`Web server · root@192.0.2.1:22 · success · keys 6`); the entry popup lays
  out all details as tables.
- `-v` no longer takes a value: write `-v` (or `-vv`, `-vvv`) instead of
  `--verbose=true`.
- `keymaster debug` hides the database connection string and other secrets,
  so its output can go into a bug report as it is.
- Key and account lists load faster on large databases.

### Deprecated

- `account assign-key` and `unassign-key`: use
  `rule add --key … --account …` and `rule delete`.
- `--global`, `key enable-global` and `key disable-global`: use
  `--all-accounts` and rules.

### Removed

- `restore --full`, as restore always replaces now: drop the flag from
  scripts. Restoring only what is missing is gone with it.

### Fixed

- A deploy can no longer lock Keymaster out of a host. When it changes how
  Keymaster logs in (the first deploy of an account, or a login through your
  SSH agent), Keymaster logs in again with its own key afterwards. If that
  fails, the previous `authorized_keys` is put back and the deploy is reported
  as failed.
- An account's port must be between 1 and 65535. The CLI accepted
  `--port 0`, which connected on 22; the upgrade and restoring an older
  backup turn such ports into 22.
- The dashboard and account lists no longer fail with "no secret is stored
  for this account" when one account has no key to reach its host. Actions
  that reach that host fail until you save a key for it.
- `rotate-key` keeps the type of the old key, RSA included, instead of
  always switching to Ed25519.
- Public keys are checked properly: invalid key data is rejected, FIDO keys
  (`sk-…`) are accepted, and DSA keys are rejected.
- MySQL: expiry and audit times are stored in UTC.
- A backup taken while keys or accounts change is consistent. Before, it
  could refer to a key or account it did not contain, and restoring it failed.
- Ctrl+C, SIGTERM or a closed terminal waits up to 10 seconds for open
  transactions and releases the lock. A second Ctrl+C quits at once.
- A failed command shows just the error instead of the full help text. The
  help still appears for a mistyped or missing flag or argument.

---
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

---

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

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
- MySQL: times written by earlier versions stay shifted by the local time zone
  offset.

### Added

- **Choose the system key type:** `rotate-key --type ed25519|ecdsa-p384|mldsa44-ed25519`.
  On a type change, Keymaster first checks the host's `server-sig-algs`. If the
  host sends no list, Keymaster asks, and without a terminal it stops. If the
  host refuses the key, the previous `authorized_keys` is restored.
  `mldsa44-ed25519` needs OpenSSH 10.6 or later.
- `key add` and `import` warn about certificates and RSA keys under 2048 bits.
  The key is still stored.

### Fixed

- `rotate-key` keeps the type of the old key instead of always switching to
  Ed25519. RSA keys still become Ed25519.
- Public keys are decoded: invalid key data is rejected, FIDO keys (`sk-…`) are
  accepted, and DSA keys are rejected.
- MySQL: expiry and audit times are stored in UTC.
- Ctrl+C, SIGTERM, or a closed terminal waits up to 10 seconds for open
  transactions and releases the lock. A second Ctrl+C quits at once.
- Checkbox pages in the TUI no longer overwrite a link that was changed
  between reading and saving.

### Changed

- Keymaster refuses a database that has migrations it does not know. Backup
  and restore require the live database's migrations to match, and restore
  rejects backups whose schema this version does not know.
- A second instance on the same database fails at startup. A crashed
  instance's lock expires after 30 seconds by the database clock. An instance
  that loses its lock stops using the database.
- **Performance:** key and account lists load their links and counts in far
  fewer queries. Linking a key to many accounts is saved in one transaction,
  and finding accounts with pending changes takes fewer queries.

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

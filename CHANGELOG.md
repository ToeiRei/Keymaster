# **Changelog**

_All notable changes to Keymaster are documented here. This project follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) and adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html)._

---

## **[Unreleased] – Future Release**

This update focuses on making Keymaster faster, clearer, and easier to use in everyday operations. It improves performance across the board, adds several highly requested features, and strengthens the reliability of deployments and database handling. Significant architectural improvements centralize core business logic, and the CLI is elevated to a first-class citizen UI with deterministic state management.

### Added — Unreleased

- **New client and connector stack**  
  CLI and TUI now share one client API backed by Bun. Each account carries its own connector (currently SSH) and its own Keymaster key, and schema changes run as Go migrations that work the same on SQLite, PostgreSQL and MySQL. Existing databases are upgraded on first start; account labels become descriptions.
- **Guided host onboarding**  
  Adding a host logs in once via SSH agent, password, private key or a key you add yourself, verifies the host key, lets you keep the keys already on the host and never stores the login credential.
- **Account transfer**  
  `transfer create` hands an account to another Keymaster instance with a temporary key that expires on the host.
- **Per-account key rotation**  
  `rotate-key <account>` (or `--all`) installs and verifies the new key before the old one is removed.
- **`show-keys` command**  
  Prints the public keys a deploy would write for an account.
- **Account descriptions**  
  Accounts can carry a free-text description.
- **New TUI framework (in progress)**  
  A modern TUI redesign is underway, replacing the legacy implementation with a cleaner, more maintainable codebase.
- **Export `authorized_keys` to disk**  
  Useful for offline environments, air‑gapped systems, or manual review before deployment.
- **Public‑key expiration support**  
  Keys can now expire automatically. You can filter by status, reactivate expired keys, or deactivate them with one action.
- **Improved search and filtering**  
  Faster lookups, better matching, and improved tag suggestions make large installations easier to navigate.
- **Deployment planning**  
  Keymaster now has a structured plan before applying changes, making updates more predictable and auditable.

### Changed — Unreleased

- **Faster TUI performance**  
  Smoother navigation, quicker filtering, and more responsive autocompletion.
- **More consistent database behavior**  
  Unified handling across SQLite, PostgreSQL, and MySQL for fewer surprises and more predictable performance.
- **Improved CI reliability**  
  Broader test coverage and more stable test environments reduce noise and false failures. Tests now run reliably with race detection enabled.
- **Cleaner internal architecture**  
  Keymaster’s internals were streamlined to reduce duplication and improve long‑term maintainability.
- **Adapter unification & cleanup (internal)**  
  Keymaster’s internals were streamlined to reduce duplication and improve long‑term maintainability.
  (This includes unifying the UI adapter layer — no user‑visible changes.)
- **Updated dependencies to keep the toolchain current and secure.**  
  Keeps the toolchain current, secure, and compatible with modern environments.
- **`deploy` without arguments**  
  Deploys only to active accounts with pending changes instead of every account.
- **`decommission` and `account delete`**  
  Remove Keymaster's key and header from the host, keep all other keys, then delete the account. `--force` now means "delete even if the host cannot be cleaned up"; use `--yes` to skip the prompt.
- **Backup format**  
  Backups contain public keys, accounts and links; the audit log is not included. `restore` adds what is missing (keys matched by key data) or, with `--full`, replaces everything. Backups written by earlier versions are not accepted by `restore` yet.
- **CLI elevated to first-class UI**  
  The CLI package now implements definite state management and command execution patterns, establishing it as a fully supported UI layer alongside the TUI. Improves consistency, clarity, and maintenance.
- **Legacy TUI officially deprecated**  
  The original TUI implementation (`internal/tui`) is now marked for deprecation. No new features will be added; the codebase is maintained for stability only. The new TUI framework is the recommended path forward.
- **Unified database layers to Bun**  
  All database operations now run through Bun for consistency and improved performance.
  
### Removed — Unreleased

- **Legacy core layer**  
  The former `core` packages, the old tag filter packages and the `cleanup_global_keys` tool are gone; the SSH transport now lives in `connector/ssh/transport`.
- **CLI commands and flags**  
  `trust-host` (host keys are confirmed during onboarding and deploy), `audit-compare`, `transfer accept` (the receiving instance onboards with the transfer key) and the `decommission` flags `--keep-file`, `--tag` and `--skip-remote`.

### Fixed — Unreleased

- **Global key indicator restored**  
  Global keys now display correctly in the UI.
- **Bootstrap command input**  
  The command field now renders at the correct height.
- **More reliable database tests**  
  Eliminated several intermittent failures in CI through improved test isolation and background goroutine management.
- **Database portability**  
  Public keys sort case-insensitively on every database, and the newer migrations no longer use SQLite-only SQL.
- **Build metadata**  
  Release builds now set the version, commit and build date the binary actually reads.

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

### Fixed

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

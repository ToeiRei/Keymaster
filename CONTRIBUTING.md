<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# Contributing to Keymaster

First off, thank you for considering contributing to Keymaster! It’s people like you that make open source such a great community. We're excited to see what you bring to the project.

By contributing, you agree that your contributions will be licensed under the project's MIT License.


This document outlines the development process and conventions we follow. Please help us keep the codebase clean, maintainable, and easy to navigate for everyone.

**Before submitting changes, always test your work manually to ensure it behaves as expected.**

## Getting Started

1.  **Fork & Clone**: Fork the repository on GitHub and clone your fork locally.
2.  **Build**: The project uses standard Go modules. Build with:
    ```sh
    go build .
    ```
3.  **Run**: Launch the TUI with:
    ```sh
    keymaster
    ```
    Or run directly:
    ```sh
    go run .
    ```
    Add `--graphical` (`-g`) for the GUI.

    On Windows, `go run` may end with `unlinkat ... keymaster.exe: Access is denied`.
    That is harmless: the [background process](DOCUMENTATION.md#the-background-process)
    still uses the file for a minute, but about 70 MB stay behind in `%TEMP%\go-build...`.
    Set `KEYMASTER_BACKEND=inprocess` to run without it; then only one Keymaster at a
    time can use the database.

### Build profiles

A plain `go build` contains all three interfaces: CLI, TUI and GUI. The build
tags `nocli`, `notui` and `nogui` leave one out; `nogui` also makes Linux
binaries static again, since the GUI needs glibc. `noserver` leaves out the core,
the databases and the connectors, for a client that only works with a server.
`noadmin` leaves out the server's admin UI.
`build/profiles.yaml` names the usual combinations:

| Profile | Contains |
|---|---|
| `full` (default, what releases ship) | CLI, TUI, GUI |
| `tui` | CLI, TUI |
| `cli` | CLI |
| `server` | the same as `cli`; the container image |
| `client` | CLI, TUI, GUI, without a database of its own |

```sh
make build PROFILE=tui
go build -tags "$(go run ./tools/buildtags tui)" .   # without make
```

`make housekeeping` builds every tag combination. `docker build .` makes the
container image.

## How to Contribute

The typical workflow is:

1.  Create a new branch for your feature or bugfix from the `main` branch. Please use a descriptive branch name (e.g., `feat/add-new-widget`, `fix/login-bug`).
2.  Make your changes. Adhere to the Coding Guidelines below.
3.  Test your changes to confirm they work as intended.
4.  Ensure your code is well-documented.
5.  Commit your changes using the Commit Message Convention.
6.  Push your branch to your fork and open a Pull Request to the main Keymaster repository.

## Coding Guidelines

We've established a consistent style throughout the project. Sticking to it makes the whole codebase feel cohesive.

### Package layout

| Package | What it is |
|---|---|
| `api` | The contract: the `Service` interface, the records and the rules both sides share |
| `core` | Implements `api.Service`: business logic, database, connectors, audit log |
| `client` | All a frontend needs: the types of `api` as aliases, and helpers |
| `connector` | How hosts are reached (`ssh`, `cisco`) |
| `ui/cli`, `ui/tui`, `ui/gui` | The frontends; they use `client` only |

`ui/cli` is also the entry point that opens the core and picks the frontend.
`go test ./internal/archtest` checks who may import whom.

### Go Formatting

All Go code must be formatted with `gofmt`. Most editors can be configured to do this automatically on save.

### Local checks

Run `make housekeeping` for formatting, fixes, vet, lint, staticcheck,
vulnerability checks, and tests. The analyzers are declared separately in
`tools/analyzers/go.mod` and built with the Go toolchain selected by the
project, rather than relying on globally installed binaries. Dependabot tracks
their releases. A new Go release can still require updated analyzer support.

If you change how Keymaster works on hosts, run `make e2e` too: it uses the real
program against SSH servers in Docker. See
[internal/e2e/README.md](internal/e2e/README.md).

After changing a proto file in `api/rpc/proto`, run `make proto` and commit the
generated code with it; CI fails if they differ.

The admin UI for browsers is in `web`; see [web/README.md](web/README.md). After a
change there, or to a proto file, run `make web` (needs Node) and commit what it
builds. Nothing else needs Node.

### Documentation

This is a big one for us! We take pride in having a well-documented codebase.

*   **Every file** must have a file-level comment at the top explaining its purpose.
*   **Every exported function, type, and variable** must have a GoDoc comment.
*   **Most non-trivial unexported functions** should also have a comment explaining their purpose.
*   Comments should start with the name of the symbol they are documenting (e.g., `// MyFunction does...`).
*   Use the `// import "..."` comment for package documentation.

### Terminal User Interface (TUI)

The TUI is built with the Bubble Tea framework, following the Model-View-Update (MVU) architecture.

*   **State Management**: Each major view (e.g., `accounts`, `public_keys`) has its own model (`accountsModel`, `publicKeysModel`) and manages its own state. The `mainModel` in `tui.go` acts as a router.
*   **Styling**: All UI styles are defined in `internal/tui/styles.go`. Please use these shared styles to maintain a consistent look and feel. Do not define inline styles.
*   **Internationalization (i18n)**: All user-facing strings **must** use the i18n system.
    *   Use `i18n.T("message.id")` to get a translated string.
    *   Add new string IDs to `internal/i18n/locales/en.yaml`. If you speak another language, feel free to add it to the corresponding file!

### Graphical User Interface (GUI)

The GUI in `ui/gui` is built on [go-gui](https://github.com/go-gui-org/go-gui)
without CGO. Pages are in `ui/gui/<page>` and use the widgets in `ui/gui/kit`;
read [ui/gui/kit/README.md](ui/gui/kit/README.md) first. Like the TUI, it talks
only to `client.Client`, and all its text goes through i18n (GUI-only texts use
`gui.*` keys). `keymaster -g --test` adds a **Test** page that shows every kit
widget.

### Database

The database belongs to `core`; nothing outside it runs queries.

*   Queries go through the bun query builder, on the models in `core/db/models.go`.
*   To change the schema, add a migration in `core/db/migrations`. Never edit one that was released.

### Error Handling

*   In command-line functions (`cobra.Command.Run`), return errors instead of calling `log.Fatalf()`. This allows Cobra to handle error printing.
*   In the TUI, display errors gracefully to the user within the UI. Don't `panic` or `os.Exit`.

### Security Practices

*   Never store user private keys in the database.
*   Treat `keymaster.db` as a secret (restrict permissions).
*   All system keys deployed must be SFTP-only.

---

If you have questions or want to propose a feature, please open an issue or start a discussion.

Thank you again for your interest in contributing! We look forward to your pull requests.
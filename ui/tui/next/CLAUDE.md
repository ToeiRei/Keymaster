# Working on `ui/tui/next`

`ui/tui/next` is the TUI built on `ui/tui/kit` (Bubble Tea v2). Read
[../kit/README.md](../kit/README.md) first; the rules and the porting table
are in [../kit/docs/12-rules-and-porting.md](../kit/docs/12-rules-and-porting.md).
`ui/tui/nextold` is the first attempt, kept as reference (and its handoff
notes in `nextold/CLAUDE.md`) until the hard cut. v1 (`ui/tui`) still runs
by default.

## Run and check

```sh
go run ./ui/tui/next/maintest      # with the developer Test menu
keymaster --next-tui               # through the CLI, prefs persisted

gofmt -s -l ui/tui/kit ui/tui/next
go fix ./ui/tui/kit/... ./ui/tui/next/...
go vet -composites=false ./ui/tui/kit/... ./ui/tui/next/...
go build ./... && go test ./ui/...
```

## Model

- `content.go`: the menu beside a `layout.Router`. Menu pages replace each
  other through `Router.Leave` (never `Push` from the menu), so a page with
  unsaved changes asks first (`router.Guard = crud.DiscardGuard`). Any form
  with a `DiscardGuard` counts (`kit.Guarded`); nothing to register.
- Pages: dashboard (takes no keys, the menu keeps focus, `r` reloads it via
  `dashboard.Reload`; shows the activity the settings select), public keys,
  accounts, audit log, settings, deploy/verify. Popups: help (`choose`
  posing as a menu).
- Public keys: one parsed field takes the authorized_keys line (empty
  comment = the key's; a key `sshkey.Parse` warns about asks before saving
  via `crud.Create.Confirm`); links are account chips in the form (enter edits
  the expiry, saved via `SetLinksForPublicKey`), `l` opens the `links`
  checkbox page. Times are entered and shown in local time; the database
  keeps UTC.
- Accounts: `a` pushes the onboarding page (method, host; credentials the
  method does not need are hidden with `form.Hide`; then a review step of
  the keys found on the host). Delete decommissions, `t` transfers, `p`
  opens the keys checkbox page; the edit form holds connector + secret (a
  picker opening a `map[string]string` form) and key chips.
- `run`: the popup for connector operations (`run.Open` over accounts,
  `run.OpenSingle` for one target, closing itself and handing back a
  `run.Result`). Popups opened after a step changed the page's children
  must use the page's own ctx (stored in Mount), not a button's.
- Audit log: read-only crud of the newest 500 entries (`o` loads 500
  more; the log has no retention), details resolved by `ui/tui/auditdisplay`
  (shared with v1), enter opens a scrolling entry popup.
- `links`: the checkbox page and the shared link chips (`links.NewChips`,
  `links.Expiries`) of both forms.
- The menu marks the page on display (`Menu.Current`) apart from the cursor.
  Enter on a page focuses it; `esc`/`←` on a base page returns to the menu;
  above the base page (crud edit) focus stays in the router.
- Settings applies and saves every change at once, no save button: language
  and activity are popup `Select`s, the theme a `Choice` (←/→ cycle).
  `Options.SavePrefs` persists language, theme and the dashboard activity
  (`theme`, `dashboard_audit_filter` in the config).
- Deploy/verify: the page picks the scope, `deploy.Run` is a popup that
  streams progress with re-armed `c.Go` listens and answers connector
  questions through popups above it.
- The issue report's QR code (`util/qr`) is shown on request; its popup
  decides fullscreen per frame (`kit.Fullscreener`).

## Conventions (agreed with the user)

- Answer in German; code, comments and commits in English. One commit per
  step, messages via the Bash tool with a heredoc.
- Complete structs from this repo are unkeyed literals, also across packages;
  keyed only for partial ones and third-party types. That is why vet runs
  with `-composites=false` (golangci already disables it).
- `// [T] implements [I]` plus `var _` below each type. Short comments.
- Colors only from `c.Theme()`; texts as `i18n.Text`, keys in all three
  locale files.
- ClickOutside only for harmless actions.
- Prefer pages over popups when a guard against losing input helps.

## Next steps

All v1 features are ported; v1 stays the default until the user asks for
the hard cut: `tui.Run` → `next`, drop the `--next-tui` flag, delete v1 and
`nextold`, `go mod tidy`, check `internal/archtest`.

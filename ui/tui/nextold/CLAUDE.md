# Working on `ui/tui/next` (handoff notes)

`ui/tui/next` is the new TUI, built on the component runtime in `ui/tui/kit`
(Bubble Tea v2). It replaces `ui/tui` (v1: `util.Model`, `stack`, `router`,
`popup.Injector`, keymap/title announcements). Both live side by side until
a hard cut. **Read [../kit/README.md](../kit/README.md) first**: it links the
kit documentation (runtime, widgets, forms, testing); the rules and the
porting table are in
[../kit/docs/12-rules-and-porting.md](../kit/docs/12-rules-and-porting.md).
This file adds the state of the work, conventions and traps.

## State

Branch `tui-kit-v2` (branched from `client-bun-rewrite`), one commit per step.

Done:

- `kit`: runtime (`App`, `Ctx`, layers/popups, key + mouse dispatch, derived
  focus/help/title), `layout` (Stack, Router), `widget` (KeyHelp, Buttons,
  Chips, List and Table on one rows engine with checkboxes and groups,
  Spinner, ProgressBar), `theme` (Catppuccin default, Gruvbox, Nord, Solarized,
  Rosé Pine, Tokyo Night, Mono; light/dark),
  `keys`, `kittest`, `widget/form` (container + elements incl. `Chips`/`Tags`, templates with
  time/date/MAC presets, IP, `Number`, `Radio`/`Select`/`CheckGroup`,
  validation with hints and errors, mapping to tagged structs
  or string keyed maps).
- `next`: root (header/content/footer), menu, dashboard, popups `message`,
  `progress`, `choose`, `choice`; `crud` (fluent list page: read-only, single
  or multi selection, create/edit pages, single and bulk delete, `One`/`Many`/
  `Always` actions in an action row below the table, search and filter chips
  above it, view options for grouping and columns); settings language +
  theme; test menu with demos (`demo.go`: form popup, crud and a read-only
  list on an in-memory store).
- CLI: hidden flag `keymaster --next-tui [--test]`.

Not migrated (menu entries show `placeholder`): public keys, accounts, audit
log, deploy (dirty/all/verify), onboarding. See "Next steps".

## Run and test

```sh
go run ./ui/tui/next/maintest      # new TUI with the test menu
go test ./ui/...                   # includes prevent_unwanted_imports_test
go vet ./ui/tui/kit/... ./ui/tui/next/...
```

There is no cgo here, so `-race` does not work. Use `-count=N` to look for
flaky tests. `gofmt -l ui/tui` lists many old v1 files (CRLF in the checkout).
That is expected; only new files must be clean.

## Conventions (agreed with the user)

- Answer the user in German. Code, comments and commit messages are in English.
- Commit after each major step, grouped by kind of change (feat/fix/docs,
  scope `tui/kit` or `tui/next`). Write commit messages through the Bash tool
  with a heredoc (`git commit -F - <<'EOF'`); PowerShell here-strings break.
- Keep comments short and only where they help. No large comment blocks.
- Use positional struct literals for complete structs and keyed ones for
  partial structs.
- Assert every interface a type implements on purpose, directly below the
  type, with one comment and one `var _` per interface:

  ```go
  // [List] implements [kit.Keyed]
  var _ kit.Keyed = (*List[any, any, any, int])(nil)
  ```

- Texts are `fmt.Stringer` (`i18n.Text`), resolved at render time. A new key
  goes into all three locale files: `locales/active.{en,de,art-x-ang}.yaml`.
- Colors come only from `c.Theme()`, never from color literals.
- **ClickOutside (a click outside a popup) may only trigger harmless actions**,
  e.g. message ok, choose close, or "keep" in a confirm. Never mark cancel,
  discard or delete as ClickOutside. The user decided this explicitly.
- One feature or port at a time; show the result before going broad. The user
  likes design questions answered with a recommendation first.

## Runtime rules that matter in practice

- Components are pointer types and are tracked by identity. `Children()` is
  reconciled after each update: what appears is mounted, what disappears is
  unmounted, and its `c.Context()` is cancelled.
- Run async work with `c.Go(fn)`. The result goes to that component's
  `Handle`, even under popups. Structural changes (`c.Open`, `c.Close`,
  `c.Resolve`, router push/pop, focus fields) only take effect when made
  inside an update (binding, Handle, Mount, callback). Calling
  `ctx.Resolve(...)` from test code outside a dispatch does nothing.
- Popup results: `kit.OpenFor(c, comp, func(T) tea.Cmd)`; the popup calls
  `c.Resolve(v)`. `progress.New(mode, title, work).Cancellable().Open(c, onDone)`. The
  callback runs only if the opener is still mounted.
- `Bindings(c)` is called on every dispatch and every render. Make bindings
  conditional on state instead of tracking them (see `form.TextArea`,
  `crud.List`).
- Key order: capture -> focused leaf up to root (bindings, then `KeyEater`)
  -> fallback (`?`). Text fields consume only printable text and their own
  editing keys (`form.edits`), so `tab`, `esc`, `ctrl+s` and `?` bubble up.
- Mouse: only children placed with `c.RenderAt` are hit targets. A click
  focuses the deepest `Keyed`/`KeyEater`/`Focuser` and then bubbles
  `HandleMouse`.
- Caching layout in `Render` (e.g. `crud.List.barShown`, `compact`) is the
  accepted exception. Give the cache a sensible value before the first render,
  because tests may press keys before calling `View()`.

## Traps already hit

- `kit.OpenFor` used to drop a nil result for interface `T` (e.g. `error`),
  so progress `onDone` never ran on success. This is fixed; keep the test.
- bubbles `textinput` binds `tab` to AcceptSuggestion. `form.Text` disables
  the suggestion keys.
- In v2 the space key is `"space"` with `Text: " "`. `kittest.Key("space")`
  now sends the text like a terminal does.
- `kittest.Settle` returns after `Quiet` (30ms) without activity. Work that
  sleeps or blocks is therefore still running afterwards: gate it with
  channels in tests (see `next_test.go`), or sleep before `Settle`.
- Call `h.View()` before `h.Click`, so hit rects exist.
- The form mapping does not convert string to int (`"22"` into an `int` field
  is dropped). Use `form.NewNumber` for integers (or string fields that you
  convert in create/update); typed elements exist for times and addresses.
- `keys.HalfPageDown` uses `d`, which collides with crud duplicate. The table
  leaves half-page keys out.
- Inside a form row (e.g. the crud action row) `up`/`down` move between
  buttons like `left`/`right`; they do not reach the table.
- Do not finish a progress popup's work with `finished` and a last report in
  parallel: the result can overtake the report (this was a flaky test).
- Python on Windows writes CRLF in text mode. Use
  `io.open(..., newline='')` or run `gofmt -w` afterwards. Escape `\n` with
  care in heredocs; a real newline inside a Go string breaks the build.

## Next steps (suggested order)

1. **Public keys** on `crud` (old: `ui/tui/views/publickey/crud.go`). The
   import button opens a compact form popup and fills the create form with
   `form.SetValues(c, ...)`; this replaces the create interceptor. List
   actions become `crud.One`/`crud.Many`/`crud.Always`.
2. **Accounts** (`views/account`): `form.Picker` for the connector. The secret
   fields only exist at runtime, so use a form popup with
   `form.New[map[string]string]`. Decommission/transfer become popups via
   `choice`/form.
3. **linkaccount / linkpublickey** (crud with `ReloadAfterChange`), **audit
   log** (read-only crud with `Open` for the entry popup; may need
   server-side paging: an optional `List(ctx, filter)` would be the
   extension).
4. **Deploy** (dirty/all/verify; old: `ui/tui/helpers/deploy`): run in
   a `progress` popup, then `c.Emit(dashboard.Reload{})`. Requester prompts
   become form popups.
5. **Onboarding**, `linkselect`, `selectpopup` (becomes `choose` plus
   loading).
6. Optional: a direct key for crud filters; persist the theme (needs a field
   in `config.Config`).
7. **Hard cut**: `tui.Run` -> `next`, remove the CLI flag, delete the v1
   packages and the v1 Charm dependencies (`go mod tidy`), and check
   `prevent_unwanted_imports_test`.

For each port: test with `kittest` and the mock client
(`client/mock`, see `next_test.go`), check 80x24 and small sizes
(`TestSmallTerminals`), and keep help/title derived, never announced.

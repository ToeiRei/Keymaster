<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 10. Testing with kittest

Package `kit/kittest` drives a `kit.App` in a test the way a `tea.Program`
would: commands run concurrently in goroutines, and their messages are fed
back into `Update`. Tests therefore exercise the real dispatch, async loads,
popups and focus, without a terminal.

## The harness

```go
h := kittest.New(t, root, opts...) // kit.Option values, e.g. kit.WithCapture(...)
```

`New` returns a `*kittest.Harness`. It creates the app, sends an 80×24 `tea.WindowSizeMsg`, runs `Init` and
settles, so `Mount` of every initial component has run.

| Member                | Does                                                                             |
| --------------------- | -------------------------------------------------------------------------------- |
| `h.App`               | the `*kit.App`, for `Help()`, `Title()`, `Layers()`, `LayerOpen(id)`, `SetTheme` |
| `h.Press(k)`          | send one key and settle                                                          |
| `h.Type(s)`           | send one key per rune of `s`                                                     |
| `h.Click(x, y)`       | left click at screen coordinates, then settle                                    |
| `h.Wheel(x, y, down)` | wheel event                                                                      |
| `h.Send(msg)`         | feed any message into `Update` and settle                                        |
| `h.Settle()`          | process messages until nothing is pending (see below)                            |
| `h.View() string`     | render a frame (`App.Content`) and refresh mouse hit areas                       |
| `h.Quit`              | true once a `tea.Quit` command ran                                               |
| `kittest.Key(k)`      | build a `tea.KeyPressMsg` from a key name                                        |

### Key names

`Press` and `Key` accept the names bubbles uses in `key.WithKeys`:

- single characters: `"q"`, `"?"`, `"+"`, `"G"`;
- named keys: `esc`, `enter`, `tab`, `backspace`, `up`, `down`, `left`,
  `right`, `space`, `delete`, `home`, `end`, `pgup`, `pgdown`;
- modifiers as prefixes: `ctrl+s`, `shift+tab`, `ctrl+shift+...`.

Printable keys carry their text, as a terminal sends them, so text fields
receive them. `space` is sent as `" "`.

## Settling

`Settle` runs until **no command is pending and no message is queued**. A
command that blocks (waiting on a channel, sleeping) would make that wait
forever, so `Settle` also returns once nothing happened for
`kittest.Quiet` (30 ms). After 5 seconds of continuous activity it fails the
test.

Consequences for tests with async work:

- **Gate background work with channels** so the test controls when it
  finishes:

  ```go
  release := make(chan struct{})
  load := func(ctx context.Context) ([]string, error) { <-release; return data, nil }
  h := kittest.New(t, NewNotes(load))
  // ... assert the loading state ...
  close(release)
  h.Settle()
  // ... assert the loaded state ...
  ```

- Work that simply takes time is **still running** after `Settle` returns.
  Either gate it or let it finish before settling.
- Do not finish work and send a final progress report at the same time. The
  result can overtake the report.

## Mouse in tests

Hit areas come from the **last rendered frame**. Call `h.View()` before
`h.Click`, and again after anything that changes the layout:

```go
h.View()
h.Click(20, 5)
```

## Structural changes from test code

Calling `ctx.Resolve(...)`, `c.Open(...)` and similar directly from test code
is not a dispatch. They are queued and applied only with the next update.
Trigger them through input (`Press`, `Click`) or a message (`Send`) instead.

## What to assert

| Want to check          | Use                                                                               |
| ---------------------- | --------------------------------------------------------------------------------- |
| what is on screen      | `strings.Contains(h.View(), "...")`                                               |
| which keys are offered | `h.App.Help()` (groups of bindings, most specific first)                          |
| the window title       | `h.App.Title()`                                                                   |
| popups                 | `h.App.Layers()`, `h.App.LayerOpen(id)`                                           |
| component state        | fields of your component (tests live in its package)                              |
| sizes of a stack       | `stack.Sizes(c, w, h)` inside a probe component's `Render` (see `layout_test.go`) |
| small terminals        | `h.Send(tea.WindowSizeMsg{Width: 40, Height: 12})`                                |

The tests in `ui/tui/kit/*_test.go` and `ui/tui/tui_test.go` show these
patterns, the latter with the mock client from `client/mock`.

## Running

```sh
go test ./ui/tui/kit/...
go test ./ui/...          # includes the import guard prevent_unwanted_imports_test
go vet ./ui/tui/kit/...
```

`-race` needs cgo, which is not available in every environment. Use
`-count=N` to find flaky tests.

---

Previous: [9. Theming and i18n](09-theming-and-i18n.md) · Next: [11. Internals](11-internals.md)

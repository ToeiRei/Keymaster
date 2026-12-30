<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# kit: building blocks of the graphical frontend

`kit` sits between [go-gui](https://github.com/go-gui-org/go-gui) and the
pages in `ui/gui`. go-gui already is the runtime (window, immediate-mode
views, focus, dialogs); kit adds what every page needs the same way, so
pages stay short and look and behave alike. Like the TUI's kit it knows
nothing of Keymaster's records: no `client` import.

| Package         | Contents                                                              |
| --------------- | --------------------------------------------------------------------- |
| `kit`           | buttons and texts, `Load`/`Go`/`Wait` for background work, `Message`/`Error`/`Confirm`/`Dialog`, `AskSecret`, `Locale` |
| `kit/table`     | `Table[R]`: typed records on go-gui's data grid; sort, filters, selection, activation |
| `kit/kittest`   | test helpers: `Window`, `Pump`, `Click`, `Type`, `Key`, `Texts`        |

The operation dialog for connector runs is in `ui/gui/run`; it needs
`client` and builds on kit.

## Rules

- **The frame thread owns all state.** View functions and event handlers
  run on it. Work that blocks (anything on `client.Client`) goes through
  `kit.Load` or `kit.Go`, whose callbacks come back to the frame thread.
- **Background work ends with the window.** It gets the window's context,
  and `gui.Run` calls `kit.Wait` before the client is closed. Never start
  plain goroutines that touch the client.
- **One dialog at a time.** go-gui has a single dialog slot; opening a
  dialog replaces the one shown. Ask follow-up questions inside the
  dialog (see `ui/gui/run`) instead of stacking dialogs. Open own dialogs
  with `kit.Dialog`: `kit.AskSecret`, which the server password uses, then
  shows its question inside them.
- **IDs**: every focusable control gets a stable ID. Inside a dialog keep
  containers between a control and the dialog free of IDs, or the dialog
  cannot focus the control by its plain ID.
- **Text** comes from i18n; kit takes finished strings, callers translate.

## Testing

```go
w := kittest.Window(t, state, view)
kittest.Pump(t, w, func() bool { return kittest.Shown(w, "save") })
kittest.Click(t, w, "save")
```

Frames run on the test goroutine; `Pump` runs them until the background
work has delivered. CI runs the tests with `-race`.

## Gallery

`kit/gallery` shows every widget, dialog and text style on one page: the
**Test** entry of `keymaster -g --test`. Add new widgets there, so they can be
checked at a glance in every theme.

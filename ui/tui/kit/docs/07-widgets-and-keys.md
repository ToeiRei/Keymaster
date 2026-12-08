# 7. Widgets and keys

Package `kit/widget` holds reusable leaf components. Package `kit/keys` holds
the shared key bindings they and the pages use.

## KeyHelp

```go
help := widget.NewKeyHelp()
help.Toggle() // switch between short and full view
```

Shows `App.Help()`, the bindings that act right now (see
[4. Input and focus](04-input-and-focus.md#key-help)). Place it anywhere,
typically in a footer with `layout.Fit()`.

- **Short** (default): one line, entries separated by `•`, cut with `…` when
  the width runs out.
- **Full** (`Expanded = true`): one column per help group, most specific
  group first. Groups that do not fit the width are left out.
- **Clickable**: clicking an entry runs its binding like the key would. This
  needs the help to be placed with `c.RenderAt`.
- It does not take keys itself, so clicking it does not steal focus.

The app usually toggles it through a fallback binding on `?`.

## Buttons

A row of buttons, used for popup answers.

```go
b := widget.NewButtons(
    widget.Button{Label: i18n.Text("popup.ok"), Keys: []key.Binding{keys.Close()}, Dismiss: true,
        Press: func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }},
)
```

| Field            | Meaning                                                                  |
| ---------------- | ------------------------------------------------------------------------ |
| `Button.Label`   | `fmt.Stringer`, resolved at render                                       |
| `Button.Keys`    | extra keys that press this button directly, wherever focus is in the row |
| `Button.Dismiss` | a click beside the popup presses this button (via its `Keys`)            |
| `Button.Press`   | the action; `nil` makes the button inert                                 |
| `Buttons.Focus`  | index of the focused button                                              |
| `Buttons.Center` | centre the row (default `true` from `NewButtons`)                        |

Keys: `enter` presses the focused button. With more than one button,
`→`/`tab` and `←`/`shift+tab` move focus, wrapping around. A click presses
the button under the pointer. The focused button is highlighted only while
the row is on the focus path.

`Dismiss` works through the button's `Keys`: give a dismissable button at
least one key (usually `esc`).

## List

```go
l := widget.NewList(items, func(it Item) string { return it.Name },
    func(c *kit.Ctx, it Item) tea.Cmd { /* selected */ return nil })
```

A scrollable single-choice list of any type `T`.

| Field      | Meaning                        |
| ---------- | ------------------------------ |
| `Items`    | the entries; assign freely     |
| `Label`    | text per entry                 |
| `Cursor`   | index of the highlighted entry |
| `OnSelect` | runs on `enter` or click       |

Keys: `↑`/`k`, `↓`/`j`, `enter` (select). `g`/`home` and `G`/`end` work but
are hidden in help. The wheel moves the cursor. A click moves the cursor
**and** selects. The list scrolls to keep the cursor visible. The cursor row
uses `Styles.Selected` while focused and `Styles.SelectedParent` otherwise.

## Table

```go
t := widget.NewTable(
    widget.Column[User]{Title: i18n.Text("col.name"), Value: func(u User) string { return u.Name }},
    widget.Column[User]{Title: i18n.Text("col.id"), Width: 6, Value: func(u User) string { return u.ID }},
)
t.SetRows(users)
u, ok := t.Selected()
```

A table with a header line and a cursor.

| Field / method              | Meaning                                                                   |
| --------------------------- | ------------------------------------------------------------------------- |
| `Column.Title`              | header text (`fmt.Stringer`)                                              |
| `Column.Width`              | fixed width; `0` shares the remaining width evenly with other `0` columns |
| `Column.Value`              | cell text per row; truncated with `…`                                     |
| `Columns`, `Rows`, `Cursor` | data and cursor                                                           |
| `SetRows(rows)`             | replace rows, keep the cursor in range                                    |
| `Selected()`                | the row under the cursor, `false` if there is none                        |

Keys: `↑`/`k`, `↓`/`j`; hidden: `b`/`pgup`, `f`/`pgdown`/`space` (one page),
`g`/`home`, `G`/`end`. Half-page keys are left out on purpose, because `d`
would collide with "duplicate" in crud lists. The wheel moves the cursor. A
click moves the cursor but does not trigger anything: actions belong to the
page that owns the table (see `ui/tui/next/crud`).

## Spinner

```go
s := widget.NewSpinner(spinner.Dot) // charm.land/bubbles/v2/spinner
```

Animates while mounted, in the theme's accent color. It starts ticking in
`Mount`. Ticks are broadcasts, and an unmounted spinner no longer receives
them, so it stops by itself.

## ProgressBar

```go
p := widget.NewProgressBar() // MaxWidth 40
p.Percent = 0.42
```

Draws `Percent` (0..1) in the accent color, at most `MaxWidth` columns wide
(`MaxWidth <= 0` uses the full width).

## Wrapping a bubbles component

`Spinner` shows the pattern for using a `charm.land/bubbles/v2` model inside a
component:

- keep the model as a field;
- start it (`Tick`, `Focus`, ...) in `Mount` or `Focused`;
- forward `Handle` messages to the model's `Update`. Bubbles messages carry
  their own ids, so broadcasts reach the right instance;
- forward keys from `HandleKey`, and only the ones the model needs (see
  `form.Text`). Return `false` for the others so they bubble up;
- apply the theme in `Render` from `c.Theme()`.

## Shared keys (`kit/keys`)

Every function returns a fresh `key.Binding` whose help text is translated
when the function is called. Since `Bindings` runs on every render, help
follows a language switch immediately.

| Function                   | Keys                     | Help id                    |
| -------------------------- | ------------------------ | -------------------------- |
| `Quit`                     | `q`                      | `keys.quit`                |
| `ForceQuit`                | `ctrl+c`                 | `keys.quit`                |
| `Exit`                     | `esc`                    | `keys.exit`                |
| `Close`                    | `esc`                    | `keys.close`               |
| `Back`                     | `esc`                    | `keys.back`                |
| `Cancel`                   | `esc`                    | `keys.cancel`              |
| `Help`                     | `?`                      | `keys.help`                |
| `Next`                     | `tab`                    | `keys.next`                |
| `NextEnter`                | `enter`                  | `keys.next`                |
| `Prev`                     | `shift+tab`              | `keys.previous`            |
| `Up` / `Down`              | `k`,`up` / `j`,`down`    | `keys.up` / `keys.down`    |
| `LineUp` / `LineDown`      | `up`,`k` / `down`,`j`    | `keys.up` / `keys.down`    |
| `Left` / `Right`           | `left` / `right`         | `keys.left` / `keys.right` |
| `UpArrow` / `DownArrow`    | `up` / `down` only       | `keys.up` / `keys.down`    |
| `LeftArrow` / `RightArrow` | `left` / `right` only    | `keys.left` / `keys.right` |
| `LeftBack`                 | `left`,`backspace`,`esc` | `keys.back`                |
| `RightOpen`                | `right`,`enter`          | `keys.open`                |
| `Open`                     | `enter`                  | `keys.open`                |
| `PageUp`                   | `b`,`pgup`               | `keys.page_up`             |
| `PageDown`                 | `f`,`pgdown`,`space`     | `keys.page_down`           |
| `HalfPageUp`               | `u`,`ctrl+u`             | `keys.half_page_up`        |
| `HalfPageDown`             | `d`,`ctrl+d`             | `keys.half_page_down`      |
| `GotoTop`                  | `home`,`g`               | `keys.goto_start`          |
| `GotoBottom`               | `end`,`G`                | `keys.goto_end`            |
| `Submit`                   | `enter`                  | `keys.submit`              |
| `Select`                   | `enter`                  | `keys.select`              |
| `Save`                     | `ctrl+s`                 | `keys.save`                |
| `SaveCreate`               | `ctrl+s`                 | `keys.create`              |
| `Create`                   | `a`,`ctrl+n`             | `keys.add_new`             |
| `Edit`                     | `e`,`enter`              | `keys.edit`                |
| `Duplicate`                | `d`                      | `keys.duplicate`           |
| `Delete`                   | `delete`                 | `keys.delete`              |
| `Reload`                   | `r`                      | `keys.reload`              |
| `Search`                   | `/`                      | `keys.search`              |

To adjust a shared binding, derive from it instead of copying text, for
example `key.WithHelp("→/tab", keys.Next().Help().Desc)`.

---

Previous: [6. Layout](06-layout.md) · Next: [8. Forms](08-forms.md)

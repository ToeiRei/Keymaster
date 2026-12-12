# 7. Widgets and keys

Package `kit/widget` holds reusable leaf components. Package `kit/keys` holds
the shared key bindings they and the pages use.

## Disabling

`Buttons`, `Chips`, `List`, `MultiList` and `Table` embed `kit.Disableable`:
set `Disabled = true` and the widget takes no keys or mouse input and shows
no focus (see [Disabler](03-components.md#disabler)). Lists and tables draw
their rows in `Styles.Muted`; a `MultiList` keeps showing its selection.
Disabling a container (a page, a form) disables the widgets inside it too.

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
    widget.Button{Label: i18n.Text("popup.ok"), Keys: []key.Binding{keys.Close()}, ClickOutside: true,
        Press: func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }},
)
```

| Field                 | Meaning                                                                  |
| --------------------- | ------------------------------------------------------------------------ |
| `Button.Label`        | `fmt.Stringer`, resolved at render                                       |
| `Button.Keys`         | extra keys that press this button directly, wherever focus is in the row |
| `Button.ClickOutside` | a click outside the popup presses this button (via its `Keys`)           |
| `Button.Press`        | the action; `nil` makes the button inert                                 |
| `Button.Disabled`     | skipped by the arrow keys, not pressed by `enter`, its keys or a click   |
| `Buttons.Focus`       | index of the focused button                                              |
| `Buttons.Center`      | centre the row (default `true` from `NewButtons`)                        |

Keys: `enter` presses the focused button. With more than one button,
`→`/`tab` and `←`/`shift+tab` move focus, wrapping around. A click presses
the button under the pointer. The focused button is highlighted only while
the row is on the focus path.

`ClickOutside` works through the button's `Keys`: give such a button at
least one key (usually `esc`).

A disabled button is drawn in `Styles.Muted`. `Buttons.Disabled` disables
the whole row.

## Chips

A row of small labels (chips) that wraps onto further lines, e.g. tags or
active filters.

```go
ch := widget.NewChips(tags, func(s string) string { return s })
ch.Edit = func(c *kit.Ctx, i int) tea.Cmd { /* edit ch.Items[i] */ return nil }
```

| Field       | Meaning                                                               |
| ----------- | --------------------------------------------------------------------- |
| `Items`     | the chips; assign freely                                              |
| `Label`     | text per chip                                                         |
| `Cursor`    | index of the highlighted chip                                         |
| `Removable` | `del`/`backspace` and a click on `×` remove (default from `NewChips`) |
| `Edit`      | runs on `enter` or a click on the highlighted chip                    |
| `OnChange`  | runs after a chip was removed                                         |

The chip under the cursor uses `Styles.ChipFocused` and shows a `×` while
focused; the others use `Styles.Chip`. Keys: `←`/`→` move, `del` removes,
`enter` edits. A click selects a chip, a second click edits it.

Elements that embed chips use `View(c, w, highlight, tail)` (the tail, e.g.
an input or a `[+]`, follows the last chip), `Hit`, `Move`, `RemoveAt` and
`Lit` instead of the component methods. See `form.Chips` and `form.Tags`.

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

## MultiList

```go
l := widget.NewMultiList(items, func(it Item) string { return it.Name },
    func(c *kit.Ctx, sel []Item) tea.Cmd { /* selected */ return nil })
```

A scrollable list with multiselect, as in file managers. It starts with
nothing selected.

| Field / method                    | Meaning                            |
| --------------------------------- | ---------------------------------- |
| `Items`, `Label`, `Cursor`        | as in `List`                       |
| `OnSelect`                        | runs on `enter` or a double click  |
| `SetItems(items)`                 | replace items, clear the selection |
| `Selected()`, `SelectedIndexes()` | the selection in list order        |
| `IsSelected`, `SetSelected`       | read or set one entry              |
| `SelectAll()`, `ClearSelection()` | all or nothing                     |

Every input is a **click** on an entry with the same modifiers:

| Click      | Effect                                                        |
| ---------- | ------------------------------------------------------------- |
| plain      | select only the entry, set the anchor there                   |
| ctrl       | toggle the entry, set the anchor there                        |
| shift      | select anchor..entry, drop everything else                    |
| ctrl+shift | anchor..entry plus the selection from when the anchor was set |

The **anchor** is where the last plain or ctrl click happened. Shift ranges
always run from the anchor, so `shift+↓ ↓ ↑` grows and shrinks one range,
and repeated ctrl+shift clicks move the end of the added range.

Keys map onto clicks:

| Keys                                       | Click                                   |
| ------------------------------------------ | --------------------------------------- |
| arrows, `home end pgup pgdown`, `jk gG bf` | on the target entry                     |
| `shift+`, `ctrl+shift+` arrows/home/end/pg | on the target entry, with the modifiers |
| `ctrl+` arrows/home/end/pg                 | none: moves the cursor only             |
| `ctrl+enter`, `space`                      | ctrl click on the cursor                |
| `ctrl+shift+enter`, `shift+space`          | ctrl+shift click on the cursor          |
| `shift+enter`                              | shift click on the cursor               |
| `ctrl+a`                                   | select all                              |
| `enter`                                    | `OnSelect` with the selection           |

With the mouse, a drag extends like shift (ctrl+shift when the drag started
with ctrl), a plain double click selects only that entry and runs
`OnSelect`, and the wheel moves the cursor only.

To build several ranges from the keyboard: `space` at the start, `ctrl+`
arrows to the end, `ctrl+shift+enter`. Windows Terminal takes
`ctrl+shift+` and `alt+shift+` arrows for scrolling and panes, so this way
needs shift only on the last key.

Help shows `↑`/`↓`, `shift+↑/↓`, `space`, `ctrl+shift+enter`, `ctrl+a` and
`enter`. The cursor row is marked with `›` while focused; selected rows use
`Styles.Selected` while focused and `Styles.SelectedParent` otherwise.

Terminal limits: without the enhanced keyboard protocol `ctrl+enter` and
`shift+enter` arrive as `enter`, and some terminals (e.g. Windows Terminal)
keep shift+click for their own text selection. A drag is only seen while
the pointer is over the list; there is no auto-scroll.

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
| `Toggle`                   | `space`                  | `keys.toggle`              |
| `SelectAll`                | `ctrl+a`                 | `keys.select_all`          |
| `Extend`                   | `shift+up`,`shift+down`  | `keys.extend`              |
| `ExtendAdd`                | `ctrl+shift+enter`       | `keys.extend_add`          |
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

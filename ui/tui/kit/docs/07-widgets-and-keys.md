<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 7. Widgets and keys

Package `kit/widget` holds reusable leaf components. Package `kit/keys` holds
the shared key bindings they and the pages use. The composite form widget
lives in `kit/widget/form` and has its own chapter, [8. Forms](08-forms.md).

## Disabling

`Buttons`, `Chips`, `List` and `Table` embed `kit.Disableable`:
set `Disabled = true` and the widget takes no keys or mouse input and shows
no focus (see [Disabler](03-components.md#disabler)). Lists and tables draw
their rows in `Styles.Muted` and keep showing their checkboxes.
Disabling a container (a page, a form) disables the widgets inside it too.

## KeyHelp

```go
help := widget.NewKeyHelp()
kit.WithFallback(func(*kit.Ctx) []kit.Binding { return []kit.Binding{help.Binding()} })
```

Shows `App.Help()`, the bindings that act right now (see
[4. Input and focus](04-input-and-focus.md#key-help)). Place it anywhere,
typically in a footer with `layout.Fit()`.

- **Short** (default): one line, entries separated by `•`, cut with `…` when
  the width runs out. The entry for `KeyHelp.Key` (default `?`) always comes
  last.
- **Full** (`Expanded = true`): all entries in their order, filled into
  columns top to bottom, left to right, with as few rows as the width allows.
  Keys are aligned per column.
- **Popup**: below `widget.KeyHelpPopupBelow` (80) window columns, `Toggle`
  opens a fullscreen list instead of expanding. `enter` or a click runs an
  entry and closes the list; `esc` or the help key closes it.
- **Clickable**: clicking an entry runs its binding like the key would. This
  needs the help to be placed with `c.RenderAt`.
- It does not take keys itself, so clicking it does not steal focus.

`Binding()` returns the toggle binding on `Key`; `Toggle(c)` collapses the
full view or closes the popup, otherwise expands or opens it.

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

A disabled button is drawn in `Styles.ButtonDisabled`. `Buttons.Disabled` disables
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
| `Style`     | optional style per chip, e.g. a color per tag; the cursor still shows |

The chip under the cursor uses `Styles.ChipFocused` and shows a `×` while
focused; the others use `Styles.Chip`. Keys: `←`/`→` move, `del` removes,
`enter` edits. A click selects a chip, a second click edits it.

Elements that embed chips use `View(c, w, highlight, tail)` (the tail, e.g.
an input or a `[+]`, follows the last chip), `Hit`, `Move`, `RemoveAt` and
`Lit` instead of the component methods. See `form.Chips` and `form.Tags`.

## List and Table

```go
l := widget.NewList(items, func(it Item) string { return it.Name },
    func(c *kit.Ctx, picked []Item) tea.Cmd { /* activated */ return nil })

t := widget.NewTable(
    widget.Column[User]{Title: i18n.Text("col.name"), Value: func(u User) string { return u.Name }},
    widget.Column[User]{Title: i18n.Text("col.id"), Size: layout.Fit().Shrink(), Value: func(u User) string { return u.ID }},
)
t.SetItems(users)
```

A column's `Size` is a [layout size](06-layout.md#sizes) along the row:
`Fit` measures the title and every value, `Grow` takes free space, `Shrink`
gives way when the columns do not fit. An unset size is
`widget.AutoWidth()`, `Fit().Grow(1).Shrink()`. Cells are truncated with
`…`. Columns are measured over the items of `SetItems`, or of
`Measure(items)`; `Show(items)` shows a subset, e.g. a search result, and
keeps the widths.

`List` and `Table` share one engine: items of any type `T` as scrollable
rows with a cursor, optional checkboxes and optional groups. The list draws
`Label`, the table draws `Columns` under a header line. Only the visible
rows are drawn, so many items are fine.

Two independent switches give the modes:

| `Multi(on)` | `OnActivate(fn)` | Mode                                                         |
| ----------- | ---------------- | ------------------------------------------------------------ |
| `false`     | set              | single: `enter` or a click activates the item (one item)     |
| `false`     | `nil`            | read-only: the cursor moves, nothing fires                   |
| `true`      | set              | multiselect with checkboxes, `enter` activates the checked   |
| `true`      | `nil`            | checkboxes only; the owner reads `Checked()` for its actions |

| Field / method                    | Meaning                                                          |
| --------------------------------- | ---------------------------------------------------------------- |
| `SetItems(items)`, `Items()`      | replace or read the items                                        |
| `Show(items)`                     | show a subset, e.g. a search result; a table keeps its widths    |
| `Rows()`                          | lines the items take, group rows included                        |
| `Multi(on)`, `IsMulti()`          | checkbox column on the left; may be switched at runtime          |
| `OnActivate(fn)`                  | the action, `fn(c, items)`; same signature in every mode         |
| `ID(fn)`                          | optional; keeps checks and the cursor across `SetItems`/`Show`   |
| `Groups(levels...)`               | group levels, outermost first (see below)                        |
| `Disable(on)`                     | like setting `Disabled`                                          |
| `Scroll(mode)`                    | where the cursor stays when not all rows fit (see below)         |
| `Typing(on)`                      | leave `j`, `k`, `g`, `space`, ... to a parent that types         |
| `Current()`, `SetCursor(i)`       | the item under the cursor (`false` on a group row), move to item |
| `CurrentItems()`                  | items of the cursor row: its item, or a group's items once       |
| `Checked()`, `CheckedCount()`     | checked items, each once, in tree order                          |
| `IsChecked`, `SetChecked`         | read or set one item by index                                    |
| `CheckAll()`, `ClearChecked()`    | all or nothing                                                   |
| `SetCollapsed(on, path...)`       | collapse a group by its keys, one per level                      |
| `Label` (List), `Columns` (Table) | what a row shows                                                 |
| `SortBy(col, dir)`, `Sorted()`    | Table: sort by a column with `Compare`; `-1`/`SortNone` unsorts  |

`Multi`, `OnActivate`, `ID`, `Groups`, `Scroll`, `Typing`, `Disable` and
`SortBy` are chain methods that return the `*List` or `*Table`:

```go
t := widget.NewTable(columns...).Multi(true).OnActivate(deploy).Groups(byEnv)
```

`Column.Cell(st, item)`, when set, draws a cell styled, e.g. tags as colored
chips; search, sorting and `CompareText` keep using the plain `Value`. A
highlighted row keeps the chip's own colors and goes on highlighting after
it. Leave chips in cells unpadded, so they start under the column title:

```go
widget.Column[Host]{Title: i18n.Text("col.tags"), Value: tagText, Compare: widget.CompareText(tagText),
    Cell: func(st *theme.Styles, h Host) string { return st.ColorChip("blue").Render(h.Tag) }}
```

A column with `Compare` is sortable; `widget.CompareBy(key)`,
`widget.CompareText(text)` (case-insensitive) and `widget.CompareBool(flag)`
(false first) build one. `widget.TextColumn(title, size, text)` and
`widget.CountColumn(title, n)` build a sortable text or number column. A sortable column is
unsorted, ascending (`▲`) or descending (`▼`); at most one is sorted. A click
on its header goes unsorted → ascending → descending → unsorted. `s` sorts
ascending by the next sortable column and, after the last, unsorts; `S` does
the same descending. A column sorted the other way first just turns. Items are sorted within their groups, the groups
keep their order. The sort survives `SetItems`; `Items()` and item indices
stay in data order. `s` and `S` are `Minor`: the key help lists them only when expanded.

Keys: `↑`/`k`, `↓`/`j`; hidden: `b`/`pgup`, `f`/`pgdown` (one page;
`space` stays free for the page), `g`/`home`, `G`/`end`. The wheel moves the
cursor. Without `OnActivate`, `enter` and a click on an item only move the
cursor, so a page can bind `enter` itself (see `ui/tui/kit/widget/crud`).

### Scrolling

Only the visible rows are drawn. When there are more rows than lines, the
scroll mode decides where the cursor stays:

| Mode              | Effect                                                              |
| ----------------- | ------------------------------------------------------------------- |
| `ScrollEdge()`    | default: scroll as little as possible, the cursor stops at the edge |
| `ScrollMargin(n)` | keep `n` rows above and below the cursor visible                    |
| `ScrollCenter()`  | keep the cursor in the middle, except near the ends                 |
| `ScrollPaged()`   | turn whole pages when the cursor leaves the view                    |

```go
widget.NewList(items, label, open).Scroll(widget.ScrollCenter())
```

A margin larger than half the height centres the cursor. The mode can be
changed at any time; the multiselect demo cycles them with `ctrl+o`.

### Multiselect

| Input                   | Effect                                                     |
| ----------------------- | ---------------------------------------------------------- |
| click on a box, `space` | toggle the row (a group: all its items)                    |
| drag starting on a box  | the rows up to the pointer get the state the first box got |
| click on a title        | activate only that row (a group: all its items)            |
| `ctrl+a`                | check all; if all are checked, clear                       |
| `enter`                 | activate the checked items, or the cursor row if none is   |

A click on a title does not change the checks, and a drag that starts on a
title does nothing beyond that click. Moving a drag back restores the rows
it leaves to their state from before the drag. A drag is only seen while
the pointer is over the rows; there is no auto-scroll.

### Groups

```go
byEnv := func(h Host) []widget.GroupKey {
    return []widget.GroupKey{{Key: h.Env, Title: i18n.RawText(h.Env)}}
}
l.Groups(byEnv, byRole) // environment, then role
```

```
[-] ▾ Prod
[-] │ ▾ web
[x] │ │ web-1
[ ] │ │ web-2
[ ] ▾ No environment
[ ] │ ▾ untagged
[ ] │ │ build
```

A `Group[T]` returns the groups of an item on one level: at least one, or
`SetItems`/`Groups` panics. Items without a natural group go into one of
your own, such as "untagged". Several groups put the item in each of them
(the paths multiply over levels). The first title seen for a key wins.
Groups appear in the order of their first item; items keep their order, so
sort them first for another order.

A title that implements `widget.Styled` (`String()` plus
`Styled(st *theme.Styles) string`) is drawn styled, e.g. as a colored chip.

A key with `Under` set belongs only below the group of that key on the level
above: grouping tags by the part before `:`, then by the whole tag, gives
`os:debian` `Under: "os"`, so it does not also appear under `site`. An item
that gets no group on a level, because none of its keys fits under its
parent, panics.

- Checked state belongs to the item: all its rows show the same box, and
  everything that collects items (activation, `Checked()`, groups, drags)
  handles each item once.
- A group row shows `[-]` while only some of its items are checked; its box
  checks or clears all of them.
- `▾`/`▸` collapse and expand: click it, `←` (collapse, or go to the parent
  group), `→` (expand). Without an action on groups (single, read-only)
  `enter` or a click on a group row toggles it as well. Collapsing is only
  visual: a collapsed group still stands for all its items. The state is
  kept per group path across `SetItems`.
- A table draws no tree: the highlight of a group row spans the width,
  nested groups indent their title, items keep their columns.

The box is drawn by `widget.Check` (`CheckOff`, `CheckOn`, `CheckPartial`,
`Box()`), which `form.Checkbox` uses too.

The cursor row uses `Styles.Selected` while focused and
`Styles.SelectedParent` otherwise; tree lines use `Styles.Muted`.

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

| Function                   | Keys                               | Help id                         |
| -------------------------- | ---------------------------------- | ------------------------------- |
| `Quit`                     | `q`                                | `keys.quit`                     |
| `ForceQuit`                | `ctrl+c`                           | `keys.quit`                     |
| `Exit`                     | `esc`                              | `keys.exit`                     |
| `Close`                    | `esc`                              | `keys.close`                    |
| `Back`                     | `esc`                              | `keys.back`                     |
| `Cancel`                   | `esc`                              | `keys.cancel`                   |
| `Help`                     | `?`                                | `keys.help`                     |
| `Next`                     | `tab`                              | `keys.next`                     |
| `NextEnter`                | `enter`                            | `keys.next`                     |
| `Prev`                     | `shift+tab`                        | `keys.previous`                 |
| `NextInRow` / `PrevInRow`  | `right`,`tab` / `left`,`shift+tab` | `keys.next` / `keys.previous`   |
| `Up` / `Down`              | `k`,`up` / `j`,`down`              | `keys.up` / `keys.down`         |
| `LineUp` / `LineDown`      | `up`,`k` / `down`,`j`              | `keys.up` / `keys.down`         |
| `Left` / `Right`           | `left` / `right`                   | `keys.left` / `keys.right`      |
| `UpArrow` / `DownArrow`    | `up` / `down` only                 | `keys.up` / `keys.down`         |
| `LeftArrow` / `RightArrow` | `left` / `right` only              | `keys.left` / `keys.right`      |
| `LeftBack`                 | `left`,`backspace`,`esc`           | `keys.back`                     |
| `RightOpen`                | `right`,`enter`                    | `keys.open`                     |
| `Open`                     | `enter`                            | `keys.open`                     |
| `PageUp`                   | `b`,`pgup`                         | `keys.page_up`                  |
| `PageDown`                 | `f`,`pgdown`                       | `keys.page_down`                |
| `HalfPageUp`               | `u`,`ctrl+u`                       | `keys.half_page_up`             |
| `HalfPageDown`             | `d`,`ctrl+d`                       | `keys.half_page_down`           |
| `GotoTop`                  | `home`,`g`                         | `keys.goto_start`               |
| `GotoBottom`               | `end`,`G`                          | `keys.goto_end`                 |
| `Submit`                   | `enter`                            | `keys.submit`                   |
| `Select`                   | `enter`                            | `keys.select`                   |
| `Toggle`                   | `space`                            | `keys.toggle`                   |
| `ToggleEnter`              | `space`,`enter`                    | `keys.toggle`                   |
| `SelectAll`                | `ctrl+a`                           | `keys.select_all`               |
| `Collapse` / `Expand`      | `left` / `right`                   | `keys.collapse` / `keys.expand` |
| `Save`                     | `ctrl+s`                           | `keys.save`                     |
| `SaveCreate`               | `ctrl+s`                           | `keys.create`                   |
| `Create`                   | `a`,`ctrl+n`                       | `keys.add_new`                  |
| `Edit`                     | `e`,`enter`                        | `keys.edit`                     |
| `Duplicate`                | `d`                                | `keys.duplicate`                |
| `Delete`                   | `delete`                           | `keys.delete`                   |
| `Reload`                   | `r`                                | `keys.reload`                   |
| `Search`                   | `/`                                | `keys.search`                   |
| `Options`                  | `o`                                | `keys.options`                  |

To adjust a shared binding, derive from it instead of copying text, for
example `key.WithHelp("↹", keys.Next().Help().Desc)`; add a constructor
here when several places need the same variant.

---

Previous: [6. Layout](06-layout.md) · Next: [8. Forms](08-forms.md)

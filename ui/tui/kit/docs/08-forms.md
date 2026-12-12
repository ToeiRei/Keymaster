# 8. Forms

Package `kit/widget/form` provides `Form[T]`, a composite widget: a
container that lays out input elements in rows, moves focus between them and
maps their values to and from a Go value of type `T`.

## A first form

```go
type Account struct {
    ID       any    `form:"id"`
    Username string `form:"username"`
    Hostname string `form:"hostname"`
    Port     string `form:"port"`
    Active   bool   `form:"active"`
}

f := form.New[Account](
    form.Item("id", form.NewHidden()),
    form.Line(
        form.F("username", form.NewText(i18n.Text("form.username"), i18n.Text("form.username_ph"))),
        form.F("hostname", form.NewText(i18n.Text("form.hostname"), nil)),
    ),
    form.Item("port", form.NewText(i18n.Text("form.port"), i18n.RawText("22"))),
    form.Item("active", form.NewCheckbox(i18n.Text("form.active"))),
    form.Line(
        form.F("cancel", form.NewButton(i18n.Text("form.cancel"), form.Do(form.Cancel), keys.Cancel())),
        form.F("save", form.NewButton(i18n.Text("form.save"), form.Do(form.Submit), keys.Save())),
    ).Aligned(form.Right),
)
f.SetInitial(existing) // fill the fields, remember as "unchanged"
f.OnSubmit = func(c *kit.Ctx, a Account, err error) tea.Cmd { /* save */ return nil }
f.OnCancel = func(c *kit.Ctx) tea.Cmd { /* leave */ return nil }
```

A form is a component: push it on a router as a page, or open it as a popup
with `f.Compact = true` and `c.Open(f)`.

## Rows and fields

A form is a list of **rows**. Each row holds one or more **fields**, and each
field is an id plus an element.

| Builder                | Result                                                        |
| ---------------------- | ------------------------------------------------------------- |
| `form.Item(id, elem)`  | a row with one field                                          |
| `form.Line(fields...)` | a row with several fields side by side                        |
| `form.F(id, elem)`     | a field for `Line`                                            |
| `field.Grouped()`      | marks the start of a group that a wrapping row keeps together |
| `row.Aligned(align)`   | this row's alignment instead of the form's `Align`            |
| `row.Wrapping()`       | the row continues on further lines when too narrow            |

The builders return plain values: `form.Row{Fields, Align, Wrap}` and
`form.Field{ID, Elem, Group}`, which you may also build directly.

Ids connect elements to data (see [Data mapping](#data-mapping)) and are used
by `Elem(id)`, `FocusID(id)` and `SetValues`. Elements without a value, such
as buttons and labels, still need an id. It just does not appear in the data.

### Widths and alignment

Each element may report a **natural width** (`Sizer.NaturalWidth()`).
Elements without one count as 20 columns where a natural width is needed.

For each row, given the available width:

- **If the natural widths fit**, every element gets its natural width.
  Leftover space goes to elements without a natural width, or, with
  `Stretch`, is shared by all of them.
- **If they do not fit**, the width is shared evenly. With alignments other
  than `Stretch`, elements never grow beyond their natural width, and the
  share a narrow element leaves unused goes to the others.
- Elements reporting a natural width of **0** are hidden: no width, no gap.
- Fields are separated by a 1-column gap.

A row is laid out by a horizontal `layout.Stack` (see
[Layout](06-layout.md#sizes)): sized elements are `Fixed(natural).Shrink()`,
plus `Grow(1)` under `Stretch`, and the others are `Flex(1).Shrink()`.

| `Align`        | Effect of leftover space                          |
| -------------- | ------------------------------------------------- |
| `Stretch`      | fields grow to fill the row (form default)        |
| `Left`         | fields keep their width, packed left              |
| `Center`       | packed and centred                                |
| `Right`        | packed right (typical for button rows)            |
| `SpaceBetween` | first field left, last right, the rest spread out |

**Wrapping rows** (`Wrapping()`) break onto a new line when the next field
(or the whole group starting at a `Grouped()` field) would exceed the width.
`ui/tui/next/crud` uses this for its toolbar: a search field and a group of
buttons that move to a second line together on narrow screens.

**Compact** forms (`f.Compact = true`) use `min(w, f.NaturalWidth())` as
their width, where `NaturalWidth` is the widest row at natural widths. That is
what a popup needs, since popups size to their content.

### Height and scrolling

Each row is as tall as its tallest element (labels above inputs make inputs
two lines). When the rows do not fit, the form scrolls to keep the focused
element's row visible.

## Focus and keys

The form tracks one **active** element, which is its `FocusedChild`. At
creation focus is on the first focusable element (`Focusable() == true`;
labels, spacers, hidden fields and disabled elements are skipped).

Form-wide keys:

| Key                          | Action                                                           |
| ---------------------------- | ---------------------------------------------------------------- |
| `tab`                        | next focusable element (wraps)                                   |
| `shift+tab`                  | previous focusable element (wraps)                               |
| each enabled button's `Keys` | press that button, from anywhere in the form (*global* bindings) |

Elements add their own keys, typically arrows to move between elements (see
the element table). Clicking a focusable element focuses it.

With **`OnEdge`** set, moving past the last or first element calls
`OnEdge(c, form.Next)` or `OnEdge(c, form.Prev)` instead of wrapping. A toolbar
form uses this to hand focus back to the table below it.

Programmatic focus: `f.FocusFirst()`, `f.FocusLast()`, `f.FocusID(id)`.

## Disabling

Every input element and the form itself embed `kit.Disableable` (see
[Disabler](03-components.md#disabler)):

```go
f.Elem("username").(*form.Text).Disabled = true // one field
f.Disabled = true                               // the whole form
```

- A **disabled element** is skipped by `tab`, the arrows and clicks, takes
  no keys and is drawn muted. A disabled button's global keys do nothing.
  If the focused element gets disabled, `tab` moves on from it.
- A **disabled form** takes no input at all: no element keys, no `tab`, no
  global button keys, no clicks. Its keys disappear from the help, and the
  keys of the page around it keep working. Every element is drawn muted.
- Values of disabled elements **stay in `Get()`** and `Changed()`, so a
  field locked while editing (an id, say) still reaches `OnSubmit`.
- Disabling changes no focus state, so the same element is focused again
  when the form or element is enabled.

## Actions

Elements talk to their form through **actions**, found with
`kit.Nearest`, so an element does not need a reference to the form:

| Action        | Effect                                                          |
| ------------- | --------------------------------------------------------------- |
| `form.Next`   | focus the next element (or `OnEdge`)                            |
| `form.Prev`   | focus the previous element (or `OnEdge`)                        |
| `form.Submit` | `OnSubmit(c, data, err)` with the current data                  |
| `form.Cancel` | `OnCancel`, asking `DiscardGuard` first if data changed         |
| `form.Reset`  | reset all elements, asking `DiscardGuard` first if data changed |

| Helper                   | Use                                                                       |
| ------------------------ | ------------------------------------------------------------------------- |
| `form.Act(c, action)`    | run an action on the form `c` belongs to                                  |
| `form.Do(action)`        | a `Press` function for a button, e.g. `form.Do(form.Submit)`              |
| `form.Changed(c)`        | tell the form an element changed by input (runs `OnChange`)               |
| `form.SetValues(c, map)` | set elements by id from anywhere inside the form; unknown ids are ignored |

`form.SetValues` is useful when a popup opened from inside the form fills
fields, for example an import that parses a key and fills the create form.

The same operations exist as methods on the form: `f.Submit(c)`,
`f.Cancel(c)`, `f.Reset(c)`.

## Callbacks and options

| Field            | Purpose                                                                                                                  |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `OnSubmit`       | `func(c, data T, err error) tea.Cmd`; `err` is a mapping error, usually nil                                              |
| `OnCancel`       | runs on cancel; without it cancel does nothing                                                                           |
| `OnReset`        | runs after a reset                                                                                                       |
| `DiscardGuard`   | `func(c, discard func() tea.Cmd) tea.Cmd`; asked before cancel or reset throw away changes; call `discard()` to go ahead |
| `OnChange`       | runs after any element changed its value by input                                                                        |
| `OnEdge`         | runs at the form's ends instead of wrapping, e.g. to leave a toolbar                                                     |
| `ResetToInitial` | reset restores the initial data (default `true`) instead of zero values                                                  |
| `Align`          | default row alignment (default `Stretch`)                                                                                |
| `Compact`        | size to content (for popups)                                                                                             |
| `WindowTitle`    | `fmt.Stringer` used as window title (`Titled`)                                                                           |
| `Disabled`       | disables the whole form (see [Disabling](#disabling))                                                                    |

A typical `DiscardGuard` opens a confirmation popup and calls `discard` only
when the user confirms. `ui/tui/next/crud` exports a reusable one
(`crud.DiscardGuard`). Its "keep editing" choice is the click-outside action, never
"discard".

## Data

| Method               | Meaning                                                                                           |
| -------------------- | ------------------------------------------------------------------------------------------------- |
| `Get() (T, error)`   | current values as `T`                                                                             |
| `Set(data T) error`  | fill elements from `data`                                                                         |
| `SetInitial(data T)` | `Set`, then remember the (normalised) result as the unchanged state                               |
| `Initial() T`        | the remembered state                                                                              |
| `Changed() bool`     | whether `Get()` differs from `Initial()` (`reflect.DeepEqual`); a mapping error counts as changed |
| `Elem(id) Element`   | the element with that id, or nil                                                                  |

`New` remembers the zero state as initial, so a fresh create form is
"unchanged" until the user types.

### Data mapping

`T` is either a **struct with `form` tags** or a **string-keyed map**.

- **Struct:** exported fields with a `form:"id"` tag map to the element with
  that id. `Set` writes every tagged field. `Get` starts from a zero `T`, so
  tagged fields without a matching element stay zero.
- **Map** (e.g. `map[string]string`, `map[string]any`): keys are ids. `Set`
  only touches the keys present in the map. `Get` writes one entry per
  element that has a value.

`T` can also be a pointer to either.

When `Get` writes a value into a field or map value, it converts as follows:

1. If the element's value is assignable, it is used as is.
2. If the target is a string kind, it is formatted with `fmt.Sprint` (an
   `int` becomes `"22"`, not a rune).
3. If Go can convert the type (`int` to `int64`, for example), it is
   converted.
4. Otherwise the value is **dropped** silently. A text field's `"22"` does
   not go into an `int` field. Use string fields in form data and convert
   when saving.

Valueless elements (buttons, labels, spacers) report `nil` and are always
dropped. Maps with runtime-defined keys suit forms whose fields are only
known at runtime, such as connector secrets:
`form.New[map[string]string](...)`.

## Elements

All elements implement `form.Element`, `kit.Component` and (except `Hidden`
and `Spacer`) the key and mouse interfaces they need.

| Element                                       | Value      | Focusable         | Keys (besides `tab`/`shift+tab`)                                                                        |
| --------------------------------------------- | ---------- | ----------------- | ------------------------------------------------------------------------------------------------------- |
| `NewText(label, placeholder)`                 | `string`   | unless `Disabled` | `enter` next (or `OnEnter`), `↓`/`↑` next/prev (hidden), text editing                                   |
| `NewText(...).Password()`                     | `string`   | as `Text`         | masked input                                                                                            |
| `NewTextArea(label, placeholder, minH, maxH)` | `string`   | unless `Disabled` | text editing incl. `enter`; `↑`/`↓` on the first/last line and `←`/`→` at the very start/end leave it   |
| `NewCheckbox(label)` (`Checkbox`)             | `bool`     | unless `Disabled` | `space`/`enter` toggle; arrows next/prev (hidden)                                                       |
| `NewButton(label, press, keys...)`            | none       | unless `Disabled` | `enter` press; arrows next/prev (hidden); `keys` press it from anywhere in the form                     |
| `NewPicker[T](label, open, format)`           | `T`        | unless `Disabled` | `enter` opens the picker; arrows next/prev (hidden)                                                     |
| `NewChips[T](label, format, add)`             | `[]T`      | unless `Disabled` | `[+]`: `enter` adds; on a chip: `←`/`→` move, `del` removes, `enter` edits (`Edit`) or removes          |
| `NewTags(label, placeholder)`                 | `[]string` | unless `Disabled` | `enter` adds the text (empty: next); `backspace` on the empty input or `←` at its start enter the chips |
| `NewLabel(text)`                              | none       | no                | static text, wrapped to the width                                                                       |
| `NewSpacer(height)`                           | none       | no                | see [Known issues](#known-issues)                                                                       |
| `NewHidden()`                                 | any        | no                | invisible; carries a value such as an id                                                                |

All labels and texts are `fmt.Stringer`, resolved at render time. Labels of
inputs are drawn above them, muted, and in the accent color while focused.
Clicking an element focuses it. Clicking a button presses it, a checkbox
toggles, and a picker opens.

### Text and TextArea

- All fields (`Label`, `Placeholder`, `Disabled`, ...) are exported and may
  be changed later; texts are read at render time.
- `Text` wraps a bubbles `textinput`, `TextArea` a bubbles `textarea`. Both
  use the theme's colors.
- As `KeyEater`s they consume only **printable text and their own editing
  keys** (cursor movement, delete, ...). Everything else (`tab`, `esc`,
  `ctrl+s`, `?`) bubbles to the form and app. `left`/`right` move the text
  cursor; only at the start (`left`) or the end (`right`) of the text do they
  move focus to the previous or next element. `Tags` does the same past its
  first chip and at the end of its input.
- Paste goes to the focused text element.
- `Text.OnEnter` replaces "enter moves on". A search field uses it to submit.
- `Text.Width` fixes the natural width. Otherwise it is the largest of label,
  placeholder + 3, value + 4 and 24.
- `TextArea` grows with its content from `MinHeight` to `MaxHeight` lines.
- Both call `form.Changed` whenever the value changes.

### Picker

With a hypothetical `Connector` type and the `choose` popup from
`ui/tui/next`:

```go
form.NewPicker[Connector](i18n.Text("form.connector"),
    func(c *kit.Ctx, current Connector, set func(Connector) tea.Cmd) tea.Cmd {
        choose.Open(c, i18n.Text("form.connector"), all, Connector.Name, indexOf(current), set)
        return nil
    },
    func(v Connector) string { return v.Name() },
)
```

`Open` receives the current value and a `set` function. Call `set` with the
chosen value (from a popup callback, for example); it stores the value and
reports the change. `Format` renders the value.

### Chips and Tags

Both show their values as chips (see `widget.Chips`) and hold a list without
duplicates. An empty list maps to `nil`.

`Chips[T comparable]` ends in `[+]`; `Add` opens a popup and calls `add`
with the picked value. For records hold their ids and look the name up in
`Format`, so the value maps onto an `[]int` or `[]string` field:

```go
hosts := form.NewChips(i18n.Text("form.hosts"), hostName,
    func(c *kit.Ctx, current []int, add func(int) tea.Cmd) tea.Cmd {
        left := slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return slices.Contains(current, id) })
        choose.Open(c, i18n.Text("form.hosts"), left, hostName, 0, add)
        return nil
    })
```

`Add` gets the current values, so the popup can leave them out as above
(adding a value twice is ignored anyway). `Edit` (same shape, with `set`)
runs on `enter` on a chip; without it `enter` removes the chip.

`AddLabel` turns `[+]` into `[ + AddLabel ]`; `EditItem(c, v)` runs `Edit`
for the chip holding `v`. Without `Add` and without values the element shows
`Placeholder` and cannot take focus.

`Tags` is a text input whose entries become chips: `enter` adds the trimmed
text; `enter` or `del` on a highlighted chip removes it, typing returns to the
input. A click on a chip highlights it, a click on its `×` removes it.

### Writing your own element

Implement `form.Element`:

```go
type Element interface {
    kit.Component
    Value() any       // nil = no value (not mapped)
    SetValue(v any)   // ignore values of the wrong type
    Reset()           // back to the zero state
    Focusable() bool
}
```

Optionally:

- `form.Sizer` (`NaturalWidth() int`) for layout; return 0 to hide the
  element;
- `form.Global` (`GlobalBindings() []kit.Binding`) for keys that act from
  anywhere in the form;
- `kit.Keyed`, `kit.KeyEater`, `kit.MouseHandler`, `kit.Focuser` as needed;
- embed `kit.Disableable`, return `!Disabled` from `Focusable`, check
  `Disabled` in `GlobalBindings`, and draw with `c.Disabled()` in mind. The
  runtime keeps keys and mouse away from a disabled element.

Call `form.Changed(c)` after the user changed the value, and use
`form.Act(c, form.Next)` and friends to navigate.

## Known issues

- **`Spacer` renders nothing.** It reports a natural width of 0, which the
  row layout treats as hidden, so the row gets height 0. Until that is fixed,
  use a label holding one space (`form.NewLabel(i18n.RawText(" "))`) for a
  one-line gap. An empty label is hidden for the same reason.

---

Previous: [7. Widgets and keys](07-widgets-and-keys.md) · Next: [9. Theming and i18n](09-theming-and-i18n.md)

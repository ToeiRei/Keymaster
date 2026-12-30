<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 8. Forms

Package `kit/widget/form` provides `Form[T]`, a composite widget: a
container that lays out input elements in rows, moves focus between them and
maps their values to and from a Go value of type `T`.

This chapter shows how to use forms. Two sub-chapters go further:
[8.1 Form structure](08-1-form-structure.md) explains how the package works
inside, and [8.2 Custom elements](08-2-custom-elements.md) shows how to write
and use elements of your own.

## A first form

```go
type Account struct {
    ID       any    `form:"id"`
    Username string `form:"username"`
    Hostname string `form:"hostname"`
    Port     int    `form:"port"`
    Active   bool   `form:"active"`
}

f := form.New[Account](
    form.NewHidden("id"),
    form.Row(
        form.NewText("username", i18n.Text("form.username")).Required().Placeholder(i18n.Text("form.username_ph")),
        form.NewText("hostname", i18n.Text("form.hostname")),
    ),
    form.NewNumber("port", i18n.Text("form.port")).Range(1, 65535),
    form.NewCheckbox("active", i18n.Text("form.active")),
    form.Row(
        form.NewButton(i18n.Text("form.cancel"), form.Do(form.Cancel), keys.Cancel()),
        form.NewButton(i18n.Text("form.save"), form.Do(form.Submit), keys.Save()),
    ).Right(),
).SetInitial(existing). // fill the fields, remember as "unchanged"
    OnSubmit(func(c *kit.Ctx, a Account, err error) tea.Cmd { /* save */ return nil }).
    OnCancel(func(c *kit.Ctx) tea.Cmd { /* leave */ return nil })
```

A form is a component: push it on a router as a page, or open it as a popup
with `.Compact()` and `c.Open(f)`.

Configuration is fluent throughout: constructors take what an element cannot
do without, everything optional is a chain method that returns the concrete
type (`*form.Number`, `*form.Form[Account]`, ...), so you can keep a
reference and still configure inline.

## Rows and ids

`form.New` takes **parts**. Every element is a part of its own and fills a
row alone; `form.Row` puts several elements side by side.

| Builder                                                             | Result                                             |
| ------------------------------------------------------------------- | -------------------------------------------------- |
| `elem`                                                              | a row with that element                            |
| `form.Row(elems...)`                                                | a row with several elements side by side           |
| `.Group(elems...)`                                                  | appends a group that a wrapping row keeps together |
| `.Wrapping()`                                                       | the row continues on further lines when too narrow |
| `.Align(a)`                                                         | this row's alignment instead of the form's `Align` |
| `.Stretch()`, `.Left()`, `.Center()`, `.Right()`, `.SpaceBetween()` | shortcuts for `.Align(...)`                        |

A part is anything with `Elements() []form.Element`. An element of your own
that does not embed `form.Base` goes in through `form.Row(e)`.

Elements with a value take their **id** as the first constructor argument.
Ids connect elements to data (see [Data mapping](#data-mapping)) and are used
by `Elem(id)`, `FocusID(id)`, `SetError(id, ...)` and `SetValues`. Buttons,
labels, headings, separators and spacers have no id.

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

**Wrapping rows** (`Wrapping()`) break onto a new line when the next element
(or the whole group added with `Group`) would exceed the width.
`ui/tui/kit/widget/crud` uses this for its toolbar,
`form.Row(buttons...).Group(search, filters).Left().Wrapping()`: search and
filters move to a second line together on narrow screens.

**Compact** forms (`.Compact()`) use `min(w, f.NaturalWidth())` as
their width, where `NaturalWidth` is the widest row at natural widths. That is
what a popup needs, since popups size to their content.

### Height and scrolling

Each row is as tall as its tallest element (labels above inputs make inputs
two lines). When the rows do not fit, the form scrolls to keep the focused
element's row visible. `.Scroll(mode)` takes the same modes as List and Table
(see [Scrolling](07-widgets-and-keys.md#scrolling)): `widget.ScrollEdge()`
(default), `ScrollMargin(n)`, `ScrollCenter()` or `ScrollPaged()`.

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
the element table). Clicking a focusable element focuses it. The mouse
wheel moves focus like `tab` and `shift+tab`, but stops at the ends: it
neither wraps nor calls `OnEdge`, so an outer view can scroll on. A focused
`Number` under the pointer takes the wheel for itself.

With **`OnEdge`** set, moving past the last or first element calls
`OnEdge(c, form.Next)` or `OnEdge(c, form.Prev)` instead of wrapping. A toolbar
form uses this to hand focus back to the table below it.

Programmatic focus: `f.FocusFirst()`, `f.FocusLast()`, `f.FocusID(id)`.

## Disabling

Every input element and the form itself embed `kit.Disableable` (see
[Disabler](03-components.md#disabler)):

```go
form.NewText("id", label).Disable(true)          // at construction
f.Elem("username").(*form.Text).Disabled = true  // later, one field
f.Disabled = true                                // the whole form
```

- A **disabled element** is skipped by `tab`, the arrows and clicks, takes
  no keys and is drawn dimmed. A disabled button's global keys do nothing.
  If the focused element gets disabled, `tab` moves on from it.
- A **disabled form** takes no input at all: no element keys, no `tab`, no
  global button keys, no clicks. Its keys disappear from the help, and the
  keys of the page around it keep working. Every element is drawn dimmed.
- Values of disabled elements **stay in `Get()`** and `Changed()`, so a
  field locked while editing (an id, say) still reaches `OnSubmit`.

`Hide(on)` takes an element out of the form instead, e.g. the fields a
choice does not need: a hidden element takes no space (an empty row
disappears), no focus and no validation, so `Required()` does not block
submit. Its value stays in `Get()`. Toggle it from `OnChange`.
- Disabling changes no focus state, so the same element is focused again
  when the form or element is enabled.

## Validation, hints and errors

Input elements embed `form.Base[E, V]`, which adds a label, a hint, an error
line and validation. `E` is the element type the chain methods return, `V`
its value type:

```go
form.NewText("username", i18n.Text("form.username")).
    Required().                          // label gets " *"
    Hint(i18n.Text("form.username_hint")). // muted line below
    Validate(func(s string) error {      // typed: V is string
        if strings.ContainsRune(s, ' ') {
            return i18n.NewError("form.no_spaces")
        }
        return nil
    })
```

| Method                    | Meaning                                            |
| ------------------------- | -------------------------------------------------- |
| label (constructor)       | drawn above the input (a checkbox draws it inline) |
| `Hint(s)`                 | muted line below the input while it has no error   |
| `Required()`              | an empty value fails with `form.ErrRequired`       |
| `Validate(func(V) error)` | checks a non-empty value                           |
| `Disable(on)`, `Hide(on)` | see [Disabling](#disabling)                        |
| `ID()`, `Err()`           | the id, and the error shown below the input or nil |

An element is **empty** when it implements `form.Emptier` and says so, or
else when its value is nil, zero or of length 0. Elements with rules of their
own (a half filled template, a number out of range) implement
`form.Checker`. The checks run in this order: disabled elements pass; empty
fails only if `Required`; `Check()`; `Validate`.

When the checks run:

- **`Submit`** checks every element. If one fails, the errors are shown,
  focus goes to the first invalid element and `OnSubmit` is not called.
- **Leaving** an element that was changed by input checks it.
- An element **showing an error** is checked again on each change, so the
  error disappears as soon as the input is valid.
- `f.Validate()` checks all elements on demand; `f.SetError(id, err)` shows
  an error of your own, for example one the server reported in `OnSubmit`.
- `Reset` clears all errors.

Errors are drawn with `Styles.Error` below the input; use
`i18n.NewError(...)` so they follow the language. The validation errors of
the package are `form.ErrRequired`, `form.ErrIncomplete` and
`form.ErrInvalid`.

## Actions

Elements talk to their form through **actions**, found with
`kit.Nearest`, so an element does not need a reference to the form:

| Action        | Effect                                                          |
| ------------- | --------------------------------------------------------------- |
| `form.Next`   | focus the next element (or `OnEdge`)                            |
| `form.Prev`   | focus the previous element (or `OnEdge`)                        |
| `form.Submit` | validate, then `OnSubmit(c, data, err)` with the current data   |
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

Each option is a chain method on the form that returns `*Form[T]`, e.g.
`form.New[T](...).WindowTitle(t).Compact().OnSubmit(fn)`. Only `Disabled`
is a field, so it can be toggled at runtime.

| Method           | Purpose                                                                                                                  |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `OnSubmit`       | `func(c, data T, err error) tea.Cmd`; `err` is a mapping error, usually nil                                              |
| `OnCancel`       | runs on cancel; without it cancel does nothing                                                                           |
| `OnReset`        | runs after a reset                                                                                                       |
| `DiscardGuard`   | `func(c, discard func() tea.Cmd) tea.Cmd`; asked before cancel or reset throw away changes; call `discard()` to go ahead |
| `OnChange`       | runs after any element changed its value by input                                                                        |
| `OnEdge`         | runs at the form's ends instead of wrapping, e.g. to leave a toolbar                                                     |
| `ResetToInitial` | reset restores the initial data (default `true`) instead of zero values                                                  |
| `Align`          | default row alignment (default `Stretch`)                                                                                |
| `Scroll`         | where the focused row stays when not all rows fit (default `widget.ScrollEdge()`)                                        |
| `Compact`        | size to content (for popups)                                                                                             |
| `WindowTitle`    | `fmt.Stringer` used as window title (`Titled`)                                                                           |
| `Disabled`       | field: disables the whole form (see [Disabling](#disabling))                                                             |

A typical `DiscardGuard` opens a confirmation popup and calls `discard` only
when the user confirms. `ui/tui/kit/widget/crud` exports a reusable one
(`crud.DiscardGuard`). Its "keep editing" choice is the click-outside action, never
"discard".

## Data

| Method               | Meaning                                                                                           |
| -------------------- | ------------------------------------------------------------------------------------------------- |
| `Get() (T, error)`   | current values as `T`                                                                             |
| `Set(data T) error`  | fill elements from `data`                                                                         |
| `SetInitial(data T)` | `Set`, then remember the (normalised) result as the unchanged state; chains                       |
| `Initial() T`        | the remembered state                                                                              |
| `Changed() bool`     | whether `Get()` differs from `Initial()` (`reflect.DeepEqual`); a mapping error counts as changed |
| `Unsaved() bool`     | `Changed()` on a form with a `DiscardGuard` (`kit.Guarded`); routers ask before leaving it         |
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
   not go into an `int` field. Use `NewNumber` for integers, the typed
   elements below for times and addresses, or string fields that you
   convert when saving.

Valueless elements (buttons, labels, spacers) report `nil` and are always
dropped. Maps with runtime-defined keys suit forms whose fields are only
known at runtime, such as connector secrets:
`form.New[map[string]string](...)`.

## Elements

All elements implement `form.Element`, `kit.Component` and (except the
static ones) the key and mouse interfaces they need. Each lives in its own
file in `kit/widget/form`.

Constructors of elements with a value start with `id, label`; the table
leaves those two out. Chain methods besides `Required`, `Hint`, `Validate`
and `Disable` are listed below the table.

| Element                                  | Value        | Focusable         | Keys (besides `tab`/`shift+tab`)                                                                        |
| ---------------------------------------- | ------------ | ----------------- | ------------------------------------------------------------------------------------------------------- |
| `NewText`                                | `string`     | unless `Disabled` | `enter` next (or `OnEnter`), `↓`/`↑` next/prev (hidden), text editing                                   |
| `NewText(...).Password()`                | `string`     | as `Text`         | masked input                                                                                            |
| `NewTextArea`                            | `string`     | unless `Disabled` | text editing incl. `enter`; `↑`/`↓` on the first/last line and `←`/`→` at the very start/end leave it   |
| `NewCheckbox`                            | `bool`       | unless `Disabled` | `space`/`enter` toggle; arrows next/prev (hidden)                                                       |
| `NewButton(label, press, keys...)`       | none         | unless `Disabled` | `enter` press; arrows next/prev (hidden); `keys` press it from anywhere in the form                     |
| `NewPicker[T](open, format)`             | `T`          | unless `Disabled` | `enter` opens the picker; arrows next/prev (hidden)                                                     |
| `NewChips[T](format, add)`               | `[]T`        | unless `Disabled` | `[+]`: `enter` adds; on a chip: `←`/`→` move, `del` removes, `enter` edits (`Edit`) or removes          |
| `NewTags`                                | `[]string`   | unless `Disabled` | `enter` adds the text (empty: next); `backspace` on the empty input or `←` at its start enter the chips |
| `NewTemplate[T](pattern, parse, format)` | `T`          | unless `Disabled` | fills the slots of a fixed pattern, see [Template](#template)                                           |
| `NewTime`, `NewDate`, `NewDateTime`, ... | `time.Time`  | unless `Disabled` | template presets, see [Template](#template)                                                             |
| `NewParsed[T](parse, format)`            | `T`          | unless `Disabled` | as `Text`; `Allow` filters characters                                                                   |
| `NewIPv4`                                | `netip.Addr` | unless `Disabled` | template `ddd.ddd.ddd.ddd`, parts may be typed short                                                    |
| `NewIP`, `NewIPv6`                       | `netip.Addr` | unless `Disabled` | as `Text`, only address characters                                                                      |
| `NewNumber`                              | `int`        | unless `Disabled` | as `Text`, digits and `-`; `shift+↑`/`shift+↓` and the wheel (when focused) step                        |
| `NewRadio[T](options, format)`           | `T`          | unless `Disabled` | arrows along the options select, at the ends they leave; click selects                                  |
| `NewChoice[T](options, format)`          | `T`          | unless `Disabled` | `←`/`→` cycle; `↑`/`↓`/`enter` next/prev (hidden); click on `◂`/`▸`                                     |
| `NewSelect[T](options, format)`          | `T`          | unless `Disabled` | `enter` or a click opens the options in a popup; `↑`/`↓` next/prev (hidden)                             |
| `NewCheckGroup[T](options, format)`      | `[]T`        | unless `Disabled` | arrows along move, at the ends they leave; `space`/`enter` toggle; click toggles                        |
| `NewLabel(text)`                         | none         | no                | static text, wrapped to the width                                                                       |
| `NewHeading(text)`                       | none         | no                | section title (`Styles.SectionTitle`)                                                                   |
| `NewSeparator()`                         | none         | no                | horizontal line across the row                                                                          |
| `NewSpacer(height)`                      | none         | no                | empty lines                                                                                             |
| `NewHidden(id)`                          | any          | no                | invisible; carries a value such as an id                                                                |

| Element                     | Chain methods                                      |
| --------------------------- | -------------------------------------------------- |
| `Text`                      | `Placeholder`, `Width`, `OnEnter`, `Password`      |
| `Parsed[T]`, `Number`       | as `Text`, plus `Allow`; `Number`: `Range`, `Step` |
| `TextArea`                  | `Placeholder`, `Lines(min, max)`                   |
| `Chips[T]`                  | `Placeholder`, `AddLabel`, `Edit`                  |
| `Tags`                      | `Placeholder`, `Normalize`, `ChipStyle`, `Suggestions`, `Unmatched` |
| `Template[T]`               | `Placeholder`, `Pad`, `PadBlank`                   |
| `Radio[T]`, `CheckGroup[T]` | `Vertical`                                         |
| `Choice[T]`, `Select[T]`    | `Placeholder`                                      |
| `Button`                    | `Disable`                                          |

`Tags.Normalize` rewrites each entered tag or rejects it (the error shows and
the text stays in the input); normalized chips stay sorted. `ChipStyle`
styles each chip, e.g. in the tag's color. `Suggestions` lists known tags
below the input while the user types (prefix matches first): `↓`/`↑` pick
one, `enter` adds the pick or else the typed text, `tab` completes to the
pick or the first one (without suggestions `tab` moves on as usual), a click
adds one. `Unmatched` adds a note such as "new tag" while the text matches
no suggestion.

All labels and texts are `fmt.Stringer`, resolved at render time. Labels of
inputs are drawn above them in bold, and in the accent color while focused.
Every element takes its styles from `form.LookOf(c)`: values stay in the
text color whether focused or not, placeholders and decoration are muted,
and only disabled elements are dimmed.
Clicking an element focuses it. Clicking a button presses it, a checkbox
toggles, and a picker opens.

### Text and TextArea

- Settings are chain methods; `Disabled` stays a field for runtime
  toggling. Texts are read at render time.
- `Text` wraps a bubbles `textinput`, `TextArea` a bubbles `textarea`. Both
  use the theme's colors.
- As `KeyEater`s they consume only **printable text and their own editing
  keys** (cursor movement, delete, ...). Everything else (`tab`, `esc`,
  `ctrl+s`, `?`) bubbles to the form and app. `left`/`right` move the text
  cursor; only at the start (`left`) or the end (`right`) of the text do they
  move focus to the previous or next element. `Tags` does the same past its
  first chip and at the end of its input.
- Paste goes to the focused text element.
- `OnEnter(fn)` replaces "enter moves on". A search field uses it to submit.
- `Width(n)` fixes the natural width. Otherwise it is the largest of label,
  placeholder + 3, value + 4 and 24.
- `TextArea` grows with its content between `Lines(min, max)` lines (default 2 to 5).
- Both call `form.Changed` whenever the value changes.

### Template

A template is a text input with a fixed pattern. The user fills only the
slots, the literals are skipped:

| Pattern char | Slot accepts                  |
| ------------ | ----------------------------- |
| `d`          | a digit                       |
| `a`          | a letter                      |
| `x`          | a letter or a digit           |
| `h`          | a hex digit                   |
| `*`          | any printable character       |
| `\`          | makes the next char a literal |

Every other character is a literal. Typing fills the slot at the cursor and
moves past literals; typing a literal jumps past it, and a partly typed
number before it is padded (`9:` gives `09:`). `backspace`, `del`,
`home`/`end` and `ctrl+u` (clear) edit; `←`/`→` move between slots and
leave the element at its ends. Characters no slot accepts are swallowed, so
`q` in a time field never quits. Paste and clicks work as expected.
`Placeholder` is shown in the empty slots character by character (`hh:mm`),
otherwise `_`. Prefer letters or `_` over digits: a placeholder `0` looks like
a typed one and hides which slot is still missing.

With **`Pad`**, runs of digits between literals may be typed short: they
count as right-aligned and zero-filled (also the last one, so submit works
right away), are filled when focus leaves, and their leading zeros are drawn
muted. The time, date and duration presets use it, so `9:5` is `09:05` and
`2026-1-5` is `2026-01-05`. **`PadBlank`** does the same but draws the
filling zeros as spaces; `NewIPv4` uses it, so `10.0.0.1` shows as
` 10.  0.  0.  1`. In both cases the value text (`Text()`, what `parse` gets) keeps the
zeros: `010.000.000.001`. While the template is focused it shows exactly
what was typed, `_` in empty slots; padding, muted or blank zeros appear
only once focus leaves. A run with its first digits deleted pads like a
short one, while a gap between digits stays incomplete. When focus leaves,
the cursor moves past the filled slots, so later typing never lands in
filling zeros.

The value is `T`: zero while the template is empty, `Parse(text)` once it is
complete. A partly filled template fails with `form.ErrIncomplete`, a parse
error with `form.ErrInvalid` (or the parse error itself if it is an
`i18n.LocalizedError`). `SetValue` takes a `T` (zero clears) or text in the
pattern's layout.

| Preset                      | Pattern             | Value                           |
| --------------------------- | ------------------- | ------------------------------- |
| `NewTime`                   | `hh:mm`             | `time.Time` on year 0           |
| `NewTimeSeconds`            | `hh:mm:ss`          | `time.Time` on year 0           |
| `NewDate`                   | `yyyy-mm-dd`        | `time.Time`, local time         |
| `NewDateTime`               | `yyyy-mm-dd hh:mm`  | `time.Time`, local time         |
| `NewTimeLayout(.., layout)` | from a Go layout    | `time.Time`                     |
| `NewDuration`               | `hh:mm` (to 99:59)  | `time.Duration`; 0 is empty     |
| `NewMAC`                    | `hh:hh:hh:hh:hh:hh` | `string`, lower case            |
| `NewIPv4`                   | `ddd.ddd.ddd.ddd`   | `netip.Addr`, with `PadBlank`   |
| `NewMask(.., pattern)`      | any                 | `string` with literals, or `""` |

`NewTimeLayout` understands the layout parts `2006`, `01`, `02`, `15`, `04`
and `05`, for example `"02.01.2006"`. The placeholder letters are
translated (`form.ph_*`). Time-only values sit on year 0, which is not the
zero `time.Time`, so `00:00` differs from empty. Values with a date are
shown and read in local time.

```go
form.NewTime("start", i18n.Text("form.start")),                     // time.Time
form.NewTimeLayout("born", i18n.Text("form.born"), "02.01.2006"),
form.NewMask("code", i18n.Text("form.code"), `aa-dddd`).Required(), // "AB-1234"
```

### Parsed, IPv6 and Number

`Parsed[T]` is a `Text` whose value is parsed: there is no fixed layout,
so it suits input like IPv6 addresses, where `::` stands for any number of
parts, and numbers. `Allow` drops typed and pasted characters it rejects.
The value is zero while the text is empty; a parse error fails with
`form.ErrInvalid`. `NewIPv6` and `NewIP` (either version) return a
`netip.Addr` and accept only address characters.

`Number` is a `Parsed[int]`: digits and `-`, `shift+↑`/`shift+↓` or the
wheel (only while focused) step by `Step` (default 1). `.Range(min, max)` keeps steps inside the
range and fails other values with "must be between min and max". It takes
any integer from the data and maps back onto any integer field. Unlike the
other typed elements it shows `0` instead of leaving it empty; `Required`
fails only on an empty input.

### Radio, Choice, Select and CheckGroup

```go
form.NewRadio("size", i18n.Text("form.size"), []string{"S", "M", "L"}, nil).Required(),
form.NewChoice("level", i18n.Text("form.level"), levels, Level.String),
form.NewSelect("theme", i18n.Text("form.theme"), themes, nil),
form.NewCheckGroup("days", i18n.Text("form.days"), weekdays, nil).Vertical(),
```

- `Radio` shows all options as `(•) a  ( ) b` and selects with the arrows
  along it; side by side they wrap where the width runs out, `Vertical()`
  puts one option per line. Nothing is selected until
  the user picks one, so `Required` works.
- `Choice` shows only the selected option as `◂ a ▸`, or its placeholder.
  `←`/`→` cycle through the options, wrapping around.
- `Select` shows the selected option as `[ a ]`, or its placeholder; `enter`
  or a click opens the options in a `choose` popup. It suits long lists.
- `CheckGroup` checks any options as `[x] a  [ ] b`; its value is a `[]T`
  in the order of the options, nil when none is checked.

`format` renders an option (nil uses `fmt.Sprint`). Values not in the
options are ignored by `SetValue`.

### Picker

With a hypothetical `Connector` type and the `choose` popup from
`kit/widget/popup`:

```go
form.NewPicker[Connector]("connector", i18n.Text("form.connector"),
    func(c *kit.Ctx, current Connector, set func(Connector) tea.Cmd) tea.Cmd {
        choose.New(i18n.Text("form.connector"), all, Connector.Name).Current(indexOf(current)).Open(c, set)
        return nil
    },
    func(v Connector) string { return v.Name() },
)
```

`open` receives the current value and a `set` function. Call `set` with the
chosen value (from a popup callback, for example); it stores the value and
reports the change. `format` renders the value. `.Style(fn)` draws a picked
value styled instead, e.g. as a colored chip (`fn(st, value)`); `format`
still shows the empty value.

### Chips and Tags

Both show their values as chips (see `widget.Chips`) and hold a list without
duplicates. An empty list maps to `nil`.

`Chips[T comparable]` ends in `[+]`; `add` opens a popup and calls `add`
with the picked value. For records hold their ids and look the name up in
`Format`, so the value maps onto an `[]int` or `[]string` field:

```go
form.NewChips("hosts", i18n.Text("form.hosts"), hostName,
    func(c *kit.Ctx, current []int, add func(int) tea.Cmd) tea.Cmd {
        left := slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return slices.Contains(current, id) })
        choose.New(i18n.Text("form.hosts"), left, hostName).Open(c, add)
        return nil
    }).AddLabel(i18n.Text("form.add_host"))
```

`add` gets the current values, so the popup can leave them out as above
(adding a value twice is ignored anyway). `Edit(fn)` (same shape, with
`set`) runs on `enter` on a chip; without it `enter` removes the chip.

`AddLabel(s)` turns `[+]` into `[ + s ]`; `EditItem(c, v)` runs the edit
function for the chip holding `v`. Without `add` and without values the
element shows its placeholder and cannot take focus.

`Tags` is a text input whose entries become chips: `enter` adds the trimmed
text; `enter` or `del` on a highlighted chip removes it, typing returns to the
input. A click on a chip highlights it, a click on its `×` removes it.

### Writing your own element

[8.2 Custom elements](08-2-custom-elements.md) walks through a complete
element: the `Element` contract, `form.Base` and `Init`, keys, mouse,
rendering, validation, testing, and variants such as valueless elements and
wrappers. How the form handles elements inside is in
[8.1 Form structure](08-1-form-structure.md).

---

Previous: [7. Widgets and keys](07-widgets-and-keys.md) · Next: [8.1 Form structure](08-1-form-structure.md)

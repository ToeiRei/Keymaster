<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 8.2 Custom elements

When none of the built-in elements fits, write your own. This chapter builds
one step by step, then covers the variants: elements without a value, text
input, wrappers and composite elements. How the form treats elements inside
is in [8.1 Form structure](08-1-form-structure.md).

The running example is `Rating`, one to five stars set with `←`/`→` or a
click. Its full, tested source is in
`kit/widget/form/custom_test.go`, written from outside the package, so it
uses only the exported API.

## The contract

An element is a `kit.Component` with a value:

```go
type Element interface {
    kit.Component
    Value() any     // the value for the form's data; nil = none
    SetValue(v any) // from the form's data; ignore values of the wrong type
    Reset()         // back to the zero state
    Focusable() bool
}
```

Everything else is optional and found by type assertion:

| Interface          | Use                                                                 |
| ------------------ | ------------------------------------------------------------------- |
| `form.IDer`        | `ID() string`: the element's value goes into the data under this id |
| `form.Part`        | `Elements()`: the element can be passed to `form.New` directly      |
| `form.Sizer`       | `NaturalWidth()`: width for layout; 0 hides the element             |
| `form.Global`      | `GlobalBindings()`: keys that act from anywhere in the form         |
| `form.Checker`     | `Check() error`: rules of the element itself, run before `Validate` |
| `form.Emptier`     | `Empty() bool`: when the default (nil, zero, length 0) is wrong     |
| `kit.Keyed`        | `Bindings(c)`: keys while focused, shown in the help                |
| `kit.KeyEater`     | `HandleKey(c, k)`: free text input                                  |
| `kit.MouseHandler` | `HandleMouse(c, ev)`: clicks and wheel                              |
| `kit.Focuser`      | `Focused(c)`/`Blurred(c)`: react to gaining or losing focus         |
| `kit.Handler`      | `Handle(c, msg)`: pastes, results of `c.Go`                         |
| `kit.Disabler`     | `Disabled`: comes with `form.Base` or `kit.Disableable`             |

`form.Base[E, V]` provides `IDer`, `Part` and `Disabler`, plus label, hint,
error line and the chains `Required`, `Hint`, `Validate` and `Disable`.
Embed it in every element that has a value.

## Step by step

### 1. Type and constructor

```go
type Rating struct {
    form.Base[Rating, int] // E = the element, V = its value type
    stars int
}

func NewRating(id string, label fmt.Stringer) *Rating {
    r := &Rating{}
    r.Init(r, id, label) // first: sets self, id and label
    return r
}
```

`Init` gives `Base` a pointer to the element, so the chains return it:
`NewRating("stars", l).Required().Hint(h)` is a `*Rating`. Forgetting `Init`
makes every chain return nil.

Add chains of your own in the same style: set an unexported field, return
the element.

```go
func (r *Rating) Max(n int) *Rating { r.max = n; return r }
```

### 2. Value

```go
func (r *Rating) Value() any { return r.stars }

func (r *Rating) SetValue(v any) {
    if n, ok := v.(int); ok && n >= 0 && n <= 5 {
        r.stars = n
    }
}

func (r *Rating) Reset() { r.stars = 0 }
```

Rules:

- `Value` returns `V` (here `int`), so typed `Validate` functions and the
  data mapping see the right type.
- `SetValue` silently ignores values it cannot take. It is called from
  `Set`, `SetInitial` and `form.SetValues` with whatever the data holds.
  Accept the types the data will plausibly contain (`Number` takes every
  integer type, a template also takes text).
- Return a **normalised** value: `nil` for an empty list, the zero value
  while the input is incomplete. `Changed()` compares with
  `reflect.DeepEqual`, so `[]string{}` against `nil` would count as a change.
- `SetValue` does not call `form.Changed`: it is not user input.

### 3. Focus and size

```go
func (r *Rating) Focusable() bool   { return !r.Disabled }
func (r *Rating) NaturalWidth() int { return max(r.TextWidth(), 7) }
```

Return `!Disabled` from `Focusable`, so `tab` skips a disabled element.
`NaturalWidth` should cover label and hint (`TextWidth()` includes the `" *"`
of required elements; hints count up to 48 columns and wrap beyond) and the body. Without `Sizer` the element takes a flexible
share of the row.

### 4. Keys

```go
func (r *Rating) Bindings(c *kit.Ctx) []kit.Binding {
    return []kit.Binding{
        {Key: key.NewBinding(key.WithKeys("left"), key.WithHelp("←/→", "rate")),
            Do: func(c *kit.Ctx) tea.Cmd { return r.set(c, r.stars-1) }},
        {Key: key.NewBinding(key.WithKeys("right")), Hidden: true,
            Do: func(c *kit.Ctx) tea.Cmd { return r.set(c, r.stars+1) }},
        {Key: keys.DownArrow(), Do: form.Do(form.Next), Hidden: true},
        {Key: keys.UpArrow(), Do: form.Do(form.Prev), Hidden: true},
    }
}

func (r *Rating) set(c *kit.Ctx, n int) tea.Cmd {
    n = min(max(n, 1), 5)
    if n == r.stars {
        return nil
    }
    r.stars = n
    return form.Changed(c) // after every change by the user
}
```

- **Report every change by input with `form.Changed(c)`.** It marks the
  element as touched (so leaving it validates), validates again if it shows
  an error, and runs the form's `OnChange`. Return its command.
- **Navigate with actions**: `form.Do(form.Next)` as a binding, or
  `form.Act(c, form.Next)` inside your own code. Never keep a reference to
  the form.
- **Leave `tab`, `shift+tab`, `esc` and `ctrl+s` alone.** Your bindings come
  before the form's, so binding them would break form navigation.
- `Bindings` is called on every key and every render. Build the list from
  state (for example, offer `←` only when there is something to the left)
  instead of storing it.
- Mark navigation keys `Hidden` so the help shows only what is special.

**Free text input** needs `kit.KeyEater`. Consume only what you edit:
printable text (`k.Text != ""` without modifiers other than shift) and your
own editing keys. Return `false` for everything else so `tab`, `esc`, `?` and
global keys still work. `form.Template` swallows printable characters no
slot accepts, so `q` never reaches an outer "quit" binding.

### 5. Mouse

```go
func (r *Rating) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
    if ev.Kind != kit.MouseClick || ev.Button != tea.MouseLeft || ev.Y != r.Top() {
        return false, nil
    }
    return true, r.set(c, ev.X/2+1)
}
```

Coordinates are relative to the element. `Top()` is the line the body starts
on, below the label. The runtime has already focused the element when
`HandleMouse` runs; return `false` for events you do not use so they bubble.

### 6. Render

```go
func (r *Rating) Render(c *kit.Ctx, w, h int) string {
    style := form.LookOf(c).Value
    stars := strings.Repeat("★ ", r.stars) + strings.Repeat("☆ ", 5-r.stars)
    return r.Frame(c, w, style.Render(ansi.Truncate(stars, w, "…")))
}
```

- Draw the body and wrap it in `Frame(c, w, body)`: it adds the label above
  (accent color while focused) and the error or hint below.
- Never draw wider than `w`. Truncate, and let `Frame` wrap the error.
- Take colors from `form.LookOf(c)`: label, value, decoration (brackets,
  arrows, prompts) and placeholder styles for the element's state. Focused
  fields get the accent, idle ones stay readable, disabled ones are muted.
  `Frame` uses it for the label.
- `Render` runs twice per frame and must not change state.

### 7. Validation

`Required`, `Hint` and `Validate` work without further code. For rules of
the element itself, implement `Checker`:

```go
func (r *Rating) Check() error {
    if r.stars > r.max {
        return i18n.NewError("form.range", 1, r.max)
    }
    return nil
}
```

Order: disabled passes, empty fails only if required, then `Check`, then
`Validate`. Use `i18n.NewError` so the text follows the language, or the
package errors `form.ErrIncomplete` and `form.ErrInvalid`. Implement
`Emptier` when "empty" is not the zero value, as `Number` does: it shows `0`
but is empty only when the input is.

### 8. Interface assertions

```go
// [Rating] implements [form.Element]
var _ form.Element = (*Rating)(nil)

// [Rating] implements [form.Sizer]
var _ form.Sizer = (*Rating)(nil)

// [Rating] implements [kit.Keyed]
var _ kit.Keyed = (*Rating)(nil)

// [Rating] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Rating)(nil)
```

The optional interfaces are found at runtime; a typo in a method name would
silently drop a feature. The assertions turn that into a compile error.

## Using it

A custom element is used like a built-in one:

```go
type Review struct {
    Stars int    `form:"stars"`
    Text  string `form:"text"`
}

f := form.New[Review](
    NewRating("stars", i18n.Text("review.stars")).Required(),
    form.NewTextArea("text", i18n.Text("review.text")),
    form.Row(
        form.NewButton(i18n.Text("form.save"), form.Do(form.Submit), keys.Save()),
    ).Right(),
).OnSubmit(save)

f.Elem("stars").(*Rating) // typed access by id
```

It takes part in focus order, layout, mapping (`Get`, `Set`,
`SetValues`), validation and disabling.

## Testing it

Test it inside a form with `kittest` (see [10. Testing](10-testing.md)):

```go
h := kittest.New(t, f)
h.Press("ctrl+s")      // submit: the empty rating fails Required
h.Press("right")       // one star
h.View()               // render, needed before h.Click
```

Check `Err()`, `Value()` and what `OnSubmit` received; `custom_test.go`
shows the full test.

## Variants

### Elements without a value

Buttons, labels and separators have no id and no `Base`. Implement
`Element` with `Value() any { return nil }`, add `Elements()` so they are a
`Part`, and embed `kit.Disableable` if they can be disabled:

```go
type Note struct {
    kit.Disableable
    text fmt.Stringer
}

func (n *Note) Elements() []form.Element { return []form.Element{n} }
func (n *Note) Value() any               { return nil }
func (n *Note) SetValue(any)             {}
func (n *Note) Reset()                   {}
func (n *Note) Focusable() bool          { return false }
func (n *Note) Render(c *kit.Ctx, w, h int) string { ... }
```

Without `Elements()`, wrap it: `form.Row(note)`. Keys that work from
anywhere in the form go into `GlobalBindings`; check `Disabled` there
yourself, as `form.Button` does.

### Wrapping a built-in element

Embed the element's pointer and override what changes. Since the embedded
element's `Elements()` returns the inner element, **override `Elements()`**,
or the form will hold the inner element and bypass the wrapper:

```go
type barButton struct {
    *form.Button
    hidden *bool
}

func (b *barButton) Elements() []form.Element { return []form.Element{b} }
func (b *barButton) NaturalWidth() int {
    if *b.hidden {
        return 0 // hidden: no width, no gap
    }
    return b.Button.NaturalWidth()
}
```

`ui/tui/kit/widget/crud/toolbar.go` uses this to hide toolbar buttons when there is
no room.

### Picking a value in a popup

For values chosen from a list or a dialog, do not write an element:
`form.NewPicker` and `form.NewChips` take an `open`/`add` function that opens
any popup and receives a `set`/`add` callback for the result. See
[8. Forms](08-forms.md#picker).

### Text with a parser

For a single line of text with a typed value, use
`form.NewParsed(id, label, parse, format)` and `.Allow(fn)` instead of a new
element; for a fixed pattern, `form.NewTemplate`. Both bring editing, paste,
validation and placeholders.

## Checklist

- [ ] embeds `form.Base[E, V]` (with a value) or `kit.Disableable` (without)
- [ ] constructor calls `Init(self, id, label)` first
- [ ] `Value` returns `V`, normalised; `SetValue` ignores wrong types
- [ ] `Focusable` returns `!Disabled`
- [ ] `NaturalWidth` covers `TextWidth()` and the body
- [ ] `form.Changed(c)` after every change by input, not in `SetValue`
- [ ] navigation through `form.Do`/`form.Act`; `tab`, `esc`, `ctrl+s` untouched
- [ ] `Render` uses `Frame`, theme colors, width `w`, no state changes
- [ ] interface assertions below the type
- [ ] a `kittest` test inside a form

---

Previous: [8.1 Form structure](08-1-form-structure.md) · Next: [9. Theming and i18n](09-theming-and-i18n.md)

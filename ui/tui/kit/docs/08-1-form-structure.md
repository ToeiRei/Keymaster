<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 8.1 Form structure

This chapter explains how `kit/widget/form` works inside, for anyone
changing the package or debugging a form. To use forms, read
[8. Forms](08-forms.md); to write elements, read
[8.2 Custom elements](08-2-custom-elements.md). File names refer to
`ui/tui/kit/widget/form`.

## Files

| File                 | Holds                                                                                                   |
| -------------------- | ------------------------------------------------------------------------------------------------------- |
| `form.go`            | `Form[T]`, `New`, data access (`Get`, `Set`, `Elem`, ...) and the option chains                         |
| `row.go`             | `Part`, `Row` and its chains, `Align`                                                                   |
| `focus.go`           | `Children`, `FocusedChild`, `FocusChild`, `Bindings`, focus moves                                       |
| `action.go`          | `Action`, the `actor` interface, `Submit`/`Cancel`/`Reset`, `Act`, `Changed`, `Do`                      |
| `validate.go`        | when the form validates: `Validate`, `SetError`, `edited`, `left`                                       |
| `layout.go`          | widths, wrapping, row heights, scrolling, `Render`                                                      |
| `mapping.go`         | `mapFrom`/`mapTo`: data `T` to and from `map[string]any`                                                |
| `element.go`         | `Element`, `Sizer`, `Global` and helpers shared by elements (keys, labels, styles)                      |
| `base.go`            | `Base[E, V]`, `baseState`, the `based`, `IDer`, `Checker` and `Emptier` interfaces, `validate`, `Frame` |
| `input.go`           | `textInput[E, V]`, the single line input core                                                           |
| `options.go`         | `optionList`, shared by `Radio` and `CheckGroup`                                                        |
| one file per element | `text.go`, `template.go`, `presets.go`, `chips.go`, `button.go`, `static.go`, ...                       |

## Data structures

```text
Form[T]
├─ kit.Disableable        Disabled: the whole form
├─ options                windowTitle, onSubmit, onCancel, onReset, discardGuard,
│                         onChange, onEdge, resetToInitial, align, compact
├─ rows   []*row          layout: elements per line, group starts, align, wrap
├─ elems  []Element       every element of every row, top to bottom, left to right
├─ active int             index into elems: the focused element
├─ offset int             first visible line when scrolled
└─ initial T              data the form compares against for Changed
```

`rows` and `elems` hold the same elements: `rows` is only used for layout,
`elems` for everything else (focus order, mapping, validation). `New` builds
both from its parts: each part becomes a row (`toRow`: a `*row` is taken as
it is, any other part becomes `Row(p.Elements()...)`), and the row's
elements are appended to `elems`. Then focus goes to the first focusable
element and `initial` is set to `Get()`.

There are no ids in the form itself. An element has an id if it implements
`IDer`; `idOf(e)` returns it or `""`. Lookups (`Elem`, `FocusID`,
`SetError`) and mapping walk `elems` and skip elements without an id.

## Elements and the component tree

The form is a `kit.Container`: `Children()` returns `elems`, and
`FocusedChild()` returns `elems[active]`. The runtime therefore mounts every
element as a child node, routes keys to the focused one first and gives each
a `kit.Ctx`. `FocusChild` (`kit.FocusSetter`) is how a click moves focus: the
runtime finds the clicked element and the form sets `active` to it. The
form's own `HandleMouse` turns wheel events that no element took into
focus steps.

`Render` draws elements with `c.RenderAt`, so they are hit targets for the
mouse and get their own `Focused()`/`Disabled()` state in `Ctx`.

## Elements talk to the form through the context

An element never holds a reference to its form. It reaches the nearest form
through `kit.Nearest[actor](c)`:

```go
type actor interface {
    act(c *kit.Ctx, a Action) tea.Cmd
    setValues(values map[string]any)
    changed(c *kit.Ctx) tea.Cmd
}
```

`form.Act(c, a)`, `form.Changed(c)` and `form.SetValues(c, m)` are thin
wrappers around it. This keeps elements reusable and lets a form be nested
in another component; inside a popup opened from a form, `Nearest` finds
the popup's form, not the outer one.

## Keys and focus moves

The runtime offers a key to the focused element first (its `Bindings`, then
`HandleKey` if it is a `KeyEater`), then to the form. The form's own
bindings (`focus.go`) are `tab`, `shift+tab` and the `GlobalBindings` of
every element that implements `Global` (button keys such as `ctrl+s`). The
form does not check `Disabled` itself: the runtime gives a disabled form or
element no keys and no clicks (see `kit.Disabler`).

Every focus move goes through `move(c, d)`:

1. With `onEdge` set and no focusable element left in direction `d`
   (`atEdge`), `onEdge(c, Next|Prev)` runs and focus stays.
2. Otherwise `step(active, d)` finds the next focusable element, wrapping
   around, and `focus(i)` makes it active.
3. `focus` calls `left(prev)`, which validates the element focus came from
   if input changed it. Clicks go through `focus` too (`FocusChild`).

`FocusID`, `FocusFirst` and `FocusLast` set `active` directly, without
validating. The runtime
calls `Focused`/`Blurred` on elements that implement `kit.Focuser` only
after the update, when it compares focus paths; so `left` validates before
an element's `Blurred` runs.

## Validation state

The form reads an element's validation state through the unexported
interface `based`, which every element embedding `Base` implements:

```go
type based interface {
    state() *baseState // id, label, hint, required, err, touched, Disabled
    check(v any) error // runs the typed Validate function
}
```

`Base[E, V]` is generic, but the form does not know `E` or `V`; `baseState`
is the non-generic part it can read and write. `check` turns the `any`
value back into `V` before calling the typed function.

`validate(e)` in `base.go` is the one place that decides whether an element
is valid:

1. not `based`, or disabled: valid;
2. empty (`Emptier`, or a nil, zero or zero-length value): `ErrRequired` if
   required, else valid;
3. `Checker.Check()`: the element's own rules (incomplete template, number
   out of range);
4. `Validate`: the function given to the chain.

When it runs (`validate.go`):

| Event                                | What happens                                                                |
| ------------------------------------ | --------------------------------------------------------------------------- |
| `Changed(c)` from the active element | `edited`: mark it `touched`; if it shows an error, validate it again        |
| focus leaves an element              | `left`: validate it if `touched`                                            |
| `Submit`                             | `Validate`: validate all; on failure `focusInvalid` focuses the first error |
| `Reset`                              | `clearErrors`: clear `err` and `touched` everywhere                         |
| `SetError(id, err)`                  | set `err` directly; it stays until the next validation of that element      |

`err` is drawn by `Frame` below the element; the form only stores it.

## Layout

`Render` in `layout.go` runs every frame:

1. **Width.** With `compact`, `w = min(w, NaturalWidth())`; `NaturalWidth`
   is the widest row at natural element widths.
2. **Lines.** `lines(w)` splits each wrapping row into several rows where
   the next element, or the whole group starting at a `group` mark, would
   not fit. Other rows stay as they are.
3. **Columns.** `layoutRow` lays out each row with a horizontal
   `layout.Stack`: elements with `NaturalWidth` are `Fixed(n).Shrink()`
   (plus `Grow(1)` under `Stretch`), others `Flex(1).Shrink()`; the row's
   `Align` sets the stack's `Justify`. A natural width of 0 hides an
   element.
4. **Heights.** Each element is rendered once at its width; a row is as
   tall as its tallest element.
5. **Scrolling.** `offset` moves so the row of the active element shows as
   the scroll mode asks (`widget.Scroll.Offset`, shared with List and
   Table), clamped to the content.
6. **Drawing.** Visible rows are drawn with `c.RenderAt` at their x and y,
   joined horizontally and cut to the row height.

Elements are rendered twice per frame (measure, then draw). Rendering must
therefore not change state other than caches.

## Data mapping

`Get` collects `values()`, a `map[string]any` of `id → e.Value()` for every
element with an id, and `mapTo` writes it into a zero `T`: struct fields by
`form` tag, or map entries. `Set` does the reverse: `mapFrom(data)` gives the
map, and `setValues` calls `SetValue` on every element whose id is in it.
Conversion rules are in [8. Forms](08-forms.md#data-mapping).

`Changed()` compares `Get()` with `initial` using `reflect.DeepEqual`. That
is why elements normalise values: an empty list is `nil`, a template is the
zero `T` until it is complete. Otherwise a form could count as changed
without any input.

## Generic base and chains

`Base[E, V]` keeps a `self *E`, set by `Init`. Chain methods such as
`Required()` change `baseState` and return `self`, so
`form.NewNumber("p", l).Range(1, 2).Required()` is a `*Number`, not a
`*Base`. `V` makes `Validate` typed. `Base` also implements `Part`
(`Elements()` returns `self`), so every element can be passed to `New`.

Text-like elements share `textInput[E, V]` (`input.go`): a bubbles
`textinput`, its keys, paste handling, the `Allow` filter and the
`Placeholder`, `Width`, `OnEnter` and `Password` chains. `Text`, `Parsed[T]`
and `Number` embed it with their own `E`, so their chains return their own
type; no element embeds another element.

## Invariants

- `elems` is the flat union of all `rows[i].elems`, in order. Never change
  one without the other.
- `active` is a valid index, or out of range when nothing can take focus;
  `FocusedChild` returns nil then.
- Elements are tracked by pointer identity, so an element must not appear
  twice in a form.
- Structural state (`active`, values) changes only inside updates: key and
  mouse handlers, `Handle`, callbacks. See
  [4. Input and focus](04-input-and-focus.md).

---

Previous: [8. Forms](08-forms.md) · Next: [8.2 Custom elements](08-2-custom-elements.md)

<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 6. Layout: Stack and Router

Package `kit/layout` holds the two general containers: `Stack` arranges
components in a row or column, and `Router` is a page stack.

## Stack

```go
s := layout.NewStack(layout.Vertical,
    layout.Item{Comp: header, Size: layout.Fixed(2)},
    layout.Item{Comp: content, Size: layout.Flex(1)},
    layout.Item{Comp: footer, Size: layout.Fit()},
)
s.Focus = 1 // content starts focused
```

```go
type Stack struct {
    Axis  Axis   // layout.Vertical or layout.Horizontal
    Items []Item // {Comp, Size}
    Focus int    // index of the focused item
}
```

Options are chain methods that return the stack:

| Method       | Effect                                                      |
| ------------ | ----------------------------------------------------------- |
| `Gap(n)`     | empty lines/columns between drawn items                     |
| `Justify(j)` | where free space goes (default `Start`)                     |
| `FocusFn(f)` | derive the focused index from `Focus` (see [Focus](#focus)) |

```go
row := layout.NewStack(layout.Horizontal, items...).Gap(1).Justify(layout.End)
```

### Sizes

Each item's `Size` decides its extent along the axis (height for `Vertical`,
width for `Horizontal`). Across the axis every item gets the full size.

| Size           | Meaning                                              |
| -------------- | ---------------------------------------------------- |
| `Fixed(n)`     | exactly `n` cells                                    |
| `Func(f)`      | `f(remaining, total)` cells, computed at render time |
| `Fit()`        | as many cells as the component renders to (measured) |
| `Flex(weight)` | a share of what is left, proportional to `weight`    |

These give an item its **basis**. Two modifiers change how it reacts to space:

| Modifier    | Meaning                                                   |
| ----------- | --------------------------------------------------------- |
| `.Grow(w)`  | basis plus a share of the free space, proportional to `w` |
| `.Shrink()` | may get less than its basis when the bases do not fit     |

`Flex(w)` is a basis of 0 that grows with weight `w`. `Fixed(8).Grow(1)` is
"at least 8, plus a share of the rest".

Sizes are resolved in a fixed order:

1. Gaps between visible items are subtracted first. An item with a nil `Comp`,
   or `Fixed(0)` without `Grow`, is hidden: it takes no space and no gap.
2. Bases of `Fixed` and `Func` items, in item order.
3. Bases of `Fit` items, in item order. Each is rendered (unplaced) into the
   remaining space and measured. A `Fit` that also shrinks is rendered into
   all of the space and does not use it up for the items after it: it gives
   way on overflow.
4. **If the bases fit**, growing items split the free space by weight
   (integer division; the last growing item absorbs rounding).
5. **If they do not fit**, items without `Shrink` keep their basis in item
   order, clamped to what is left, so later ones shrink to zero first. The
   rest is shared evenly among `Shrink` items. A shrinking item never gets
   more than its basis unless it also grows, and the share it leaves unused
   goes to the others.

Worked example with 24 lines (from `layout_test.go`):

```text
Items:  Fixed(2)  Flex(1)  Flex(3)  Fit() [renders 3 lines]  Func(total/4)
Step 2: Fixed → 2, Func → 24/4 = 6                 remaining 24-2-6 = 16
Step 3: Fit   → 3                                  remaining 13
Step 4: Flex(1) → 13*1/4 = 3, Flex(3) → 10         remaining 0
Result: [2, 3, 10, 3, 6]
```

`s.Sizes(c, w, h)` returns the resolved sizes, and `s.Layout(c, w, h)` returns
offsets and sizes. Both are useful in tests or when a parent needs to know
them.

`layout.Resolve(sizes, total, gap, measure)` runs the same steps without a
Stack; `measure(i, room)` gives the basis of each `Fit`. Table columns
are sized this way.

### Justify

Space left over after sizing (only when nothing grows) is placed by
`Justify`: `Start` (default: items packed at the start), `Center`, `End`, or
`SpaceBetween` (first item at the start, last at the end). Forms lay out
their rows with a horizontal `Stack`, so their `Align` maps onto this.

`Func` is the tool for responsive layouts, such as a header that disappears
on small terminals:

```go
layout.Func(func(remaining, total int) int {
    if total < 20 {
        return 0 // hidden: items of size 0 are not drawn
    }
    return 3
})
```

### Drawing

- Items with size 0 or a nil `Comp` are skipped. The gap only appears between
  drawn items.
- Each item is drawn with `c.RenderAt` (so it is a mouse target) and padded to
  its full box.

### Focus

`FocusedChild()` is `Items[Focus]`, or `Items[f(Focus)]` with
`FocusFn(f)`. An out-of-range index ends the focus path at the stack.

`Stack` has **no key bindings**: it does not move focus between items by
itself, because which keys should do that depends on the page. Change
`Focus` from a binding of the stack's parent, or rely on clicks: `Stack`
implements `FocusSetter`, so clicking an item focuses it.

`FocusFn` keeps `Focus` as the "logical" choice while deriving the real one,
for example to skip an item that is currently hidden.

`Children()` lists all items with a non-nil `Comp`. Every item is mounted,
even one with size 0.

## Router

```go
r := layout.NewRouter(menuPage)

// later, from any component inside the router:
rt, _ := kit.Nearest[*layout.Router](c)
rt.Push(editPage)
```

A `Router` is a stack of pages. The top page is shown and focused.

| Method          | Effect                                                        |
| --------------- | ------------------------------------------------------------- |
| `Push(page)`    | put `page` on top                                             |
| `Pop() bool`    | remove the top page; refuses (returns false) for the last one |
| `Replace(page)` | swap the top page                                             |
| `Reset(page)`   | drop all pages and show `page`                                |
| `Top()`         | the top page                                                  |
| `Depth()`       | number of pages                                               |
| `Unsaved()`     | whether any page has unsaved changes (`kit.Guarded`)          |
| `Leave(c, then)`  | run `then`, asking `Guard` first if a page has unsaved changes |
| `Navigate(c, page)` | `Reset(page)`, guarded like `Leave`                       |

Pages **below the top stay mounted**. A list page that pushed an edit page
still receives the result of its pending load, and the edit page can hand a
saved record back to the list still in memory. A popped or replaced page is
unmounted and its context is cancelled.

Changes take effect within the current update: after `Push`, the new page is
mounted and focused before the next frame. No messages are needed. Pages
find their router with `kit.Nearest[*layout.Router](c)` instead of receiving
it as a parameter.

### Unsaved changes

Set `Guard` to ask before pages with unsaved changes are thrown away. It
has the signature of a form's `DiscardGuard`, so `crud.DiscardGuard` fits:

```go
r.Guard = crud.DiscardGuard
return r.Navigate(c, publicKeys) // asks first if an edit page has changes
```

`Unsaved` walks the `Children()` of every page and stops at the first
`kit.Guarded` component, which answers for its subtree. A form counts only
when it has a `DiscardGuard` (see [8. Forms](08-forms.md)), so search bars
never block navigation, while crud create and edit pages always do. Without
`Guard`, `Leave` and `Navigate` never ask. Use `Leave` for other ways out,
e.g. `r.Leave(c, func() tea.Cmd { return tea.Quit })`.

---

Previous: [5. Layers and popups](05-layers-and-popups.md) · Next: [7. Widgets and keys](07-widgets-and-keys.md)

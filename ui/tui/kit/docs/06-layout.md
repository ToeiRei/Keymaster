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
    Axis    Axis              // layout.Vertical or layout.Horizontal
    Gap     int               // empty lines/columns between drawn items
    Items   []Item            // {Comp, Size}
    Focus   int               // index of the focused item
    FocusFn func(focus int) int // optional: derive the focused index from Focus
}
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

Sizes are resolved in a fixed order, each step taking from what remains:

1. Gaps between items are subtracted first.
2. `Fixed` and `Func` items, in item order.
3. `Fit` items, in item order. Each is rendered (unplaced) into the remaining
   space and measured.
4. `Flex` items split the rest by weight (integer division; the last flex
   item absorbs rounding).

Every size is clamped to what is left, so later items shrink to zero before
the stack overflows. Worked example with 24 lines (from `layout_test.go`):

```text
Items:  Fixed(2)  Flex(1)  Flex(3)  Fit() [renders 3 lines]  Func(total/4)
Step 2: Fixed → 2, Func → 24/4 = 6                 remaining 24-2-6 = 16
Step 3: Fit   → 3                                  remaining 13
Step 4: Flex(1) → 13*1/4 = 3, Flex(3) → 10         remaining 0
Result: [2, 3, 10, 3, 6]
```

`s.Sizes(c, w, h)` returns the resolved sizes, which is useful in tests or
when a parent needs to know them.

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

`FocusedChild()` is `Items[Focus]` (or `Items[FocusFn(Focus)]` if `FocusFn`
is set). An out-of-range index ends the focus path at the stack.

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

Pages **below the top stay mounted**. A list page that pushed an edit page
still receives the result of its pending load, and the edit page can hand a
saved record back to the list still in memory. A popped or replaced page is
unmounted and its context is cancelled.

Changes take effect within the current update: after `Push`, the new page is
mounted and focused before the next frame. No messages are needed. Pages
find their router with `kit.Nearest[*layout.Router](c)` instead of receiving
it as a parameter.

---

Previous: [5. Layers and popups](05-layers-and-popups.md) · Next: [7. Widgets and keys](07-widgets-and-keys.md)

<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 11. Internals

This chapter is optional. It explains how the runtime works inside, for
anyone changing kit itself or debugging surprising behaviour. File names
refer to `ui/tui/kit`.

## Data structures

| Structure  | File       | Holds                                                                                       |
| ---------- | ---------- | ------------------------------------------------------------------------------------------- |
| `App`      | `app.go`   | layers, `byComp`/`byID` node indexes, op queue, last focus path, frame counter, size, theme |
| `layer`    | `layer.go` | id, root component, root node, modal/framed flags, `onClose`                                |
| `node`     | `tree.go`  | id, component, parent, layer, children, `Ctx`, context, granted size, screen rect + frame   |
| `Ctx`      | `ctx.go`   | `{app, node}`: the component's handle                                                       |
| `envelope` | `msg.go`   | `{to ID, msg}`: an addressed message                                                        |

`App.layers[0]` is the root layer, created in `New`, with id 0.

## One update

```text
App.Update(msg)
  └─ settle(dispatch(msg))
       dispatch:  route msg (size / background / envelope / batch / key / mouse /
                  paste+release / broadcast) → collect commands
       settle:    repeat (max 64):
                    run queued ops (open/close layer, onClose callbacks)
                    reconcile()  (max 16 rounds)
                      sync every layer: walk Children(), reuse or create nodes
                      unmount nodes not seen      → Unmount, cancel context
                      mount new nodes             → Mount commands
                  until no op was queued
                  updateFocus(): diff old/new focus path → Blurred / Focused
  └─ return batched commands
```

The key property: **all structural changes of an update are applied before
Bubble Tea renders**. `c.Open` and `c.Close` do not send messages. They
append an op to `App.ops` (`enqueue`), and `settle` runs it. Router pushes and
focus field changes need no op at all, because `reconcile` and `updateFocus`
read the current state directly.

The loop limits (64 settle rounds, 16 reconcile rounds) only stop runaway
cycles, such as a `Mount` that always adds a new child.

### Reconcile

`sync` walks a layer's tree depth first. For each component it:

1. looks up its node in `byComp`, or creates one (`newNode`: next id, child
   context of the app context, a `Ctx`);
2. returns `nil` if the node was already seen in this walk (one place per
   component);
3. sets parent and layer, marks it seen and rebuilds `children` from
   `Children()`.

Nodes not seen are unmounted. Then new nodes get `Mount`, in creation order
(parents before children). If anything changed, it walks again, because
`Mount` may have changed `Children()`.

### Focus

`chain(layer)` follows `FocusedChild()` from the layer's root node as long as
the result is a node whose parent is the current node. `inputLayer()` is the
topmost modal layer. `focusPath()` is `chain(inputLayer())`, cut before the first
`Disabler` that reports disabled; `Title` uses the uncut chain, so a disabled
form popup keeps its title. `updateFocus`
compares it with the stored path: nodes that left get `Blurred` (leaf
first, only if still mounted), and nodes that joined get `Focused` (root
first).

### Dispatch

- **Keys** (`input.go`): `scopes()` builds capture, the focus path reversed
  (leaf first) with each component's `Bindings`, and fallback.
  `dispatchKey` tries them in order (bindings, then `KeyEater` per path
  component).
- **Help** (`App.Help`) walks the same scopes and tracks claimed keys to drop
  shadowed bindings.
- **Envelopes**: `c.Go` and `c.Send` wrap the command so its message becomes
  `envelope{id, msg}`. Dispatch looks the id up in `byID`, so an unmounted
  component no longer matches.
- **Broadcast** visits `walk()`: every layer bottom-up, each tree depth
  first.

## Rendering

`App.View` builds a `tea.View` from `Content()`, plus alt screen, mouse mode
and window title.

`Content()`:

1. increments `frame`;
2. renders layer 0 at full size and records its rect;
3. renders each popup with `renderPopup`: render at the maximum inner size,
   measure, centre, record the inner rect, render again at the measured size,
   add the frame;
4. dims (strips colors, applies `Styles.Dim`) every layer below the topmost
   modal one;
5. composes all layers with a lipgloss compositor (z = layer index).

`App.render(child, parent, x, y, w, h)` is behind `c.Render` and
`c.RenderAt`. It stores the granted size on the node (`c.Size()`). With a
parent that was placed in the current frame, it also stores the absolute
rect and the frame number. The output is cut to `w`×`h`. Unmounted
components are rendered with a temporary detached node.

### Mouse hits

`hit(node, x, y)` descends from the input layer's root into the last child
containing the point, using only rects whose `frame` equals the current
frame. That is why stale or undrawn components are never hit, and why tests
must render before clicking. If nothing is hit in a popup layer and the event
is a left click, `clickOutside()` runs the first `ClickOutside` binding on
the focus path.

## Extending kit

- New optional interfaces are checked by type assertion where they apply.
  Keep the set small; most needs fit `Handle` plus an event type.
- Anything that changes the layer list must go through `enqueue`, so it is
  applied in `settle`.
- Keep help and dispatch reading the same `scopes()`. That is what guarantees
  that help never lies.

---

Previous: [10. Testing](10-testing.md) · Next: [12. Rules, pitfalls and building blocks](12-rules-and-porting.md)

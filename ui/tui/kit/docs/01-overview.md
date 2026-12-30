<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 1. Overview

This chapter explains what `kit` is, why it exists and the few ideas the rest
of the documentation builds on.

## What kit is

`kit` is a small component runtime on top of
[Bubble Tea v2](https://github.com/charmbracelet/bubbletea). Bubble Tea gives
you one `tea.Model` with `Init`, `Update` and `View`. That works well for a
single screen. It gets hard once a program has nested pages, popups, forms
and async loads, because every parent has to forward messages, keys, sizes
and focus to its children by hand.

`kit` takes over that plumbing:

- **One model.** `kit.App` is the only `tea.Model`. You write *components*,
  plain Go types with a `Render` method, and hand the root one to `kit.Run`.
- **A component tree.** Containers list their children. The runtime mounts
  and unmounts components as they appear in and disappear from that tree.
- **Derived, not announced.** Focus, key help and the window title are
  computed from the tree whenever they are needed. Nothing has to "announce"
  its key map or title, so nothing can go stale.
- **Popups as layers.** Any component can open another component on top
  (`c.Open`) and get a typed result back (`kit.OpenFor` + `c.Resolve`).
- **Routed messages.** Input follows focus. Results of async work go back to
  the component that started it, and events can be broadcast to everyone.

The TUI built on kit lives in `ui/tui`.

## The packages

| Package           | What it holds                                                                             |
| ----------------- | ----------------------------------------------------------------------------------------- |
| `kit`             | `App`, `Ctx`, the component interfaces, layers, key and mouse dispatch                    |
| `kit/layout`      | `Stack` (rows/columns with sizes) and `Router` (page stack)                               |
| `kit/widget`      | leaf components: `KeyHelp`, `Buttons`, `Chips`, `List`, `Table`, `Spinner`, `ProgressBar` |
| `kit/widget/form` | `Form[T]`, a composite widget, and its elements (text, template, checkbox, ...)           |
| `kit/widget/popup` | ready-made popups: `message`, `choice`, `choose`, `progress`                             |
| `kit/widget/crud` | a fluent list page with create/edit pages, delete, actions, search and filters            |
| `kit/theme`       | color palettes and the styles derived from them                                           |
| `kit/keys`        | the shared key bindings with translated help texts                                        |
| `kit/kittest`     | a harness that runs an `App` in tests like a real program would                           |

Application pages (dashboard, menu, the keymaster views) live in
`ui/tui`, not in kit.

## The mental model

```text
kit.App  (the only tea.Model)
 │
 ├─ layer 0: the root component          (always there, never closes)
 │    └─ component tree, e.g.
 │         Root
 │          └─ Stack ── header
 │               ├──── Router ── MenuPage ── List        ◄ focus path
 │               └──── KeyHelp
 │
 ├─ layer 1: a popup                     (c.Open / kit.OpenFor)
 │    └─ ConfirmPopup ── Buttons                         ◄ focus path
 │
 └─ layer 2: ...
```

Four ideas carry the whole design:

1. **Components are pointers, tracked by identity.** The runtime keeps one
   *node* per mounted component pointer. Its state lives in your struct, and
   the runtime's bookkeeping lives in the node. A component instance may
   appear in only one place in the tree.

2. **The tree is whatever `Children()` returns right now.** After every
   update the runtime walks all `Children()` lists and compares the result
   with the previous walk. New pointers are mounted and missing ones are
   unmounted. Pushing a page on a router or removing an item from a stack
   needs no extra call.

3. **Focus is a path.** Starting at the root of the topmost *modal* layer,
   the runtime follows `FocusedChild()` down until it ends. Every component
   on that chain is "focused", and the last one is the *leaf*. Keys travel
   from the leaf up to the root. Key help and the window title are read from
   the same path.

4. **Everything is pulled on demand.** `Render`, `Bindings` and `Title` are
   called by the runtime when it needs them, often on every frame. They
   describe the *current* state and are never cached announcements.

## Glossary

| Term        | Meaning                                                                                                   |
| ----------- | --------------------------------------------------------------------------------------------------------- |
| component   | any pointer type implementing `kit.Component` (`Render`)                                                  |
| container   | a component implementing `kit.Container` (`Children`, `FocusedChild`)                                     |
| node        | the runtime's record for a mounted component: id, parent, context, screen rect                            |
| `Ctx`       | a component's handle to the runtime, passed to every callback                                             |
| layer       | one independent component tree drawn on top of the ones below; layer 0 is the root, the others are popups |
| modal layer | a layer that takes input; layers below it are dimmed and get no input                                     |
| focus path  | the chain of `FocusedChild()` from the topmost modal layer's root to the leaf                             |
| binding     | a key plus an action (`kit.Binding`); the same list drives dispatch and help                              |
| scope       | one source of bindings during dispatch: capture, one focus path component, or fallback                    |
| settle      | the step after each update that applies queued changes, mounts/unmounts and updates focus                 |
| frame       | one call to `App.Content` (one rendered screen); mouse hit areas are valid for the latest frame only      |

## How to read these docs

- [2. Tutorial](02-tutorial.md) builds a small page step by step. Start here.
- [3. Components](03-components.md) through
  [5. Layers and popups](05-layers-and-popups.md) describe the runtime.
- [6. Layout](06-layout.md) to [9. Theming and i18n](09-theming-and-i18n.md)
  describe the subpackages.
- [10. Testing](10-testing.md) shows how to test components.
- [11. Internals](11-internals.md) is optional: how one update runs inside.
- [12. Rules, pitfalls and building blocks](12-rules-and-porting.md) is the checklist
  to keep at hand while writing components.

---

[Back to the README](../README.md) · Next: [2. Tutorial](02-tutorial.md)

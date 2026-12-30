<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 4. Input and focus

This chapter explains how messages travel, how keys are dispatched, how key
help is derived, how focus moves and how the mouse works.

## The three message routes

Every message the app receives takes exactly one route:

| Route         | Which messages                                                                      | Who gets them                                          |
| ------------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------ |
| **input**     | key presses, mouse events, paste, key releases                                      | the focus path of the topmost modal layer              |
| **addressed** | results of `c.Go(fn)` and `c.Send(msg)`                                             | exactly the component that issued them, wherever it is |
| **broadcast** | everything else: `c.Emit(msg)`, bubbles ticks, `tea.BackgroundColorMsg`, app events | every mounted component in every layer (`Handle`)      |

Some messages are handled by the app itself:

- `tea.WindowSizeMsg` updates the app size and is **not** passed on.
  Components get their size through `Render` and `c.Size()`.
- `tea.BackgroundColorMsg` switches the palette between light and dark, then
  is broadcast.
- `tea.BatchMsg` is unpacked into its commands.

An addressed message whose component is no longer mounted is dropped. That is
what makes "load, then the user leaves the page" safe without any checks.

Layers below a modal popup still get addressed and broadcast messages. A
list covered by a progress popup still receives its reload result, and a
progress popup covered by a message popup keeps running.

## Key dispatch

A key press is offered to *scopes* in a fixed order. The first binding that
matches consumes the key, and nothing after it sees the key.

```text
  key press
     │
     ▼
 1. capture bindings          (kit.WithCapture, e.g. ctrl+c)
     │ no match
     ▼
 2. focus path, leaf → root   for each component:
       a) its Bindings         first matching binding wins
       b) its KeyEater         HandleKey returns true → consumed
     │ no match
     ▼
 3. fallback bindings         (kit.WithFallback, e.g. ? for help)
     │ no match
     ▼
   dropped
```

Consequences:

- The **most specific component wins**. A list's `enter` beats the page's
  `enter`. A parent can only "steal" a key by listing it in capture.
- A **text field** (a `KeyEater`) sees a key only after its own bindings and
  before its ancestors. Kit's text fields consume printable text and their own
  editing keys only, so `tab`, `esc`, `ctrl+s` and `?` continue to the form
  and the app.
- **Capture** runs even while a popup is open. Use it only for global keys
  like quitting.
- **Fallback** runs only if nothing on the focus path wanted the key, so a
  text field can still type `?`.

Capture and fallback bindings are functions of a `Ctx` (the root
component's), evaluated on each dispatch:

```go
kit.Run(root,
    kit.WithCapture(func(*kit.Ctx) []kit.Binding {
        return []kit.Binding{{Key: keys.ForceQuit(), Do: func(*kit.Ctx) tea.Cmd { return tea.Quit }, Hidden: true}}
    }),
    kit.WithFallback(func(*kit.Ctx) []kit.Binding {
        return []kit.Binding{help.Binding()}
    }),
)
```

### Paste and key release

`tea.PasteMsg`, `tea.PasteStartMsg`, `tea.PasteEndMsg` and
`tea.KeyReleaseMsg` go to the **deepest component on the focus path that
implements `Handler`**, and only to it. Text fields forward them to their
bubbles model.

## Bindings

```go
type Binding struct {
    Key          key.Binding     // keys and help text (bubbles/key)
    Do           func(c *kit.Ctx) tea.Cmd
    Hidden       bool            // acts, but is not shown in help
    Minor        bool            // shown only in the expanded help
    ClickOutside bool            // run by a click outside the top layer
}
```

| Field / state           | Dispatch              | Help                           |
| ----------------------- | --------------------- | ------------------------------ |
| normal                  | matches and runs `Do` | shown                          |
| `Hidden: true`          | matches and runs `Do` | not shown, but claims its keys |
| `Minor: true`           | matches and runs `Do` | only in the expanded help      |
| `Do == nil`             | never matches         | shown, and claims its keys     |
| `Key.SetEnabled(false)` | never matches         | not shown, claims nothing      |

A binding with `Do == nil` *documents* a key that something else handles,
typically the component's own `KeyEater`. For example, a multi-line editor
could declare `enter` as "new line" so the help shows it and hides an outer
`enter`. The
key itself is not consumed by the binding; it continues to the `KeyEater` of
the same component and, if that does not take it, outward.

`Do` receives the `Ctx` of the component that declared the binding, not the
leaf's.

**Write `Bindings` as a pure function of state.** It is called on every key
press and on every render of the help. To make a key conditional, return it
only when it applies, or disable it. Simplified from `form.TextArea`:

```go
func (t *TextArea) Bindings(c *kit.Ctx) []kit.Binding {
    var bs []kit.Binding
    if t.area.Line() == 0 { // only on the first line does "up" leave the area
        bs = append(bs, kit.Binding{Key: keys.UpArrow(), Do: form.Do(form.Prev), Hidden: true})
    }
    return bs
}
```

## Key help

`App.Help() []kit.HelpGroup` returns the bindings that would act right now.
It is built from the same scopes as dispatch:

1. Walk the scopes in dispatch order (capture, focus path leaf → root,
   fallback) and remember which keys are already *claimed*.
2. A binding is **shadowed** if every one of its keys was already claimed by
   an earlier binding. Shadowed bindings are left out, because pressing the
   key would trigger the earlier one.
3. Disabled bindings are skipped. Hidden bindings are not shown but still
   claim their keys.
4. Groups come out **most specific first** (leaf, ..., root, fallback), with
   the capture group **last**, since it is usually the least interesting.

So the help always tells the truth: if `enter` shows "select", pressing
`enter` selects.

`HelpGroup.Run(b)` triggers a binding of a group with the right `Ctx`, as if
its key had been pressed. `widget.KeyHelp` uses it to make help entries
clickable. See [7. Widgets and keys](07-widgets-and-keys.md#keyhelp).

## Focus

### The focus path

The focus path starts at the root of the **topmost modal layer** and follows
`FocusedChild()` as long as the returned component is a mounted child of the
current one. It is recomputed after every update.

```text
Root.FocusedChild() → Stack
Stack.FocusedChild() → Router
Router.FocusedChild() → ListPage     (the top page)
ListPage.FocusedChild() → Table      (leaf: FocusedChild missing or nil)
```

Everything on that chain is focused (`c.Focused()` is true) and contributes
bindings and possibly a title. Components *off* the path keep their state;
they are simply not asked for keys.

The path **ends before the first disabled component** (see
[Disabler](03-components.md#disabler)). Disabling a form inside a page makes
the page the leaf: the form's keys and help disappear, the page's stay.

### Moving focus

Focus is state of the containers: `Stack.Focus`, `Form`'s active element,
`Router`'s top page, your own fields. There are three ways to change it:

1. **Set the container's state** in a binding or callback, e.g.
   `stack.Focus = 2` or `router.Push(page)`. It takes effect in the same
   update.
2. **`c.Focus()`** from a component moves focus to itself. The runtime calls
   `FocusChild(child)` on every ancestor that implements `FocusSetter`, from
   the component up to the root.
3. **A mouse click** on a focusable component does the same as 2 (see
   below).

When the path changes, components that left it get `Blurred` and those that
joined get `Focused` (if they implement `Focuser`), in that order.

Opening a modal popup moves the focus path into the popup. All components of
the page below are blurred until it closes. Their own focus state is
untouched, so focus comes back to where it was.

## Mouse

Mouse support is opt-in per component and based on **placement**.

### Placement

`c.RenderAt(child, x, y, w, h)` records the child's screen rectangle for the
current frame (`x,y` are relative to the parent). Only placed components are
mouse targets. `c.Render(child, w, h)` draws without placing. Events over
that area go to the nearest placed ancestor instead. A child can only be
placed if its parent was placed in the same frame, so an unplaced component's
whole subtree is unplaced.

Layer roots are placed by the runtime (the root fills the screen, popups
their inner frame area). Containers in kit (`Stack`, `Router`, `Form`) place
their children.

Hit areas are valid for the **latest frame** only. A component that was not
drawn in the last frame cannot be hit. In tests, call `h.View()` before
clicking.

### Dispatch

1. Find the **deepest placed component** under the pointer in the topmost
   modal layer. Later children win overlaps. If it lies in a disabled
   subtree, the parent above the outermost disabled component takes its
   place.
2. On a **click**, walk up from it to the first component that takes keys
   (`Keyed`, `KeyEater` or `Focuser`) and focus it as `c.Focus()` would.
   Clicking a header or the key help therefore does not steal focus.
3. **Bubble** the event from the hit component up to the root. Each
   `MouseHandler` gets coordinates local to itself. The first one that
   returns `true` stops the bubbling.

Wheel, release and motion events bubble the same way without changing focus.
Motion events need a mouse mode that reports them; the default is
`tea.MouseModeCellMotion` (`kit.WithMouse` changes it).

### Click outside

A left click that hits nothing in the topmost popup, either outside it or on
its frame, is a *click outside*. The runtime runs the **first binding marked
`ClickOutside: true`** on the popup's focus path, leaf to root. If there is none,
the click does nothing. Capture and fallback bindings never count.

Only **harmless** actions may be marked: "Ok" on a message, "Close" on a
chooser, "Keep" in a delete confirmation. Never mark cancel, discard or
delete. A stray click must not throw away work. This is why a progress
popup has no click-outside action and only cancels on `esc` or its button.
`widget.Button.ClickOutside` sets the flag on a button's keys.

## Window title

`App.Title()` returns the focused title (see
[Titled](03-components.md#titled)). The terminal window title is
`prefix + sep + title`, where prefix and separator come from
`kit.WithTitle(prefix, sep)` (default separator `" | "`). Without a focused
title only the prefix is shown, and without a prefix only the title.

---

Previous: [3. Components](03-components.md) · Next: [5. Layers and popups](05-layers-and-popups.md)

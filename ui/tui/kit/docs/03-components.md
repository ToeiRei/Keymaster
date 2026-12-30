<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 3. Components

This chapter is the reference for writing a component: the interfaces the
runtime understands, the component lifecycle, and the `Ctx` handle.

## The interfaces

A component implements `Component` and any number of the optional
interfaces below. The runtime checks for each one with a type assertion, so
you only implement what you need.

| Interface      | Methods                                              | Called when                                                     |
| -------------- | ---------------------------------------------------- | --------------------------------------------------------------- |
| `Component`    | `Render(c, w, h) string`                             | the component is drawn                                          |
| `Container`    | `Children() []Component`, `FocusedChild() Component` | after every update (reconcile) and when the focus path is built |
| `FocusSetter`  | `FocusChild(child) bool`                             | a click or `Ctx.Focus` wants focus on a descendant              |
| `Mounter`      | `Mount(c) tea.Cmd`                                   | once, when the component enters the tree                        |
| `Unmounter`    | `Unmount(c)`                                         | once, when it leaves the tree                                   |
| `Handler`      | `Handle(c, msg) tea.Cmd`                             | addressed and broadcast messages arrive                         |
| `Keyed`        | `Bindings(c) []Binding`                              | every key press, every help render                              |
| `KeyEater`     | `HandleKey(c, k) (bool, tea.Cmd)`                    | a key on the focus path matched no binding of this component    |
| `MouseHandler` | `HandleMouse(c, ev) (bool, tea.Cmd)`                 | a mouse event hits the component or a descendant                |
| `Titled`       | `Title() string`                                     | the window title is computed                                    |
| `Focuser`      | `Focused(c)`, `Blurred(c)`                           | the component enters or leaves the focus path                   |
| `Disabler`     | `IsDisabled() bool`                                  | the focus path is built, a mouse event is dispatched            |
| `Guarded`      | `Unsaved() bool`                                     | someone asks before throwing the subtree away (`kit.Unsaved`)   |
| `Fullscreener` | `Fullscreen(c) bool`                                 | a popup root is drawn; true fills the window                    |

### Component

```go
Render(c *kit.Ctx, w, h int) string
```

Draw into at most `w` columns and `h` lines. The runtime cuts anything
larger, so overflow cannot break the layout, but you should still size the
output yourself to avoid clipped borders. Smaller output is fine. A parent
decides whether to pad it.

`Render` **must not change state** that affects behaviour. It is called
whenever a frame is drawn, sometimes several times per frame (a `Stack`
measures `Fit` items, and popups are rendered once to measure and once to
place). The accepted exception is layout caches the component needs for
mouse hits or paging, such as scroll offsets, click zones or the last
height. Give such caches a sensible value before the first render, because
input can arrive before anything was drawn.

A component whose size is zero in either direction is not rendered at all
(its `Render` is not called).

### Container

```go
Children() []kit.Component  // what is mounted right now
FocusedChild() kit.Component // where the focus path continues; nil ends it
```

After each update the runtime walks all `Children()` lists and mounts or
unmounts the difference (see [Lifecycle](#lifecycle)). A container must
return every child it renders *or* keeps alive. Pages under a router's top
page, for example, stay in `Children()` so their pending results still
arrive.

`FocusedChild()` must return one of the listed children, or `nil`. If it
returns something that is not a mounted child of this container, the focus
path simply ends here.

Listing a child does not draw it. Drawing happens in your `Render` with
`c.Render` or `c.RenderAt`. A listed child you do not draw is mounted, gets
messages and may be focused, but is invisible. That is legitimate, for
example a hidden `Hidden` form element or a page below the router's top.

### FocusSetter

```go
FocusChild(child kit.Component) bool
```

Lets the runtime move focus *into* a container. It is called when the user
clicks a focusable descendant, or when a component calls `c.Focus()`. The
runtime calls it on every ancestor from the target up to the root, each time
with the direct child on the way. Return `true` if you changed focus.
`Stack`, `Form` and `widget`-based containers implement it. A container
without it simply keeps its focus.

### Mounter and Unmounter

```go
Mount(c *kit.Ctx) tea.Cmd
Unmount(c *kit.Ctx)
```

`Mount` replaces Bubble Tea's `Init`. It runs once, after the component was
found in the tree and has its node. Start loads and timers here. `Mount` may
change the component's children; the runtime reconciles again until the tree
is stable.

`Unmount` runs once when the component left the tree. Right after it, the
component's `c.Context()` is cancelled. Use it to release resources the
context does not cover.

### Handler

```go
Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd
```

Receives:

- **addressed messages**: results of this component's own `c.Go` and
  `c.Send`;
- **broadcast messages**: everything that is not input and not addressed,
  such as `c.Emit` events, bubbles ticks and `tea.BackgroundColorMsg`. Every
  mounted component in every layer gets them, in tree order (bottom layer
  first, parents before children);
- **paste and key-release messages**, but only the deepest `Handler` on the
  focus path (see [4. Input and focus](04-input-and-focus.md)).

Key presses and mouse events are **not** delivered to `Handle`. They go to
`Bindings`, `HandleKey` and `HandleMouse`. `tea.WindowSizeMsg` is not
delivered either, because the size reaches you through `Render`.

### Keyed and KeyEater

```go
Bindings(c *kit.Ctx) []kit.Binding
HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd)
```

`Bindings` declares the keys a component handles while it is on the focus
path. `HandleKey` gets the keys no binding matched, typically for text input.
Returning `true` consumes the key. Both are described in detail in
[4. Input and focus](04-input-and-focus.md).

### MouseHandler

```go
HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd)
```

Receives mouse events over the component's placed area, with coordinates
local to the component. Returning `true` stops the event bubbling to
ancestors. See [4. Input and focus](04-input-and-focus.md#mouse).

```go
type MouseEvent struct {
    Kind   MouseKind     // MouseClick, MouseRelease, MouseWheel, MouseMotion
    X, Y   int           // relative to the receiving component
    Button tea.MouseButton
    Mod    tea.KeyMod
}
```

### Titled

```go
Title() string
```

The window title is the title of the **deepest** `Titled` component with a
non-empty title on the focus path of the topmost layer. If that layer has
none, the layers below are asked, top to bottom. The app adds its prefix
(`kit.WithTitle`). An empty title means "ask my ancestors".

### Focuser

```go
Focused(c *kit.Ctx)
Blurred(c *kit.Ctx)
```

Called after an update when the component joined or left the focus path.
Leaving happens when a popup opens above it, a router pushes another page,
and so on. Use it **only to update state**, for example to show or hide a
text cursor (`form.Text` focuses its `textinput` here). Do not start work or
open popups from it, because focus changes as a side effect of many things.
Load in `Mount`, from a binding, or on a broadcast event instead.

`Blurred` is only called while the component is still mounted. A component
that leaves the tree gets `Unmount`, not `Blurred`.

### Disabler

```go
IsDisabled() bool
```

A disabled component **and its whole subtree** take no input:

- the focus path ends before it, so it and its descendants get no keys, no
  paste and no help entries, and are `Blurred`; the parent above it becomes
  the leaf, so page keys like `esc` keep working;
- mouse events over it go to its parent, and clicks do not focus it;
- addressed and broadcast messages still arrive (`c.Go` results, ticks).

Containers keep their focus state, so focus returns to the same child when
it is enabled again. The state is read on every update, like `Bindings`:
just change the field.

Embed `kit.Disableable` to get a `Disabled bool` field and the method:

```go
type Panel struct {
    kit.Disableable
    // ...
}

p.Disabled = true
```

In `Render`, use `c.Disabled()`, which is also true when an ancestor is
disabled, to draw the component muted (`Styles.Muted`). `c.Focused()` is
false while disabled. All form elements, `form.Form` and the widgets that
take input embed `kit.Disableable`.

### Guarded

```go
Unsaved() bool
```

Reports unsaved changes in the component's subtree. Like `Title` it is a pure
function of state; nothing is registered or announced. `kit.Unsaved(comps...)`
walks `Children()` and stops at the first `Guarded` component, which answers
for everything below it. `layout.Router` uses it to ask before it leaves pages
(see [6. Layout](06-layout.md#unsaved-changes)); `form.Form` implements it.

## Lifecycle

```text
          listed in some Children() ──► node created ──► Mount(c)
                                                          │
                       renders, bindings, messages ◄──────┘
                                                          │
 no longer listed anywhere after an update ──► Unmount(c) ──► c.Context() cancelled
                                                          │
                       late c.Go results, OpenFor callbacks ──► dropped
```

### Identity

The runtime maps each component **pointer** to a node. Two consequences:

- Components must be pointer types (or at least comparable values that stay
  the same). Creating a fresh value on every `Children()` call would mount a
  new component each time and lose its state.
- A component can live at **one place** only. If the same pointer is listed
  twice, the second occurrence is ignored.

### Reconcile

After each update the runtime:

1. applies queued structural operations (opening/closing layers);
2. walks every layer's tree through `Children()`;
3. unmounts nodes that were not seen, then mounts new ones (calling
   `Mount`);
4. repeats from 2 while anything changed, because `Mount` may add children;
5. recomputes the focus path and calls `Blurred`/`Focused`.

All of that happens before Bubble Tea renders the next frame. Changes you make
in a callback therefore take effect within the same update. Do not wrap them
in `tea.Sequence` or send yourself a message to "apply" them.

### Detached rendering

You may render a component that is not listed in any `Children()`, for
example to measure it. The runtime then renders it *detached*: `Render`
works, `c.Theme()` works, but the component is not mounted. `Mount` does not
run, it gets no messages, and it is not a mouse target. Do not call `c.Go`,
`c.Open` and similar from such a render.

## Starting the app

```go
err := kit.Run(root, opts...)   // builds the App and runs a tea.Program
app := kit.New(root, opts...)   // only the tea.Model, e.g. for your own program or tests
```

| Option                       | Default                   | Effect                                         |
| ---------------------------- | ------------------------- | ---------------------------------------------- |
| `kit.WithTitle(prefix, sep)` | no prefix, `" \| "`       | window title prefix and separator              |
| `kit.WithTheme(t)`           | `theme.Default`           | initial theme                                  |
| `kit.WithCapture(fn)`        | none                      | bindings checked before the focus path         |
| `kit.WithFallback(fn)`       | none                      | bindings checked after the focus path          |
| `kit.WithMouse(mode)`        | `tea.MouseModeCellMotion` | mouse reporting mode                           |
| `kit.WithoutAltScreen()`     | alt screen on             | draw inline instead of on the alternate screen |

Until the first `tea.WindowSizeMsg` arrives, the app assumes 80×24.

`*kit.App` methods besides the `tea.Model` ones (`Init`, `Update`, `View`):

| Method               | Returns                                                            |
| -------------------- | ------------------------------------------------------------------ |
| `Content() string`   | the rendered screen (what `View` shows); refreshes mouse hit areas |
| `Help() []HelpGroup` | the bindings that act right now                                    |
| `Title() string`     | the focused title, without prefix                                  |
| `Theme()`, `Dark()`  | the current theme, whether the dark palette is used                |
| `SetTheme(t)`        | switch the theme                                                   |
| `Layers() int`       | number of open popups                                              |
| `LayerOpen(id) bool` | whether a popup is still open                                      |

## The Ctx handle

Every callback receives `c *kit.Ctx`, the component's handle to the runtime.
It is bound to the component's node, so `c.Go`, `c.Close` and the others
always act on behalf of *that* component.

| Method / function                            | What it does                                                               |
| -------------------------------------------- | -------------------------------------------------------------------------- |
| `c.ID() kit.ID`                              | the node id (unique for the app's lifetime)                                |
| `c.App() *kit.App`                           | the app, e.g. for `App().Help()` or `SetTheme`                             |
| `c.Mounted() bool`                           | whether the component is still in the tree                                 |
| `c.Context() context.Context`                | cancelled when the component unmounts                                      |
| `c.Size() (w, h int)`                        | the size granted by the last render                                        |
| `c.Theme() *theme.Styles`                    | the current styles                                                         |
| `c.Focused() bool`                           | whether the component is on the focus path                                 |
| `c.Disabled() bool`                          | whether the component or an ancestor is disabled (see `Disabler`)          |
| `c.Render(child, w, h) string`               | render a child without placing it (not a mouse target)                     |
| `c.RenderAt(child, x, y, w, h) string`       | render a child placed at `x,y` relative to this component (a mouse target) |
| `c.Go(fn) tea.Cmd`                           | run `fn(ctx)` off the loop; its message goes to this `Handle`              |
| `c.Send(msg) tea.Cmd`                        | deliver `msg` to this `Handle` (in a later update)                         |
| `c.Emit(msg) tea.Cmd`                        | broadcast `msg` to every mounted component                                 |
| `c.Open(comp, opts...) kit.LayerID`          | open `comp` in a new layer                                                 |
| `kit.OpenFor[T](c, comp, onResult, opts...)` | open a popup and receive its `Resolve` value                               |
| `c.Close()`                                  | close the layer this component lives in                                    |
| `c.Resolve(v)`                               | close the own layer and pass `v` to the opener                             |
| `c.CloseLayer(id)`                           | close a layer by id, e.g. one this component opened                        |
| `c.Focus()`                                  | move focus to this component through the ancestors' `FocusSetter`s         |
| `kit.Nearest[T](c) (T, bool)`                | the closest ancestor (or the component itself) of type `T`                 |

Notes:

- `Go`, `Send` and `Emit` return a `tea.Cmd`. Nothing happens until you
  return that command from your callback.
- `c.Go`'s function gets the component's context. Check it in long work:
  the user may close the page while it runs.
- `kit.Nearest` finds services up the tree without passing them down, for
  example `kit.Nearest[*layout.Router](c)` to push a page, or the form an
  element belongs to (`form.Act` uses this).
- `c.Focused()` is usually what `Render` uses to choose between a
  focused and an unfocused style.
- `Close`, `Resolve` and `CloseLayer` on the root layer do nothing; layer 0
  cannot close.

## Asserting interfaces

Because the runtime only discovers interfaces by type assertion, a typo in a
method signature silently disables a feature. Assert every interface you
implement on purpose, directly below the type:

```go
type Popup struct{ /* ... */ }

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup)(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup)(nil)
```

---

Previous: [2. Tutorial](02-tutorial.md) · Next: [4. Input and focus](04-input-and-focus.md)

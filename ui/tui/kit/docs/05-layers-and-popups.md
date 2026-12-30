<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 5. Layers and popups

This chapter explains layers, how popups are opened, closed and drawn, and how
results get back to the component that opened them.

## Layers

The app draws a stack of **layers**. Layer 0 holds the root component and
never closes. Every popup is one more layer on top, with its own component
tree.

```text
 layer 2   ┌ message ┐          topmost modal: gets input, drawn normally
 layer 1   ┌ progress popup ┐   below a modal: dimmed, no input, still runs
 layer 0   root page          below a modal: dimmed, no input, still runs
```

| Property (`kit.LayerOpt`) | Default | Option             | Effect                                                                |
| ------------------------- | ------- | ------------------ | --------------------------------------------------------------------- |
| modal                     | yes     | `kit.NonModal()`   | a modal layer takes focus and input; everything below it is dimmed    |
| framed                    | yes     | `kit.Unframed()`   | draws the themed border and padding (`Styles.Frame`) around the popup |
| close callback            | none    | `kit.OnClose(fn)`  | `fn` runs when the layer closes, however it closed                    |
| fullscreen                | no      | `kit.Fullscreen()` | the popup fills the whole window instead of fitting its content       |

Input goes to the **topmost modal layer** only. A non-modal layer is drawn on
top but never takes focus or keys, which suits a toast or a status overlay.
Layers below the topmost modal one are drawn dimmed (colors stripped, theme
`Dim` color). Non-modal layers above it are drawn normally.

All layers stay **mounted** while they are open. Addressed results and
broadcasts reach components in covered layers, so a page below a popup keeps
loading and a covered progress popup keeps working.

### Size and position

The runtime sizes popups to their content:

1. It offers the popup the window size minus a margin (2 columns left and
   right, 1 line top and bottom) minus the frame.
2. It renders the popup once and measures the result.
3. It centres a box of exactly that size on the screen and renders the popup
   again at that size, placing it for mouse hits.

A `kit.Fullscreen()` popup skips the measuring: it gets the whole window
minus the frame and is placed at 0,0. `App.Size()` returns the window size;
`App.PopupSize(fullscreen)` the most a popup's content gets either way.

A popup root implementing `kit.Fullscreener` (`Fullscreen(c) bool`) decides
on every frame instead, so it can switch when the window is resized, e.g.
fill the window only when its content fits nowhere else.

A popup's `Render` should therefore return only the size it needs, not pad
itself to the offered `w`/`h`. If it needs a minimum width, it should enforce
that itself (`message` uses at least 20 columns for its text, for example).
`form.Form` has `.Compact()` for this purpose.

## Opening a popup

### `c.Open`

```go
id := c.Open(comp, opts...) // returns a kit.LayerID
```

Opens `comp` in a new layer and returns its id. The layer is added within the
current update, as part of settle, so its root is mounted and focused before
the next frame. Keep the id if the opener should be able to close it again:

```go
c.CloseLayer(id)        // close it from the outside
c.App().LayerOpen(id)   // still open?
```

### `kit.OpenFor`: popups with a result

```go
kit.OpenFor[T](c, comp, onResult func(T) tea.Cmd, opts...) kit.LayerID
```

Inside the popup, `c.Resolve(v)` closes the popup's layer and hands `v` to
`onResult`. The rules:

| Situation                                            | `onResult` runs?                            |
| ---------------------------------------------------- | ------------------------------------------- |
| popup calls `c.Resolve(v)` with `v` of type `T`      | yes, with `v`                               |
| popup calls `c.Resolve(nil)`                         | yes, with the zero `T` (e.g. a nil `error`) |
| popup calls `c.Resolve(v)` with another type         | no                                          |
| popup calls `c.Close()` or is closed by `CloseLayer` | no                                          |
| the opener was unmounted meanwhile                   | no                                          |

The last rule makes results safe: if the user left the page that opened a
popup, the callback does not touch a dead page. `kit.OnClose` can be combined
with `OpenFor`; both run.

The callback runs inside an update, so it may change state, open further
popups or push pages directly.

### Closing

| Call               | Closes                                   | Result            |
| ------------------ | ---------------------------------------- | ----------------- |
| `c.Close()`        | the layer the calling component lives in | not resolved      |
| `c.Resolve(v)`     | the layer the calling component lives in | resolved with `v` |
| `c.CloseLayer(id)` | the layer with that id                   | not resolved      |

`Close` and `Resolve` always close **the caller's own layer**, never "the top
one". A button deep inside a popup can call `c.Resolve(...)` directly. When
popups stack, each one closes only itself. Called from layer 0, both do
nothing.

When a layer closes, its whole tree is unmounted (`Unmount`, contexts
cancelled). Focus returns to the next modal layer down, exactly where it was.

`App.Layers()` returns the number of open popups (layer 0 not counted).

## Click outside

A left click outside the topmost popup, or on its frame, runs the first
binding with `ClickOutside: true` on the popup's focus path (leaf to root). If
there is none, the click does nothing. Mark only harmless actions. See
[4. Input and focus](04-input-and-focus.md#click-outside).

## Writing a popup

A popup is a normal component. Typical shape:

```go
type Popup struct {
    Text    fmt.Stringer
    buttons *widget.Buttons
}

func (p *Popup) Title() string                { return i18n.T("popup.severity_info") }
func (p *Popup) Children() []kit.Component    { return []kit.Component{p.buttons} }
func (p *Popup) FocusedChild() kit.Component  { return p.buttons }

func (p *Popup) Render(c *kit.Ctx, w, h int) string {
    text := lipgloss.NewStyle().Width(min(w, 40)).Render(p.Text.String())
    tw := lipgloss.Width(text)
    return text + "\n\n" + c.RenderAt(p.buttons, 0, lipgloss.Height(text)+1, tw, 1)
}
```

Guidelines:

- Implement `Titled`, so the window title shows what the popup is about.
- Offer a package-level `Open(c, ...)` helper that builds the popup and calls
  `c.Open` or `kit.OpenFor`, so callers do not deal with layer options.
- Give it an `esc` binding (often via a button's `Keys`) that closes it.
- Run background work with `c.Go` from `Mount`. The popup's context is
  cancelled when it closes.

## Ready-made popups

These live in `ui/tui/kit/widget/popup` and show the patterns above:

| Package    | Call                                                                          | Purpose                                                                 |
| ---------- | ----------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `message`  | `message.Open(c, message.Error, text, onClose)`                               | a message with an Ok button (closes on a click outside)                 |
| `choice`   | `choice.Open(c, question, choice.Choice{Label, Keys, ClickOutside, Do}, ...)` | a question with buttons, e.g. a delete confirmation                     |
| `choose`   | `choose.New(title, items, label).Current(i).Open(c, onPick)`                  | pick one item from a list (closes on a click outside)                   |
| `progress` | `progress.New(progress.Bar, title, work).Cancellable().Open(c, onDone)`       | run `work(ctx, report)` with a spinner or bar; `onDone` gets its result |

`progress` is a good example of a popup with async work. `Mount` starts
`work` with `c.Go` and listens for `report` calls in a second `c.Go`. When the
work finishes, the popup calls `c.Resolve(result)`, which reaches `onDone`
through `kit.OpenFor`. Its context is cancelled on close, so cancellable work
stops.

`choose` also groups its items like a list (`.Groups(levels...)`) and can
filter them by what the user types (`.Search()`, matching the labels;
backspace takes a character back). While it searches, the list leaves the
printable keys to the popup (`List.Typing`), so `j` and `k` type instead of
moving; the arrows still move:

```go
choose.New(title, options, label).Groups(byKind).Search().Current(i).Open(c, set)
```

`.Columns(cols...)` shows the items as a table with a header instead of the
label; the popup is as wide as the columns need, `Cell`
draws styled cells, and search matches the text of every column.

---

Previous: [4. Input and focus](04-input-and-focus.md) · Next: [6. Layout](06-layout.md)

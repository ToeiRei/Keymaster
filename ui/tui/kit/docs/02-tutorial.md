<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 2. Tutorial: a first page

This chapter builds a small "notes" page in six steps. It loads notes in the
background, shows them in a list with key help below, asks for confirmation
in a popup before it deletes a note, and gets a test. Each step adds one
concept. All code here compiles and the test passes.

Imports used throughout:

```go
import (
    "context"
    "fmt"
    "slices"

    "charm.land/bubbles/v2/key"
    tea "charm.land/bubbletea/v2"
    "github.com/toeirei/keymaster/v2/ui/i18n"
    "github.com/toeirei/keymaster/v2/ui/tui/kit"
    "github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
    "github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
    "github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)
```

## Step 1: a component

A component is a pointer type with a `Render` method. `Render` receives a
`*kit.Ctx` and the width and height its parent grants. It returns a string.
The runtime cuts the string to that size, so it never draws outside.

```go
type Greeting struct{ Name string }

func (g *Greeting) Render(c *kit.Ctx, w, h int) string {
    return c.Theme().Title.Render("Hello, " + g.Name)
}

func main() {
    _ = kit.Run(&Greeting{"world"})
}
```

`c.Theme()` returns the styles of the current theme. Components never use
color literals; see [9. Theming and i18n](09-theming-and-i18n.md).

## Step 2: keys

A component that implements `kit.Keyed` declares its key bindings. The same
list drives what a key press does *and* what the key help shows, so the two
cannot drift apart.

```go
type Counter struct{ n int }

func (k *Counter) Bindings(c *kit.Ctx) []kit.Binding {
    inc := key.NewBinding(key.WithKeys("+"), key.WithHelp("+", "increment"))
    dec := key.NewBinding(key.WithKeys("-"), key.WithHelp("-", "decrement"))
    dec.SetEnabled(k.n > 0) // disabled bindings neither act nor show up
    return []kit.Binding{
        {Key: inc, Do: func(*kit.Ctx) tea.Cmd { k.n++; return nil }},
        {Key: dec, Do: func(*kit.Ctx) tea.Cmd { k.n--; return nil }},
    }
}

func (k *Counter) Render(c *kit.Ctx, w, h int) string {
    return fmt.Sprintf("count: %d", k.n)
}
```

`Bindings` runs on every key press and every render. Build the list from the
current state, as `dec` does here, instead of toggling bindings from
elsewhere.

## Step 3: a container

To place the counter above a key help line, we need a container. A container
implements `kit.Container`: `Children()` lists what is mounted, and
`FocusedChild()` says where focus continues. `layout.Stack` is a ready-made
container that stacks items vertically or horizontally.

```go
type Page struct {
    stack *layout.Stack
    help  *widget.KeyHelp
}

func NewPage(body kit.Component) *Page {
    p := &Page{help: widget.NewKeyHelp()}
    p.stack = layout.NewStack(layout.Vertical,
        layout.Item{Comp: body, Size: layout.Flex(1)},  // takes the rest
        layout.Item{Comp: p.help, Size: layout.Fit()},   // as tall as it renders
    )
    return p
}

func (p *Page) Children() []kit.Component   { return []kit.Component{p.stack} }
func (p *Page) FocusedChild() kit.Component { return p.stack }
func (p *Page) Title() string               { return "Counter" } // kit.Titled

func (p *Page) Render(c *kit.Ctx, w, h int) string {
    return c.RenderAt(p.stack, 0, 0, w, h)
}
```

Points to note:

- `c.RenderAt(child, x, y, w, h)` renders a child *and* records where it sits,
  which makes it a mouse target. `c.Render(child, w, h)` only draws it.
- The stack focuses item 0 (the body) by default, so the counter's keys work.
- `widget.KeyHelp` reads `App.Help()` on every render: it shows the counter's
  bindings while the counter is focused, with no wiring.
- `Title()` makes "Counter" the window title while the page is on the focus
  path.

`kit.Run(NewPage(&Counter{}))` now shows the counter with `+ increment`
below it. The `- decrement` entry only appears after the first `+`.

## Step 4: loading data in the background

Real pages load data. `Mount` runs once when the component enters the tree,
and `c.Go` runs a function off the UI loop and delivers its result to *this*
component's `Handle`:

```go
type loaded struct {
    notes []string
    err   error
}

type Notes struct {
    Load    func(ctx context.Context) ([]string, error)
    list    *widget.List[string]
    err     error
    loading bool
}

func NewNotes(load func(ctx context.Context) ([]string, error)) *Notes {
    n := &Notes{Load: load}
    n.list = widget.NewList(nil, func(s string) string { return s }, n.remove)
    return n
}

func (n *Notes) Mount(c *kit.Ctx) tea.Cmd { return n.reload(c) }

func (n *Notes) reload(c *kit.Ctx) tea.Cmd {
    n.loading = true
    return c.Go(func(ctx context.Context) tea.Msg {
        notes, err := n.Load(ctx) // ctx is cancelled when Notes unmounts
        return loaded{notes, err}
    })
}

func (n *Notes) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
    if m, ok := msg.(loaded); ok {
        n.loading, n.err = false, m.err
        n.list.SetItems(m.notes)
    }
    return nil
}

func (n *Notes) Bindings(c *kit.Ctx) []kit.Binding {
    return []kit.Binding{{Key: keys.Reload(), Do: n.reload}}
}

func (n *Notes) Children() []kit.Component   { return []kit.Component{n.list} }
func (n *Notes) FocusedChild() kit.Component { return n.list }

func (n *Notes) Render(c *kit.Ctx, w, h int) string {
    switch {
    case n.loading:
        return c.Theme().Muted.Render("loading...")
    case n.err != nil:
        return c.Theme().Error.Render(n.err.Error())
    }
    return c.RenderAt(n.list, 0, 0, w, h)
}
```

What happens here:

- The `loaded` message is *addressed*. It reaches only this `Notes`, even if
  a popup covers it at that moment. If `Notes` was unmounted in the meantime,
  the result is dropped and `ctx` was cancelled.
- `keys.Reload()` is a shared binding (`r`) whose help text is translated.
- The focus path is now `Page → Stack → Notes → List`. The list's keys
  (up/down/enter) are checked first, then `r` from `Notes`. The help shows
  both groups, the most specific first.

## Step 5: a confirmation popup

Selecting a note (enter or a click) should ask before deleting it. A popup is
an ordinary component opened in a new layer. `kit.OpenFor` opens it and
registers a typed callback. The popup answers with `c.Resolve(v)`, which
closes its own layer and hands `v` to the callback.

```go
type Confirm struct {
    Question fmt.Stringer
    buttons  *widget.Buttons
}

func NewConfirm(q fmt.Stringer) *Confirm {
    p := &Confirm{Question: q}
    p.buttons = widget.NewButtons(
        widget.Button{
            Label: i18n.RawText("Keep"), Keys: []key.Binding{keys.Cancel()},
            ClickOutside: true, // a click outside the popup presses "Keep"
            Press: func(c *kit.Ctx) tea.Cmd { c.Resolve(false); return nil },
        },
        widget.Button{
            Label: i18n.RawText("Delete"),
            Press: func(c *kit.Ctx) tea.Cmd { c.Resolve(true); return nil },
        },
    )
    return p
}

func (p *Confirm) Children() []kit.Component   { return []kit.Component{p.buttons} }
func (p *Confirm) FocusedChild() kit.Component { return p.buttons }

func (p *Confirm) Render(c *kit.Ctx, w, h int) string {
    return p.Question.String() + "\n\n" + c.RenderAt(p.buttons, 0, 2, w, 1)
}

// the list's OnActivate; without Multi it gets exactly one item
func (n *Notes) remove(c *kit.Ctx, picked []string) tea.Cmd {
    note := picked[0]
    kit.OpenFor(c, NewConfirm(i18n.RawText("Delete "+note+"?")), func(ok bool) tea.Cmd {
        if ok {
            n.list.SetItems(slices.DeleteFunc(n.list.Items(), func(s string) bool { return s == note }))
        }
        return nil
    })
    return nil
}
```

The runtime frames the popup, centres it, dims the page below and moves focus
into it. Keys now go only to the popup. When it resolves, the layer closes
and focus returns to the list. Only harmless actions such as "Keep" may be
marked `ClickOutside`; see [5. Layers and popups](05-layers-and-popups.md#click-outside).

In the real application you would use the ready-made `choice` popup from
`ui/tui/kit/widget/popup/choice` instead of writing `Confirm` yourself.

## Step 6: a test

`kittest` runs the app like a real program: commands run concurrently and
their messages are fed back. Gate the background load with a channel, so the
test decides when it finishes:

```go
func TestNotes(t *testing.T) {
    release := make(chan struct{})
    notes := NewNotes(func(ctx context.Context) ([]string, error) {
        <-release
        return []string{"milk", "eggs"}, nil
    })
    h := kittest.New(t, NewPage(notes)) // mounts at 80x24

    if !strings.Contains(h.View(), "loading") {
        t.Fatal("expected loading state")
    }
    close(release)
    h.Settle() // wait until the result has been handled

    h.Press("enter") // select "milk"
    if h.App.Layers() != 1 {
        t.Fatal("confirm popup not open")
    }
    h.Press("right") // focus "Delete"
    h.Press("enter")
    if h.App.Layers() != 0 || len(notes.list.Items()) != 1 {
        t.Fatalf("delete failed: %v", notes.list.Items())
    }
}
```

## What you have used

| Concept                                       | Where it is explained                           |
| --------------------------------------------- | ----------------------------------------------- |
| `Render`, `Ctx`, lifecycle, `Mount`, `Handle` | [3. Components](03-components.md)               |
| bindings, help, focus path, mouse             | [4. Input and focus](04-input-and-focus.md)     |
| `OpenFor`, `Resolve`, click outside           | [5. Layers and popups](05-layers-and-popups.md) |
| `Stack`, `Router`                             | [6. Layout](06-layout.md)                       |
| `List`, `Buttons`, `KeyHelp`, `keys`          | [7. Widgets and keys](07-widgets-and-keys.md)   |
| `kittest`                                     | [10. Testing](10-testing.md)                    |

---

Previous: [1. Overview](01-overview.md) · Next: [3. Components](03-components.md)

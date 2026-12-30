<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# kit: TUI component runtime

`kit` is the component runtime of the keymaster TUI, built on Bubble Tea v2.
You write small components (pointer types with a `Render` method plus a few
optional interfaces), and kit mounts them, routes keys, mouse events and
async results, derives focus, key help and the window title, and stacks
popups on top. The TUI built on it lives in `ui/tui`.

```sh
go run ./ui/tui/maintest             # the TUI with the developer test menu
keymaster --test                     # same, through the CLI (hidden flag)
go test ./ui/tui/kit/...
```

## A taste

```go
type Counter struct{ n int }

func (k *Counter) Render(c *kit.Ctx, w, h int) string {
    return c.Theme().Title.Render(fmt.Sprintf("count: %d", k.n))
}

func (k *Counter) Bindings(c *kit.Ctx) []kit.Binding {
    inc := key.NewBinding(key.WithKeys("+"), key.WithHelp("+", "increment"))
    return []kit.Binding{{Key: inc, Do: func(*kit.Ctx) tea.Cmd { k.n++; return nil }}}
}

func main() { _ = kit.Run(&Counter{}) }
```

The same `Bindings` list decides what `+` does and what the key help shows,
so the two cannot drift apart.

## Packages

| Package           | Contents                                                                   |
| ----------------- | -------------------------------------------------------------------------- |
| `kit`             | `App` runtime, `Ctx`, component interfaces, layers, key and mouse dispatch |
| `kit/layout`      | `Stack` (fixed/flex/fit/func sizes), `Router` (page stack)                 |
| `kit/widget`      | `KeyHelp`, `Buttons`, `Chips`, `List`, `Table`, `Spinner`, `ProgressBar`   |
| `kit/widget/form` | `Form[T]`, a composite widget, and its elements; maps to structs or maps   |
| `kit/widget/popup` | ready-made popups: `message`, `choice`, `choose`, `progress`              |
| `kit/widget/crud` | fluent list page with create/edit pages, delete, actions, search, filters |
| `kit/theme`       | palettes (light/dark), derived styles, one file per built-in theme         |
| `kit/keys`        | shared key bindings with translated help texts                             |
| `kit/kittest`     | test harness that drives an `App` like a `tea.Program`                     |

## Documentation

Read in order; each chapter builds on the previous ones.

1. [Overview](docs/01-overview.md): why kit exists, the mental model, glossary
2. [Tutorial](docs/02-tutorial.md): build a page with async loading, a popup
   and a test
3. [Components](docs/03-components.md): interfaces, lifecycle, the `Ctx`
   handle
4. [Input and focus](docs/04-input-and-focus.md): message routes, key
   dispatch, help, focus, mouse
5. [Layers and popups](docs/05-layers-and-popups.md): `Open`, `OpenFor`,
   `Resolve`, click outside
6. [Layout](docs/06-layout.md): `Stack` and `Router`
7. [Widgets and keys](docs/07-widgets-and-keys.md): the widget set and the
   shared bindings
8. [Forms](docs/08-forms.md): `Form[T]`, elements, data mapping
   - 8.1 [Form structure](docs/08-1-form-structure.md): how the package works inside
   - 8.2 [Custom elements](docs/08-2-custom-elements.md): writing and using your own elements
9. [Theming and i18n](docs/09-theming-and-i18n.md): palettes, styles,
   translated texts
10. [Testing](docs/10-testing.md): `kittest`
11. [Internals](docs/11-internals.md): how one update runs (optional)
12. [Rules, pitfalls and building blocks](docs/12-rules-and-porting.md): the
    checklist and notes on crud and deploy

Short on time? Read the [Overview](docs/01-overview.md) and the
[Tutorial](docs/02-tutorial.md), then keep
[Rules, pitfalls and building blocks](docs/12-rules-and-porting.md) open while you
work.

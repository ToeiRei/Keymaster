<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# 9. Theming and i18n

This chapter covers colors (package `kit/theme`) and how texts stay
translatable.

## Rule of thumb

Components never contain color literals and never store translated strings.
Colors come from `c.Theme()` and texts are `fmt.Stringer`s resolved when
drawn. Then switching theme, terminal background or language takes effect on
the next frame, with nothing to refresh.

## Palette, Theme, Styles

```text
Theme ──(dark?)──► Palette ──NewStyles──► *Styles ──► c.Theme()
```

A **`Palette`** is a set of semantic colors for one background brightness:

| Token                                 | Used for                                     |
| ------------------------------------- | -------------------------------------------- |
| `Text`                                | normal text                                  |
| `Muted`                               | secondary text, placeholders, decoration     |
| `Accent`                              | selection background, focused prompts        |
| `AccentText`                          | text on an `Accent` background               |
| `Success`, `Warning`, `Error`, `Info` | status colors                                |
| `Border`                              | frames and rules                             |
| `Dim`                                 | everything below a modal popup               |
| `HelpKey`, `HelpDesc`, `HelpSep`      | the key help                                 |

A **`Theme`** has a name and two palettes, `Light` and `Dark`.
`theme.Palette(dark)` picks one.

**`Styles`** are ready-made lipgloss styles derived from a palette by
`theme.NewStyles(p)`. This is what components use:

| Style                                 | Derived as                             | Typical use                                         |
| ------------------------------------- | -------------------------------------- | --------------------------------------------------- |
| `Text`                                | fg `Text`                              | body text                                           |
| `Muted`                               | fg `Muted`                             | hints, placeholders, brackets and prompts           |
| `Bold`                                | bold                                   | emphasis                                            |
| `Title`                               | bold                                   | headings, table header                              |
| `SectionTitle`                        | fg `Info`, bold                        | section headings                                    |
| `Value`                               | fg `Success`, bold                     | highlighted values                                  |
| `Success`, `Warning`, `Error`, `Info` | fg of that color, bold                 | status texts                                        |
| `Selected`                            | fg `AccentText` on bg `Accent`         | cursor row while focused                            |
| `SelectedParent`                      | fg `Accent`                            | cursor row while unfocused, focused labels, spinner |
| `Button`                              | fg `Text`                              | unfocused button                                    |
| `ButtonFocused`                       | fg `AccentText` on bg `Accent`, bold   | focused button                                      |
| `ButtonDisabled`                      | fg `Muted`, faint                      | disabled buttons and form elements                  |
| `Frame`                               | normal border in `Border`, padding 0/1 | popup frame                                         |
| `Rule`                                | border style in `Border`               | separators                                          |
| `Dim`                                 | fg `Dim`                               | layers below a modal popup                          |
| `HelpKey`, `HelpDesc`, `HelpSep`      | fg of that token                       | key help                                            |

`Styles.Palette` gives access to the raw colors, for components that need a
`color.Color` (the progress bar uses `Palette.Accent`).

## Built-in themes

Each theme lives in its own file in `kit/theme`. `theme.Builtin()` returns
them in display order (a fresh slice, for a settings menu):

| Theme              | Name          | Light / dark                |
| ------------------ | ------------- | --------------------------- |
| `theme.Catppuccin` | `catppuccin`  | Latte / Mocha               |
| `theme.Gruvbox`    | `gruvbox`     | light / dark, medium        |
| `theme.Nord`       | `nord`        | Snow Storm / Polar Night    |
| `theme.Solarized`  | `solarized`   | light / dark                |
| `theme.RosePine`   | `rose-pine`   | Dawn / Main                 |
| `theme.TokyoNight` | `tokyo-night` | Day / Night                 |
| `theme.Mono`       | `mono`        | terminal colors plus grays  |

`theme.Default` is `Catppuccin`. The palettes are open colorschemes; sources
and licenses are in [`kit/theme/NOTICE.md`](../theme/NOTICE.md). Only add a
scheme whose license allows it, and list it there.

## Base palettes

Colorschemes publish surfaces and hues, not semantic tokens. A **`Base`**
holds them and `theme.FromBase(b)` maps them onto a `Palette`:

| Base field               | Tokens                        |
| ------------------------ | ----------------------------- |
| `Bg`                     | `AccentText`                  |
| `Surface`                | `Dim`, `HelpSep`              |
| `Overlay`                | `Border`, `HelpDesc`          |
| `Subtle`                 | `Muted`, `HelpKey`            |
| `Fg`                     | `Text`                        |
| `Red`, `Green`, `Yellow` | `Error`, `Success`, `Warning` |
| `Cyan`                   | `Info`                        |
| `Accent`                 | `Accent`                      |

`Blue` is kept for schemes and tokens that need it later.

```go
var Mine = theme.Theme{Name: "mine", Light: theme.FromBase(light), Dark: theme.FromBase(dark)}
```

## Custom and derived themes

A theme is a plain value; nothing is registered globally. An app builds its
own list, e.g. `append(theme.Builtin(), mine)`, and looks a theme up by name
with `theme.Find(list, name)` (for a stored choice).

`t.Derive(name, f)` copies a theme and lets `f` change both palettes:

```go
contrast := theme.Nord.Derive("nord-contrast", func(p *theme.Palette, dark bool) {
	if dark {
		p.Muted = p.Text
	}
})
```

## Choosing and switching

- `kit.WithTheme(t)` sets the initial theme (default: `theme.Default`).
- `app.SetTheme(t)` switches it at runtime (`c.App().SetTheme(t)` from a
  component). It shows on the next render.
- `app.Theme()` returns the current theme; `app.Dark()` whether the dark
  palette is in use.

The app asks the terminal for its background color at startup
(`tea.RequestBackgroundColor`). Until the answer arrives, **dark** is
assumed. The answer (`tea.BackgroundColorMsg`) switches the palette and is
then broadcast, in case a component cares.

### Adding a token

1. Add the color to `theme.Palette`, map it in `FromBase` (add a `Base`
   field only if no existing one fits) and fill it in `Mono`, which sets
   its palettes directly.
2. If components should use it as a style, add a field to `theme.Styles` and
   derive it in `NewStyles`.

## Texts and i18n

Labels, titles and messages are `fmt.Stringer`s from `ui/i18n`:

```go
i18n.Text("popup.ok")             // translated when String() is called
i18n.Text("some.key", data)       // with template data
i18n.RawText("literal")           // untranslated, e.g. user data
i18n.Join(" · ", a, b)            // lazily joined Stringers
```

Since `Render`, `Bindings` and `Title` run every frame, calling `String()`
(or `i18n.T(...)`) there always yields the current language. After
`i18n.SetLang`, the next frame shows the new language. **Never** translate in
a constructor and keep the string.

Key help texts come from `kit/keys`, which builds bindings on each call (see
[7. Widgets and keys](07-widgets-and-keys.md#shared-keys-kitkeys)). A new
translation key must be added to all locale files in
`locales/active.{en,de,art-x-ang}.yaml` at the repository root.

---

Previous: [8.2 Custom elements](08-2-custom-elements.md) · Next: [10. Testing](10-testing.md)

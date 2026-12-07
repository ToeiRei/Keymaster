# kit – TUI component runtime

`kit` is the component system the TUI is moving to (Bubble Tea v2). It replaces
`util.Model`, `stack`, `router`, `popup.Injector` and the keymap/title
announcements of the old `ui/tui`. Views built on it live in `ui/tui/next`.

```
go run ./ui/tui/next/maintest        # new TUI with the developer test menu
keymaster --next-tui [--test]        # same, through the CLI (hidden flag)
```

| Package       | Contents                                                       |
| ------------- | -------------------------------------------------------------- |
| `kit`         | `App` runtime, `Ctx`, interfaces, layers, key and mouse dispatch |
| `kit/layout`  | `Stack` (fixed/flex/fit/func sizes), `Router` (page stack)     |
| `kit/widget`  | `KeyHelp`, `Buttons`, `List`, `Table`, `Spinner`, `ProgressBar` |
| `kit/form`    | `Form[T]` container and its elements (text, textarea, checkbox, button, label, picker, ...) |
| `kit/theme`   | `Theme` (light/dark palettes), derived `Styles`; `Default`, `Mono` |
| `kit/keys`    | shared key bindings with lazily translated help texts          |
| `kit/kittest` | test harness that drives an `App` like a `tea.Program`         |

## Model

One `kit.App` is the only `tea.Model`. Components are **pointer types** (they
are tracked by identity) implementing `Render` plus any optional interface:

| Interface      | Purpose                                                          |
| -------------- | ---------------------------------------------------------------- |
| `Component`    | `Render(c, w, h) string` – draw into the granted size            |
| `Container`    | `Children()` are mounted; `FocusedChild()` continues the focus path |
| `FocusSetter`  | lets clicks and `Ctx.Focus` move focus to a child                |
| `Mounter`      | `Mount(c)` once when entering the tree (replaces `Init`)         |
| `Unmounter`    | `Unmount(c)` once when leaving; `c.Context()` is cancelled after |
| `Handler`      | addressed and broadcast messages                                 |
| `Keyed`        | `Bindings(c) []Binding` – drives key dispatch **and** key help   |
| `KeyEater`     | keys no binding matched, e.g. text inputs; return true to consume |
| `MouseHandler` | mouse events over the component, local coordinates               |
| `Titled`       | window title while on the focus path                             |
| `Focuser`      | told when entering/leaving the focus path (state only)           |

The runtime walks `Children()` after every update and mounts or unmounts what
appeared or disappeared. Pushing a page, opening a popup or dropping an item
from a stack therefore needs no extra plumbing.

## Messages

Every message takes exactly one of three routes:

1. **Input** (keys, mouse, paste) follows the focus path of the topmost modal
   layer. Order for keys: capture bindings (`WithCapture`, e.g. `ctrl+c`), then
   from the focused leaf to the root (bindings first, then `KeyEater`), then
   fallback bindings (`WithFallback`, e.g. `?`). The first match consumes the
   key. Layers below a modal popup never see input.
2. **Addressed** messages come from `c.Go(fn)` and `c.Send(msg)` and reach only
   that component's `Handle`, even while a popup covers it. If the component
   is gone, the message is dropped.
3. **Everything else** is broadcast to every mounted component in every layer
   (`c.Emit(msg)`, bubbles ticks that filter by their own id, app events).

`tea.WindowSizeMsg` is not passed on: `Render` receives its size, and
`c.Size()` returns the size of the last render.

## Rules

- Async work goes through `c.Go`. Its context is cancelled on unmount; check it.
- Structural changes (`c.Open`, `c.Close`, `c.Resolve`, router push/pop, stack
  focus) apply within the same update. Do not wrap them in `tea.Sequence`.
- Never announce key maps or titles. Return them from `Bindings`/`Title`; they
  are read on every render, so they are always current and translated.
- `Focused`/`Blurred` must not start work or open popups. Load in `Mount`, on a
  binding, or on a broadcast event.
- `Render` should not change state. Caching layout data needed for mouse hits
  (zones, scroll offsets) is the accepted exception.
- Texts are `fmt.Stringer` (`i18n.Text`) or resolved in `Render`/`Bindings`,
  never stored as translated strings. Colors come from `c.Theme()`, never literals.
- A binding with `Do == nil` only documents a key handled elsewhere. Disabled
  bindings (`key.Binding.SetEnabled(false)`) neither act nor show up.

## Popups

```go
id := c.Open(comp)                                       // close with c.CloseLayer(id)
kit.OpenFor(c, comp, func(v T) tea.Cmd { ... })          // popup calls c.Resolve(v)
message.Open(c, message.Error, text, nil)
choose.Open(c, title, items, label, current, onPick)
choice.Open(c, question, choice.Choice{...}, ...)        // yes/no style questions
progress.Open(c, progress.Bar, title, work, onDone, progress.Cancellable())
```

Inside a popup, `c.Close()` and `c.Resolve(v)` close the popup's own layer,
never whichever is on top. Popups stack: each keeps receiving its own results,
so a covered progress popup keeps running. The runtime frames, centres and
sizes popups and dims everything below the topmost modal one. `kit.NonModal()`
draws a layer without taking focus; `kit.Unframed()` skips the frame.

## Keys and help

`App.Help()` returns the bindings that act right now, most specific first. A
binding whose keys an earlier one already claims is shadowed and hidden.
`widget.KeyHelp` renders that list (short, or full with `Toggle`), and clicking
an entry runs it. Help and behaviour cannot drift apart.

## Mouse

A container that places a child with `c.RenderAt(child, x, y, w, h)` makes the
child a mouse target. `c.Render` draws without placing; events then go to the
nearest placed ancestor. A click focuses the deepest hit component that takes
keys (`Keyed`, `KeyEater` or `Focuser`), so clicking a header or the help does
not steal focus. Events bubble from the deepest hit to the root until a
`HandleMouse` returns true.

A left click beside the topmost popup or on its frame runs the first binding
marked `Dismiss: true` on the popup's focus path (`widget.Button.Dismiss` for
buttons). Only harmless actions should be marked: message and choose popups
mark their close action. Cancelling work is never a dismiss action, so a
progress popup ignores the click and only cancels on esc or its button.
Capture and fallback bindings never count as dismiss actions.

## Themes and i18n

`kit.WithTheme(t)` sets the initial theme, `App.SetTheme(t)` switches it. The
palette follows the terminal background (`tea.BackgroundColorMsg`), and dark is
assumed until the terminal answers. Language switches (`i18n.SetLang`) apply on
the next render with no refocus. New theme tokens go into `theme.Palette` and,
if derived, into `theme.Styles`.

## Testing

```go
h := kittest.New(t, root, opts...)  // mounts, 80x24
h.Press("enter"); h.Click(x, y)     // dispatch and settle
h.View()                            // render; also refreshes mouse hit areas
h.App.Help(); h.App.Title(); h.App.Layers()
```

Commands run concurrently as in a real program. `Settle` returns once nothing
is pending, or once the remaining commands stay blocked for `kittest.Quiet`
(gated test work). Call `h.View()` before mouse events so hit areas exist.

## Porting from `ui/tui`

| Old                                         | New                                                   |
| ------------------------------------------- | ----------------------------------------------------- |
| `util.Model`, `*util.Model`, `BorrowModel*` | pointer component; keep typed fields                  |
| `Init()`                                    | `Mount(c)`                                            |
| `Update(msg)` with `focused` guards         | `Bindings` / `KeyEater` for input, `Handle` for the rest |
| `Focus(parentKeyMap)` + `AnnounceKeyMapCmd` | `Bindings(c)`; parents simply declare their own       |
| `windowtitle.Announce/Denounce`             | `Title()`                                             |
| `util.Size` + `WindowSizeMsg`               | `Render(c, w, h)`, `c.Size()`                         |
| `stack.New(...)`, `SizeConfig`              | `layout.NewStack`, `Fixed/Flex/Fit/Func`              |
| `router.New`, `Controll`, `InitMsg`         | `layout.Router`, `kit.Nearest[*layout.Router](c)`     |
| `popup.Open/OpenWithCallback/Close`         | `c.Open`, `kit.OpenFor` + `c.Resolve`, `c.Close`      |
| `progresspopup.Open` + `ProgressChan`       | `progress.Open` with `Report`; result goes to `onDone` |
| `messagepopup`, `choicepopup`, `selectpopup` | `message`, `choose` (choices: `widget.Buttons` in a popup) |
| `ReloadOnNextFocus`                         | reload in `onDone`, or `c.Emit` an event              |
| hard-coded `lipgloss.Color`                 | `c.Theme()` styles / palette                          |

Notes for the remaining packages:

- **form** (done, `kit/form`): `form.New[T](form.Item(id, elem), form.Line(...))`,
  then set `OnSubmit`, `OnCancel`, `DiscardGuard`, `SetInitial`. Elements are
  components; text fields consume only printable text and their own editing
  keys, so `tab`, `esc`, `ctrl+s` and `?` reach the form and the app. Buttons
  press via `form.Do(form.Submit)` etc.; their `Keys` act anywhere in the form.
  A popup form is `c.Open(f)` with `f.Compact = true`. `form.SetValues(c, ...)`
  replaces the old create interceptor (e.g. an import popup filling fields).
  `OnChange` follows input, `Exit` leaves a form at its ends instead of
  wrapping, and `Line(...).Wrapping()` flows a row onto more lines, keeping
  `Grouped()` fields together.
- **crud** (done, `next/crud`): `crud.New(&crud.Config{...})` is a list page to
  push on a router. Create/edit pages are pushed on the same router, save in a
  progress popup and hand the record back to the still mounted list.
  `Actions` replace `WithListAction` and the list interceptors; they get the
  selected record and can call `crud.Reload(c)`. `ReloadOnNextFocus` is gone.
  `crud.DiscardGuard` is reusable for any form. A toolbar above the table
  offers every labelled operation as button, plus a search field (`Search`,
  key `/`) and `Filters` (choose popups), all matched locally. `tab` moves
  into the toolbar and out at its ends, `esc` returns to the table. Narrow
  lists wrap the toolbar onto two lines, then drop the buttons (keys stay).
- **deploy**: operations run in `progress.Open`; on finish, `c.Emit` an event
  such as `dashboard.Reload{}` that interested views handle.
- **bubbles v2 components** inside a component: forward `Handle` messages (they
  filter by id) and keys from `HandleKey`. Use `widget.Spinner` as an example.

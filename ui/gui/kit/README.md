# kit: building blocks of the graphical frontend

`kit` sits between [go-gui](https://github.com/go-gui-org/go-gui) and the
pages in `ui/gui`. go-gui already is the runtime (window, immediate-mode
views, focus, dialogs); kit adds what every page needs the same way, so
pages stay short and look and behave alike. Like the TUI's kit it knows
nothing of Keymaster's records: no `client` import.

| Package       | Contents                                                              |
| ------------- | --------------------------------------------------------------------- |
| `kit`         | a page's frame (`Page`, `Header`, `PageScroll`, `Cover`), buttons and texts, `Load`/`Go`/`Busy` for background work, `Dialog`/`Message`/`Error`/`Confirm`, `AskSecret`, `GoTo` |
| `kit/stage`   | what everything is drawn with: colors, themes, cards, fields, menus, tags, banners, icons, pictures |
| `kit/table`   | `Table[R]`: typed rows with sort, groups, selection, columns that give way when it gets narrow |
| `kit/crud`    | `List[R]`: a page of records with search, filters, actions, editors that can reserve their record (`Hold`), details beside the table |
| `kit/form`    | the fields of a dialog and their checks                               |
| `kit/gallery` | all of it on one page                                                 |
| `kit/kittest` | test helpers: `Window`, `Pump`, `Click`, `Pick`, `Menu`, `Type`, `Key`, `Texts` |

The operation dialog for connector runs is in `ui/gui/run`; it needs
`client` and builds on kit.

## Rules

- **The frame thread owns all state.** View functions and event handlers
  run on it. Work that blocks (anything on `client.Client`) goes through
  `kit.Load` or `kit.Go`, whose callbacks come back to the frame thread.
- **Background work ends with the window.** It gets the window's context,
  and `gui.Run` calls `kit.Wait` before the client is closed. Never start
  plain goroutines that touch the client.
- **One dialog at a time.** go-gui has a single dialog slot; opening a
  dialog replaces the one shown. Ask follow-up questions inside the
  dialog (see `ui/gui/run`) instead of stacking dialogs. Open own dialogs
  with `kit.Dialog`: `kit.AskSecret`, which the server password uses, then
  shows its question inside them.
- **Say how a dialog ends.** The window behind a dialog is darkened. A click
  there closes what one only reads (`kit.ClickAway`) and forms nobody has
  typed in (`Form.Changed`). `nil` blocks: for destructive questions, errors
  and work that runs. A blocking dialog lights up on such a click.
- **IDs**: every focusable control gets a stable ID. Inside a dialog keep
  containers between a control and the dialog free of IDs, or the dialog
  cannot focus the control by its plain ID.
- **Private keys are never shown**, not even while they are entered: a
  `form.PrivateKey` masks for good and then tells type, serial number and
  fingerprint. Masked text is kept from screen readers as well.
- **Text** comes from i18n; kit takes finished strings, callers translate.

## Drawing

- **`stage.New(w)` has the colors and the parts.** Never write a color into a
  page. `stage.Themes` gives go-gui the same colors, for what it draws itself.
- **Start containers from `stage.Bare`**: go-gui's own have a border, a padding
  and a spacing.
- **Lines go from edge to edge.** A line between parts of a card, a menu or the
  navigation has no gap at its ends. `Stage.Sheet` draws them: give it
  `stage.Inset`, `Stage.ListRow`, `stage.ListLine`, `Stage.Setting` or
  `Stage.Facts`, which bring their own room, and never a padding around all.
- **Room**: `stage.Pad` (16) at the sides of a card and around its parts,
  at least `stage.Rest` (12) between a line and what is above or below it, 16
  between cards. Set `Spacing` on every container with more than one part:
  go-gui's own adds to it unseen.
- **A scrollbar has its room**: what is in a list ends `stage.BarRoom` or more
  before the edge, also while nothing scrolls, so a button never sticks to the
  bar and nothing moves when it comes.
- **Borders are half a pixel wide**, the same on cards, fields and buttons.
  `Stage.Ring` marks the focus inside the edge, so nothing cuts it.
- **Corners** have the radii of `kit/stage/corners.go`: `ButtonRadius`,
  `FieldRadius`, `CardRadius`, `DialogRadius`, `MenuRadius` and `ItemRadius`.
  The larger a thing, the rounder; what lies close to a rounded edge has its
  radius less the room between them. Rows of a table have none.
- **Widths are explicit.** `kit.Room(w)` is the width there is: read it in the
  view itself, not in a `gui.ViewFunc`, which runs later. Pass a part of it on
  with `kit.Within`. Shorten a text with `Stage.Short`, and show all of it in a
  tooltip.
- **Dividers** are `Stage.Line`, between what is side by side `Stage.LineDown`:
  one pixel in the one color `Stage.Divider`, from edge to edge without a gap,
  in tables, cards, menus and the frame alike.
- **Times that matter by how far away they are**, such as an expiry, are
  written that way, with the exact one as the tooltip: `Column.Tip` in tables.
- **Tooltips**: `Stage.Hint` explains a control or shows a cut text, after a
  moment. `Stage.Details` tells the numbers behind a mark of a chart at once;
  `Stage.TextDetails` does so for a cut list, a line each and the many summed up,
  and `Stage.Beside` names an icon of the narrow navigation. What is cut from
  `Stage.Tags` is in its tooltip as tags, not as a list of names.
- **Hover glides** with `stage.Glow` in place of `gui.Row` on buttons. Rows of
  lists and menus change at once: the pointer runs along them.
- **Narrow columns** of numbers have a `table.Column.Icon`, which takes the place
  of the title when there is no room for it.
- **The logo** is `Stage.Logo`. `Stage.Loading` moves it where something large
  loads, after a moment; `stage.Opening` starts the window with it, once,
  and follows the clock of its sound if there is one.
- **Focus is marked for the keyboard only**, as in a browser: ask
  `stage.Focused`, not `w.IsFocus`. Fields to type in are always marked. A
  window needs `stage.WatchKeys` for it.
- **Menus are drawn over the window** by `stage.WithMenu` at its root, so no
  card cuts them. What narrows a list belongs behind `Stage.FilterButton`, what
  changes its look behind `Stage.DisplayButton`; `crud.List` has both.
- **What is open has the pointer to itself.** The wheel over a list stops at its
  end instead of moving the page, a press beside it only closes it, and the
  wheel beside it closes it and scrolls on. `Stage.Picker` stays inside the
  window: above its field or shorter where there is no room below.
- **What is in use in a menu** has `Item.On`: a check at the right end, while its
  icon stays what it is. A menu is as wide as the `Stage.Switcher` it is of.
- **Tags are edited where they are shown** with `tags.Editable`, which draws
  `Stage.EditTags` and asks first if someone would lose access.
- **A time in a sentence** says how long ago it was, with the exact one as its
  tooltip: `Stage.Say`.
- **What is told later**, once something in the background is over, is shown with
  `kit.WhenFree`, so it never takes the place of what someone is filling in. If
  it is of another database by then (`kit.Database`), it says so.
- **Colors come from the kit**, never from a page: those of a `stage.Stage`, for
  charts `Stage.Charts` and `Stage.Shades`, for a small picture of a theme
  `stage.LookOf`, and `stage.OnFill` for what is drawn on `Stage.Fill`.
- **What is done on one host** shows the way there: `run.OpenHost`, which also
  puts a failure into plain words and can try again.
- **Several notices about a page** are a `Stage.Stack` of `stage.Note`: the most
  important one lies on top, a click lays them out.
- **A tooltip with parts**, such as what was done, when, and why it failed, is
  `Stage.Explain` with a `stage.Tip`. A long text in a `Stage.Hint` is hard to
  read.
- **What is known about something** is a dialog of `kit.Facts`, never lines of
  text in a `kit.Message`. Choices that need a word each are a `kit.ChooseFrom`.
- **A notice about a page** is `Stage.Banner`, with a button for what helps. Only
  its symbol has a color.
- **Tabs** are a `Stage.Segment` with an `Icon` and, if it can be counted, the
  number as the `Note` of each `Option`; both go where there is no room.
- **A list whose rows change their height** keeps its place: read the offset
  before `InvalidateListHeights`.
- **A click on a row opens it, one in the column of checkboxes selects it**:
  `Stage.CheckZone` is that column, as high as the row. `table.Table` does both.
- **All of a row's right end opens its menu**, not only the dots:
  `Stage.MoreTool` fills the width it is given, and only its button lights up.
- **What a row opens belongs to the row**, also for its hover: give
  `Stage.Disclosure` the text as its body.
- **Place parts of a picture with `gui.Canvas` and `stage.At`**, not with
  floats: a float is not cut where the page scrolls.
- **Nothing jumps.** Loading shows only when it takes a while, and what is on
  screen stays until there is something to replace it.

- **A list that only grows is loaded in pages.** `List.Paged` instead of
  `Load`: the page gets the search and the filters (`crud.Query`) and reads on
  until it is full; `List.Turn` loads the next one. Its order is that of the
  source, so the columns do not sort. `Stage.Pager` is the line below, also for
  a list that has all its records but shows a page of them.
- **What has nothing to show has a picture.** `Stage.Sketch` draws the small
  window all of them have in common, `Stage.Empty` puts it over the text and the
  button. A search or filter without a match is `crud.NoMatches`.
- **Fingerprints are drawn with `Stage.Fingerprint`**, in groups one can
  compare.
- **Patterns stay behind.** `Stage.Backdrop` is only for the ground of a page,
  never for a card or a control. On a page that covers the window it is weaker.
- **A page that scrolls reaches the bottom of the window.** `kit.PageScroll`
  fades out there, from edge to edge and as high as the end of the navigation
  beside it (`Stage.FadeBelow`). A `Stage.Frame` does so over its foot.
- **Motion explains.** `stage.Move`, `Grow` and `Enter` show where something
  came from or went, in 120 to 500 ms. A click takes effect at once, nothing
  bounces, whole pages and rows do not fly in, and nothing moves when the system
  asks for less motion (`stage.Reduced`). Pictures run in `stage.Rounds`, which
  end with a whole round. In tests nothing moves (`stage.Still`).

## Pages

A page is a `kit.Page`. What else it has, it says by implementing `Headed`
(buttons beside the title), `Subtitled`, `Backed` (a header of its own, for a
page under a page), `Refresher`, `Focuser` or `Placed`. `kit.GoTo` opens another
page at a `kit.Place`: filtered, at a record or with its editor open.

What needs the user's whole attention, such as a deploy, takes the whole window
with `kit.Cover`. Its buttons are in `Stage.Foot`, given as `stage.Frame.Foot`:
back on the left, onward on the right, always in the same place. With a method
`Escape(*gui.Window)` Esc goes a step back wherever the focus is, but never
stops work that changes something. Open menus and dialogs close first.

A page with a list also has `Command(*gui.Window, kit.Command) bool`
(`kit.Commander`) for the shortcuts, which are those of the terminal interface;
`crud.List` has it ready. A shortcut only gets what no control used, and never
runs behind a menu, a dialog or a covering page, or while one types: ask
`stage.Typing`. Name it where one looks: `Item.Note` in menus, `kit.Shortcut` in
the tooltip of a button (`Stage.HintKeys` for others), and the list on the help page. `kit.Saves` marks the
button Ctrl/Cmd+S presses.

`stage.TitleBar` is the title bar of a window that draws its own, with the
buttons of the window where the system has none. What fills the window is as
high as `stage.Under`, not as the window. A page whose content is a place of its
own, such as one account, has `Trace` and `Retrace` (`kit.Traced`), so that back
and forward find it.

What covers the window comes and goes with `kit.Arriving` and `kit.Leaving` at
its root; a page does nothing for that. A hint the user can close for good asks
`kit.HintHidden` and calls `kit.HideHint`.

That something is saved shows for a moment in the header, an error stays in the
page.

## Testing

```go
w := kittest.Window(t, state, view)
kittest.Pump(t, w, func() bool { return kittest.Shown(w, "save") })
kittest.Click(t, w, "save")
```

Frames run on the test goroutine; `Pump` runs them until the background
work has delivered. CI runs the tests with `-race`.

## Gallery

`kit/gallery` shows every widget, dialog and text style on one page: the
**Test** entry of `keymaster -g --test`. Add new widgets there, so they can be
checked at a glance in every theme.

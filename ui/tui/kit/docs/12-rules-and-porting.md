# 12. Rules, pitfalls and porting

A checklist to keep at hand while writing components, plus the mapping from
the old `ui/tui` (v1) to kit.

## Rules

### Components

- Components are **pointer types**, created once and kept in fields. Never
  build a new instance inside `Children()` or `Render`.
- A component lives in **one place** in the tree.
- `Children()` lists everything the container draws or keeps alive.
  `FocusedChild()` returns one of those children, or nil.
- **Assert implemented interfaces** below the type
  (`var _ kit.Keyed = (*T)(nil)`), so a wrong signature fails to compile.

### State and side effects

- **`Render` does not change state.** Exception: layout caches needed for
  mouse hits or paging (scroll offsets, click zones, last height). Give them
  a sensible value before the first render.
- **`Bindings` and `Title` are pure functions of state.** They run on every
  dispatch and every frame. Make keys conditional on state instead of
  toggling them from elsewhere.
- **`Focused`/`Blurred` only update state.** Load in `Mount`, in a binding or
  on a broadcast event, never because focus changed.

### Async work

- Run async work through **`c.Go`**, and check its context. It is cancelled
  when the component unmounts, and late results are dropped.
- Never mutate component state from inside the `c.Go` function. Return a
  message and change state in `Handle`.
- Notify others with **`c.Emit(event)`** (broadcast). Never reach into other
  components' state.

### Structure

- Structural changes (`c.Open`, `c.Close`, `c.Resolve`, router push/pop,
  focus fields) take effect **within the same update**. Do not wrap them in
  `tea.Sequence` or send messages to apply them.
- Results of popups come back through **`kit.OpenFor` + `c.Resolve`**. The
  callback only runs if the opener is still mounted.
- **Click outside runs only harmless actions.** A click outside a popup may
  close a message or keep something; it never cancels, discards or deletes.

### Keys, help, title

- **Never announce** key maps or titles. Return them from `Bindings` and
  `Title`.
- A binding with `Do == nil` only documents a key handled by a `KeyEater`.
  Disabled bindings neither act nor show up.
- Text input consumes printable text and its own editing keys only, so
  navigation and global keys keep working inside fields.
- **Disable by state, not by guards.** Embed `kit.Disableable` and set
  `Disabled`; the runtime keeps keys, paste and mouse away from the whole
  subtree. `Render` checks `c.Disabled()`, which includes ancestors.

### Looks and texts

- **Colors only from `c.Theme()`**, never literals.
- **Texts are `fmt.Stringer`** (`i18n.Text`) or resolved in `Render`,
  `Bindings` and `Title`. Never store translated strings. New keys go into
  all locale files.
- Popups return only the size they need. The runtime centres and frames
  them.

## Pitfalls

| Symptom                                        | Cause and fix                                                                                                   |
| ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| A component loses its state on every update    | a new instance is created in `Children()`/`Render`; keep it in a field                                          |
| Help shows a key that does nothing             | the binding has `Do == nil` and no `KeyEater` handles it                                                        |
| A parent's key never fires                     | a descendant binds or eats the same key first; check `App.Help()`                                               |
| `tab` does not leave a text field              | a custom `KeyEater` consumes it; consume only what you edit (see `form.edits`)                                  |
| A click does nothing                           | the component was drawn with `c.Render`, not `c.RenderAt`; or (in tests) `View()` was not called before `Click` |
| Clicking focuses the wrong thing               | the clicked component is not `Keyed`/`KeyEater`/`Focuser`, so focus goes to the nearest ancestor that is        |
| A popup's result callback never runs           | the popup called `Close` instead of `Resolve`, resolved a value of another type, or the opener was unmounted    |
| `onDone` never runs for a nil `error` result   | fixed: a nil result is the zero `T`; keep the regression test                                                   |
| A form field does not reach the struct         | missing `form` tag, or a type that cannot be converted (string → int is dropped: use `form.NewNumber`)          |
| `Resolve`/`Open` from test code has no effect  | it is queued until the next update; trigger it through `Press`/`Send`                                           |
| A test is flaky after `Settle`                 | async work still runs after `Quiet`; gate it with a channel                                                     |
| Half-page keys conflict with "duplicate" (`d`) | the table leaves half-page keys out on purpose                                                                  |

## Porting from `ui/tui` (v1)

| v1                                           | kit                                                                  |
| -------------------------------------------- | -------------------------------------------------------------------- |
| `util.Model`, `*util.Model`, `BorrowModel*`  | a pointer component with typed fields                                |
| `Init()`                                     | `Mount(c)`                                                           |
| `Update(msg)` with `focused` guards          | `Bindings`/`KeyEater` for input, `Handle` for the rest               |
| `Focus(parentKeyMap)` + `AnnounceKeyMapCmd`  | `Bindings(c)`; parents just declare their own                        |
| `windowtitle.Announce/Denounce`              | `Title()`                                                            |
| `util.Size` + `WindowSizeMsg`                | `Render(c, w, h)`, `c.Size()`                                        |
| `stack.New(...)`, `SizeConfig`               | `layout.NewStack`, `Fixed`/`Flex`/`Fit`/`Func`                       |
| `router.New`, `Controll`, `InitMsg`          | `layout.Router`, `kit.Nearest[*layout.Router](c)`                    |
| `popup.Open/OpenWithCallback/Close`          | `c.Open`, `kit.OpenFor` + `c.Resolve`, `c.Close`                     |
| `progresspopup.Open` + `ProgressChan`        | `progress.New(...).Open(c, onDone)` with `Report`                    |
| `messagepopup`, `choicepopup`, `selectpopup` | `message`, `choice`, `choose` (in `kit/widget/popup`)                |
| v1 form helpers (`ui/tui/helpers/form`)      | `kit/widget/form`: `form.New[T](parts...)`, `form.Do(form.Submit)`   |
| create interceptors filling a form           | `form.SetValues(c, values)` from a popup inside the form             |
| `ReloadOnNextFocus`                          | reload in the result callback, or `c.Emit` an event                  |
| hard-coded `lipgloss.Color`                  | `c.Theme()` styles and palette                                       |

Porting a view, step by step:

1. Turn the model into a pointer struct and keep child components in fields.
2. Move `Init` work to `Mount` and run loads with `c.Go`.
3. Split `Update`: keys into `Bindings` (and `HandleKey` for text), messages
   into `Handle`. Drop every `focused` guard, because only the focus path gets
   keys anyway.
4. Replace announcements with `Bindings` and `Title`.
5. Replace popups with `c.Open`/`kit.OpenFor` and the `kit/widget/popup`
   packages.
6. Replace colors with `c.Theme()` and texts with `i18n.Text`.
7. Write a `kittest` test, including small terminal sizes.

Notes on the bigger building blocks:

- **crud** (`kit/widget/crud`): `crud.New(singular, plural, id, list)` is a
  read-only list page to push on a router; chain methods add the rest:
  `Columns`, `Create(crud.CreateForm(rows, create).Preset(..).Duplicate(..).Confirm(..))`,
  `Update(crud.UpdateForm(rows, toUpdate, update))`, `Delete`, `DeleteMany`,
  `Multi` (checkboxes), `Open` (enter on a record, e.g. details), `Actions`,
  `Search`, `Filters`, `Groupings`, `HideableColumns`, `ReloadAfterChange`.
  Create and edit pages are pushed on the same router, save in a progress
  popup and hand the record back to the still mounted list. `Confirm` asks a
  question before creating (a warning about valid but doubtful data); the
  user saves anyway or returns to the form.
  - Actions are `crud.One` (the only checked record, else the cursor's; off
    while several are checked), `crud.Many` (the checked records, else the
    cursor row: one record or a whole group) or `crud.Always`. Edit and
    duplicate are `One`, delete is `Many`. An action whose records are not
    selected has no key and a muted button. They can call `crud.Reload(c)`.
  - Deleting several records asks once with their number, then uses
    `DeleteMany`, or `Delete` per record with a progress bar; records that
    failed stay and are reported. Checks belong to visible records: search
    and filters drop the checks of records they hide.
  - Layout: search, filter chips and `[ View ]` above the table, the
    labelled actions as an action row below it, both right aligned; the
    number of checked records stands left of the action row. `tab` walks table → bar → row → table, `/` jumps into the
    search, `esc` returns to the table. When the width or height does not
    suffice, the row and then the bar are left out; their keys still work.
  - Filter kinds come from `crud.OptionFilter` (choose popup),
    `crud.FormFilter` (form popup over typed data) or `crud.FlagFilter` (no
    question); `enter` on a chip edits it, `del` removes it, and a kind is
    added once unless `.Repeatable()`.
  - `[ View ]` (`o`) opens the view options: grouping (`crud.GroupBy`) and
    shown columns (`HideableColumns`), as far as configured. Sorting stays
    with the table (header click, `s`/`S`) and survives hiding columns.
  - `crud.DiscardGuard` is reusable for any form. Create and edit forms set
    it, so they count as unsaved for a router with a `Guard`: leaving them
    through `Router.Leave`/`Navigate` asks first.
- **deploy**: see `ui/tui/next/deploy` (run popup with connector questions); when a run finishes, `c.Emit`
  an event such as `dashboard.Reload{}` that interested views handle.

---

Previous: [11. Internals](11-internals.md) · [Back to the README](../README.md)

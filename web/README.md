# Keymaster in the browser

TypeScript and [Vue 3](https://vuejs.org), built with Vite.

| Folder | What it is |
|---|---|
| `shared/` | what every web frontend needs: the API, its texts and errors, the translations. `src/gen` is generated. |
| `admin/` | the admin UI of `keymaster serve`: clients, sessions, locks, password, maintenance, database, logs, settings, activity |
| `web.go` | embeds `admin/dist` into the program |

The admin UI is work in progress. It has the look of the graphical interface; **Status**,
**Maintenance** and **Database** work, but are still bare.
`admin/src/style.css` holds the colors and what all pages share; what only one part needs is
in its `<style scoped>`. A page with `designed` in `router.ts` sets its own distances.

## Working on it

```bash
cd web && npm ci --ignore-scripts

# a server to work with, with a database of its own
KEYMASTER_SERVER_ADMIN_LISTEN=127.0.0.1:8444 \
  go run .. serve --database.dsn dev.db --listen 127.0.0.1:8443

# in another terminal: the pages, reloaded as you change them
npm run dev

# in a third: a login link. Open it with the port of "npm run dev", 5173
go run .. server admin --database.dsn dev.db
```

If the server is elsewhere, set `KEYMASTER_ADMIN` to its address for `npm run dev`.

**Before you commit**, run `make web` in the root of the repository. It checks,
tests and builds, and generates the API code. What it makes (`admin/dist`,
`shared/src/gen`) is committed, so that `go build` needs no Node; CI fails if it is
out of date. After adding a package, run `make notice` as well.

## Good to know

- **Texts** come from `locales/active.*.yaml`, like those of the other frontends:
  `t('admin.status')`, `t('admin.device_remove', name)`. Add keys to all three files;
  those only for the admin UI start with `admin.`. The server offers them, so restart it.
- **Texts with a number** that can be one use `tn('admin.changes', n)`, with a second key
  `admin.changes_one`.
- **Clients** are what the API calls devices.
- **Calls** go through `guarded(admin.…)`, which notices when the login is gone.
  `useCall` keeps the result, the error and whether it runs.
- **What needs the server's password again** goes through `withPassword`, which asks and
  tries once more. Backups are plain requests, with `post`.
- **Lists** are a `DataTable`, which sorts, searches and pages what it has. If the server
  has the pages, as for the activity and the log, use `useCursor` with a `Pager`.
- **Search**: `targets.ts` lists what the search finds. A new page is found by its title in
  `router.ts`, a new part of a page once it is in `parts` there and has an `id`. Other words
  for it go into `admin.find_<its text id>`, words that mean the same into `admin.find_same`.
- **Pages that refresh** use `useRefresh` and pass its options on to their calls, so an open
  page does not keep the browser logged in.
- **Errors and texts of the server** are rendered here, in the chosen language:
  `describeError(e)`, `textOf(text)`.
- **Ids are `bigint`**, as the API has 64-bit numbers.
- **The content security policy** (`server/admin.go`) allows files of the server only:
  no CDN, no web fonts from elsewhere, no inline scripts or `<style>`, no `style="…"` in the
  HTML. `:style` bindings of Vue are fine, and so are fonts and images in `src/`.
- **Addresses are relative**, as the UI can be behind a proxy under any path.
- What the UI can do is in `api/rpc/proto/keymaster/v1/admin.proto`.

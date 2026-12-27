# Admin UI mockup

A clickable mockup of the admin web UI, in the style of the GUI redesign (#200):
its wire graphics, colors and Geist. Data is made up and nothing is saved.

```sh
cd <this folder>
python -m http.server 8765 --bind 127.0.0.1
```

Then open <http://127.0.0.1:8765/>. The dashed bar at the bottom right switches
between the states of a page and between light and dark. The password is anything
but `wrong`.

## What the admin UI is for

Running the server: clients, sessions, backups, database, logs. Accounts, keys and
rules stay in the CLI, TUI and GUI. It has a port of its own and has to work on a
phone, for an emergency over VPN.

## Decided, please keep

- **Words:** "Clients", not devices. Sidebar: Status; Access (Clients, Sessions);
  Operations (Backups, Rotate keys); System (Database, Logs, Activity, Settings).
- **Setup:** four steps. Without a password the wizard asks for one; none is
  generated. A strength meter, no password rules. Backups are only a quiet hint.
- **Trusted networks:** paired clients there need no password, all others do. There is no
  switch for it: `second_factor: off` stays in `keymaster.yaml` only.
- **Clients:** one page. The year on top, the ranking below, each client unfolds. Only
  changes count, not deploys or verifies. No scrollbar in the calendar.
- **Pairing:** paste a key, or the client asks and the admin compares a code. A
  request ends after 15 minutes (a setting).
- **Undo:** always offered, also for locked and removed clients. Undo, verify, deploy,
  report, each started by the admin. No host is preselected, and every unknown key
  needs a decision: remove or import.
- **Names on keys prove nothing.** The key counts. If only the name differs, say so
  quietly and never offer to remove the key.
- **Lock** beside End in Sessions, a lockdown for all clients, and a line of activity
  per session.
- **Backups and restore** only here and on the server itself.
- **Rotate keys** older than X, or all. Clients may rotate all at once only if the settings
  name them; the list is empty by default.

## Open to you

Spacing, pictures, motion, wording, and anything that feels clumsy. Database, Logs,
Activity and Settings are the newest pages and have had no review yet.

## What the server cannot do yet

| Page | Missing |
|---|---|
| Setup, Settings | write `keymaster.yaml`, show what the environment sets, restart; the strength meter instead of today's password rules |
| Clients | requests to pair; verify, compare and deploy from here; importing a key; trying older system keys; the journal; counting only changes |
| Sessions | lockdown (has to survive a restart); activity per five minutes |
| Backups | list, download and restore what is in the folder; name the hosts whose system key is newer than the backup, and keep those keys; keep the journal |
| Rotate keys | the age of a system key (needs a migration); a choice of accounts, also to try failed ones again |
| Activity | filter by kind; a rollback as one entry |

Locking a client, backups, restore, rotating all, moving and cleaning up the database,
sessions, locks and logs work already (#211).

## For #200

- `PreviewRollback` and `RollbackDevice` take `since time.Time` instead of `within`, and
  `RollbackDevice` the preview's `Digest`: `ui/gui/devices/rollback.go`.
- `CompareAccounts` is what the diff here builds on. `ReasonText` covers a changed name and
  changed options alike. Please split them: a name is harmless, `from=` or `command=` is not.

## For building it

- The admin UI is Vue in `web/admin`; see `web/README.md`. This folder is a picture of it,
  not a start: one shared script, inline styles, no i18n.
- Its CSP allows no inline styles or scripts. All texts go into the three locale files.
- `zxcvbn.js` (4.4.2, MIT) is the strength meter, about 400 KB compressed: load it only
  where a password is chosen.

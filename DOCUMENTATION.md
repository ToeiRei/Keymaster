# Keymaster documentation

Keymaster manages SSH public keys in the `authorized_keys` files of remote
accounts. It is not an identity provider or a replacement for host security.
For an explanation of the terminology and scope, see the [FAQ](FAQ.md).

## Contents

- [Installation and first run](#installation-and-first-run)
- [Graphical interface](#graphical-interface)
- [Configuration](#configuration)
- [Keymaster on a server](#keymaster-on-a-server)
- [Onboarding an account](#onboarding-an-account)
- [Managing accounts and keys](#managing-accounts-and-keys)
- [Tags and rules](#tags-and-rules)
- [Deployment and audit](#deployment-and-audit)
- [Dashboard and analytics](#dashboard-and-analytics)
- [System key and security](#system-key-and-security)
- [Account transfer](#account-transfer)
- [Backups, restore, and database migration](#backups-restore-and-database-migration)
- [Decommissioning an account](#decommissioning-an-account)
- [Troubleshooting](#troubleshooting)

## Installation and first run

Download a prebuilt binary for Linux, macOS or Windows from the
[releases page](https://github.com/ToeiRei/Keymaster/releases), or install with Go:

```sh
go install github.com/toeirei/keymaster/v2@latest
```

To install a specific release, use its tag, for example `@v2.0.0`.

Run `keymaster` to start the interactive TUI, or `keymaster --graphical`
(`-g`) for the [graphical interface](#graphical-interface). The first run uses a SQLite
database named `keymaster.db` in the **current working directory**. It also
creates a user configuration file when one is not already available.

Run `keymaster --help` for the available commands and
`keymaster <command> --help` for command-specific options.

## Graphical interface

`keymaster --graphical` (or `-g`) opens Keymaster in a window. It has the
same pages as the TUI: dashboard, public keys, accounts, analytics, tags and
rules, verify, deploy, audit log, database, settings and help. It works on
the same database with the same rules, so you can switch between the TUI,
the GUI and the CLI as you like, also at the same time.

On Windows, double-clicking `keymaster.exe` in the Explorer opens the window
and closes the console window that comes with it. Started that way, the
working directory is the folder of `keymaster.exe`, which is where a relative
SQLite DSN such as the default `./keymaster.db` ends up.

On Linux, [`contrib/keymaster.desktop`](contrib/keymaster.desktop) adds
Keymaster to your desktop's application menu: copy it to
`~/.local/share/applications/`. Launchers start programs in your home
directory, so give the database an absolute DSN (see
[configuration](#configuration)). For its icon, copy
[`contrib/keymaster.svg`](contrib/keymaster.svg) to
`~/.local/share/icons/hicolor/scalable/apps/`.

On macOS, [`scripts/macos_app.sh`](scripts/macos_app.sh) builds
`Keymaster.app` from the source, for the Dock and Launchpad. It needs Xcode 26
or later. The app starts in your home directory as well.

With several [profiles](#profiles) and none selected, a small window asks
which one to open; Escape or **Quit** ends Keymaster without opening a
database. Set `default_profile`, or start with `--profile <name>`, to skip
the question.

**Settings** in the GUI shares the language and the dashboard's activity
filter with the TUI. The GUI has its own theme, saved as `gui_theme`:
**System** (the default) follows the light or dark mode of your desktop, or
choose **Light** or **Dark**. An older setting that names another theme uses the
one of the two that is closest.

The end of the navigation shows who you are and the database in use. Click it
for your user name with the name of the computer (`computer\user`), to change to
the database of another [profile](#profiles) without a restart, and for the
settings and the help. After a change, the log stays in the file of the profile
you started with.

In the settings you can add a friendly name and a picture (`gui_name`,
`gui_avatar`), which only this window shows, and a subtle pattern behind the
pages (`gui_background`: `grain`, `glow`, `contour`, `dots`, `grid`, `plus` or
`weave`). A picture of your own is copied next to the configuration. The files
Keymaster uses can be shown in their folder.

Ctrl+R, on macOS ⌘R, starts the window again on the same profile. Ctrl+B (⌘B)
folds the navigation, Alt+← and Alt+→ (⌘← and ⌘→) go back and forward. All shortcuts
are on the help page.

The window opens in the size it had when you last closed it (`gui_window`, such
as `1280x800` or `1280x800 maximized`), but never larger than the screen. Its
place is left to your system. Without a config file nothing is remembered.

**Tags** can be added and deleted on their own page. Deleting one takes it off
all keys and accounts and deletes the rules that use it; Keymaster tells you
before.

In lists, click a row to open it and right-click it for a menu. Click its left
end to select it, one or several, and work on all of them. The two
buttons at the end of the search line open the filters and the display: how the
list is grouped and sorted, and its columns. Filters that are set show below the
search, each with a cross to end it. A search or filter stays while you look at
a record and come back. When the window gets narrow, less important columns give
way; the display brings back any of them.

Requirements and limits:

- Linux: a graphical desktop (X11 or Wayland) and a glibc-based distribution.
  Without a display, `keymaster -g` fails with an error before it opens the
  database. The release binaries no longer run on musl-based systems such as
  Alpine; there, build the `tui` profile (see
  [CONTRIBUTING.md](CONTRIBUTING.md#build-profiles)) for a static binary with
  the CLI and TUI.
- macOS: Apple silicon only. On Intel Macs, `keymaster -g` reports that the
  graphical interface is not available; the CLI and TUI work as before.
- Windows: Windows 10 or later.

`keymaster --version` lists the interfaces a binary contains, e.g.
`[cli, tui, gui]`.

## Configuration

The default user configuration file is `keymaster.yaml` in:

- Linux: `~/.config/keymaster/`
- Windows: `C:\Users\<user>\AppData\Roaming\keymaster\`
- macOS: `~/Library/Application Support/keymaster/`

If `XDG_CONFIG_HOME` is set, the location is
`$XDG_CONFIG_HOME/keymaster/keymaster.yaml` instead. The default configuration
uses:

```yaml
profiles:
  default:
    database:
      type: sqlite
      dsn: ./keymaster.db
logging:
  level: info
  retention_days: 7
language: en
dashboard_audit_filter: notable
```

The relative SQLite DSN is resolved against the working directory each time
Keymaster runs. Set the `dsn` to a suitable persistent location if you
start Keymaster from different directories. PostgreSQL and MySQL are also
supported; see [database migration](#backups-restore-and-database-migration).

At startup, Keymaster refuses databases containing applied migrations unknown
to that client. Upgrade the client to a compatible version before connecting.

You can use the TUI, the GUI and commands on the same database at once. The
first one starts a [background process](#the-background-process) that works on
the database for all of them.

Only one background process can use a database at a time, so another user or
another computer cannot use it meanwhile; to share it, run
[Keymaster on a server](#keymaster-on-a-server). The lock of a crashed one expires
after 60 seconds, by the database server's clock. One that cannot renew its
lock for 40 seconds, e.g. while the database is unreachable or the computer
sleeps, or that finds it taken over, ends; the next operation starts another.
Versions without this lock do not honor it, so stop them before starting a
newer version against the same database.

### The background process

It belongs to you alone: other users of the computer can neither reach it nor
pose as it. It uses the SSH agent of the window or command you work with. It
ends by itself a minute after the last window or command closed.

```bash
# Does it run, and who uses it?
keymaster server status

# Stop it, if nothing uses it
keymaster server stop
```

While you edit something, others cannot change it, and while Keymaster works on
hosts, nobody can change anything. The others can still look around.

Stop it before you copy a SQLite database file or replace the Keymaster
program on Windows: until it ends, both are in use. A newer Keymaster replaces
the background process of an older one by itself, unless something still uses
it. `keymaster server stop --force` stops it in any case; what still runs, such as a
deployment, is cancelled first, and windows that are open start a new one with
their next operation.

If it cannot start, for example because a security policy forbids background
processes, set the environment variable `KEYMASTER_BACKEND=inprocess`. Then
each Keymaster opens the database itself, one at a time.

Use `--config <file>` to select a configuration file. Without it, Keymaster
looks for the user configuration, then the system configuration, then
`keymaster.yaml` in the working directory. For backward compatibility, an
existing `.keymaster.yaml` in the working directory is also merged.

Settings you change in the TUI or the GUI are saved to the configuration file Keymaster
loaded, or to the user configuration when it found none. **Settings** shows
which file that is, and where the log goes.

The configuration can contain database credentials; protect it accordingly.

### Profiles

Every database Keymaster can use is a named profile under `profiles`. One
configuration can hold several, for example one per database backend you
test against, or a throwaway database for a one-day event next to the one you
run every day:

```yaml
default_profile: main # optional
profiles:
  main:
    database: {type: sqlite, dsn: /srv/keymaster/keymaster.db}
  postgres:
    database: {type: postgres, dsn: "postgres://keymaster@localhost/keymaster_test"}
  mysql:
    database: {type: mysql, dsn: "keymaster@tcp(localhost:3306)/keymaster_test"}
  event-2027:
    database: {type: sqlite, dsn: ./event-2027.db}
```

Profile names use lowercase letters, digits, `-` and `_`. A profile can also have
a friendly name, `label: Summer event 2027`, which Keymaster shows in its place;
commands keep using the name. Keymaster picks the profile in this order:

1. `--profile <name>`
2. the `KEYMASTER_PROFILE` environment variable
3. `default_profile`
4. the only profile, if there is just one

If several profiles are left, `keymaster` asks which one to start the TUI
(or the GUI) on,
and other commands fail with the list of profiles instead of asking, so
scripts never hang. `keymaster profile list` lists the profiles with their
database type. The TUI header always shows the profile and the database type, so you
can see which database you are working on. Neither shows the DSN.

`--database.type` and `--database.dsn` (or `KEYMASTER_DATABASE_TYPE` and
`KEYMASTER_DATABASE_DSN`) still work and override any profile for that run;
they are never saved to the configuration. `KEYMASTER_DATABASE_DSN_FILE` names a
file that holds the DSN instead, such as a Docker secret.

A configuration from before profiles, with a top-level `database` section,
still works: Keymaster reads it as a profile named `default` and saves it in
the new form the next time it writes the configuration, e.g. when you change
the language. A configuration with both `database` and `profiles` is refused;
move the `database` section into a profile.

You can edit `profiles` by hand, or let Keymaster do it. In the TUI or the GUI,
**Settings → Manage profiles…** lists the profiles and lets you add,
duplicate, change, rename and delete them, and make one the default (`*`).
Changes are saved at once and apply at the next start; the profile Keymaster
runs on can be changed and renamed but not deleted. On the command line:

```sh
keymaster profile add event-2027 --type sqlite --dsn ./event-2027.db
echo "postgres://keymaster:secret@db/keymaster" | keymaster profile add main --type postgres --dsn -
keymaster profile set event-2027 --dsn /srv/keymaster/event-2027.db
keymaster profile set event-2027 --label "Summer event 2027"
keymaster profile rename event-2027 event
keymaster profile default main     # --none removes the default
keymaster profile delete event
```

A profile can also name a [server](#keymaster-on-a-server) instead of a database.

`--dsn -` reads the DSN from standard input, so a password does not end up in
your shell history. The profile commands need no database, so they also work
when no profile can be selected.

To drop a profile, delete it in the TUI or with `keymaster profile delete`,
and delete its database (for SQLite, the file) yourself: Keymaster never
deletes a database. To start a test profile with real data, migrate a copy
of your database into it (see
[database migration](#backups-restore-and-database-migration)).

**Each account belongs in one profile only.** Keymaster rewrites the whole
`authorized_keys` file on every deploy, so two databases that manage the same
account remove each other's keys. Give an event profile its own hosts, or
accounts that your main database does not manage.

### Logging

Keymaster keeps a log of what it did, to help when something goes wrong. It
is separate from the audit log in the database, which records who changed
what.

Each profile has its own log, `keymaster.<profile>.log` next to the
configuration file, e.g. `~/.config/keymaster/keymaster.default.log`; a run
with `--database.dsn` instead of a profile logs to `keymaster.log`. On
Windows the logs go to
`C:\Users\<user>\AppData\Local\keymaster\` instead, so it stays on the machine
when the profile roams. If `XDG_CONFIG_HOME` is set, it goes next to the
configuration there. All settings are optional:

```yaml
logging:
  path: /var/log/keymaster/keymaster.log # elsewhere; '' turns the file off
  level: info                            # debug, info, warn or error
  retention_days: 7                      # 0 keeps old logs forever
```

A relative `path` is relative to the directory Keymaster is started from. The
profile goes into the name there as well (`keymaster.main.log` for the `path`
above). Each day starts a new file; earlier days are compressed next to it as
`keymaster.main-YYYY-MM-DD.log.gz` and deleted after `retention_days` days. Only
archives Keymaster wrote itself are deleted. Several Keymaster processes can
share one log.

On the terminal you see errors only. Add `-v` for warnings, `-vv` for info and
`-vvv` for debug output; this does not change what goes into the file. While
the TUI is open nothing is printed, and problems are shown when it closes.

The log records commands, the changes to keys, accounts and links and the
work on hosts, by id, with the error message when something failed. Keymaster
keeps private keys and connector secrets out of it and removes the database
password from error messages. Still, read a log before you share it.

A problem with the log never stops Keymaster: an invalid setting falls back to
its default, and a log file that cannot be written is reported once and left
aside.

## Keymaster on a server

A server keeps the database at home, and you use it from your laptop or any
other computer, for example over a VPN such as Tailscale. TUI, GUI and commands
work as they do with a local database, and hosts only need to be reachable from
the server.

```bash
# on the server
keymaster serve                      # listens on port 8443 until you stop it
keymaster server password            # needed for critical changes, see below

# on the device; it shows the server's fingerprint and asks if it is right
keymaster profile add home --server https://keys.example.net:8443 --identity ~/.ssh/id_ed25519

# on the server, with the public key of the device; prints the fingerprint
keymaster device add laptop "ssh-ed25519 AAAA..."

# on the device
keymaster --profile home
```

`keymaster serve` takes the place of the
[background process](#the-background-process): commands and windows of the same
user on the server go on working next to it. Other users of that machine connect
like any device.

**Compare the fingerprint** when you add the profile. From then on, Keymaster
refuses any other server at that address.

**The key of the device** can be a file, or `agent` for the SSH agent
(`agent:SHA256:...` if it holds several keys). A key with a passphrase is best
kept in the agent; on a terminal, Keymaster asks for the passphrase otherwise.
RSA keys under 2048 bits and DSA keys are refused.

### Critical changes need a password

A stolen laptop should not be enough to give someone access. A paired device can
look at everything, deploy, verify, rotate keys, add accounts and take access
away. The server's password or PIN is needed for what cannot be taken back once
it got out: adding keys and rules, changing the tags of keys and accounts,
editing or deleting accounts, transfers, and managing devices.

Backups, restoring them and `migrate` are not possible from a paired device at all,
as they hand out or replace everything at once. Do that on the server itself or in
its [admin UI](#admin-ui). The same goes for `rotate-key --all`, except for
the devices named in `rotate_all` in the [settings](#settings-of-the-server); one account
at a time works for all. The name counts, so take it out of the list when you remove the
device: another one paired under that name would have the right too.

It has at least 6 characters. Keymaster asks for it when needed, and again after
15 minutes without such a change. After 10 wrong ones in a row the device is
locked; `keymaster device unlock <name>` on the server lets it in again.
Until you set a password, devices cannot make these changes at all.

### A lost or stolen device

```bash
keymaster device list                          # when and from where each was last seen
keymaster device lock laptop                   # out at once, but still paired
keymaster device remove laptop --rollback 24h
```

Locking gives you time to look first; `keymaster device unlock laptop` lets it in again.
If someone else may know the server's password, change it, too.

Removing cuts the device off at once and then shows what it changed in the last 24
hours. If you agree, those changes are undone; what someone else changed since
stays. Deploy afterwards, as hosts only change then. What the device did on
hosts cannot be undone from here, such as rotated keys or onboarded hosts; it is
listed so you can look at it. The **Clients** page of the TUI and the GUI does
the same.

For this, Keymaster keeps the values before and after each change for 30 days. The
audit log shows them, with secrets only as changed. They include secrets such
as old system keys, are stored like the current ones, and never go into
backups.

### Settings of the server

They are in the `server` section of the configuration file. Each can also come
from the environment, for example `KEYMASTER_SERVER_LISTEN`; lists are
separated by commas.

```yaml
server:
  listen: ":8443"            # or --listen
  path: ""                   # for example /keymaster, behind a proxy
  tls: self                  # self, files or off
  tls_cert: ""               # for files; read again when they change
  tls_key: ""
  second_factor: required    # off: no password needed, for protected networks
  rotate_all: []             # names of the paired devices that may use rotate-key --all
  trusted_networks: []       # paired devices there need no password
  trusted_proxies: []        # whose X-Forwarded-For counts
  keep_changes_days: 30      # -1 keeps no values, so nothing can be undone
  admin_listen: ""           # for example 127.0.0.1:8444, see Admin UI
  admin_url: ""              # where browsers find it, behind a proxy
  admin_passkey_file: ""     # optional private file for admin WebAuthn credentials
  backup:
    dir: ""                  # a folder on the server; without it, no scheduled backups
    every: 24h
    keep: 7                  # older ones are deleted
```

- **Scheduled backups** are like those of `keymaster backup`, without the audit log, and
  hold the private keys that reach your hosts: only the user of the server may read the
  folder. Copy them to another machine, as a broken disk takes both. Only files named
  `keymaster-auto-...` are ever deleted. In the environment, the settings are
  `KEYMASTER_SERVER_BACKUP_DIR`, `_EVERY` and `_KEEP`.

- **`tls: self`** needs no certificate of yours: the server makes one from its
  identity, and devices know its fingerprint. With **`files`**, devices check your
  certificate like a browser does, and the fingerprint as well.
- **Behind a proxy** such as [Nginx](#behind-nginx), use `tls: off` with a `listen` address that
  only the proxy reaches, for example `127.0.0.1:8443`, and enter the proxy in
  `trusted_proxies`. The proxy sees all traffic, passwords and secrets
  included, so it has to be as trustworthy as the server.
- **`trusted_networks`**, for example `[192.168.1.0/24]`, lets paired devices at
  home work without the password. The server decides by the address it sees, so
  check it with `keymaster device list` first. Behind Docker it can be the gateway
  of the bridge, and behind a Tailscale subnet router the address of that router,
  for *every* device. Never trust such an address.

### Admin UI

> **Work in progress:** the admin UI is bare bones for now. Its functions work, but it has
> no design yet, and pages may change.

The server can show a small admin UI in the browser: add, lock, remove and roll back devices,
see when each did something, who uses the server and what they lock, end sessions, set the
password, make and restore backups, rotate all keys, clean up the database or move to another
one, and look at the settings, the log and what happened. The status page warns, for example
when a device is locked. Accounts and keys are not in there. It is off until you give it an
address of its own:

```yaml
server:
  admin_listen: "127.0.0.1:8444"
```

Restart `keymaster serve`, then get a link that logs your browser in. It works once,
within a minute:

```bash
keymaster server admin
```

From a paired device, `keymaster --profile home server admin` does the same and needs the
server's password. You can also log in with that password itself, if it has at least 10
characters that are not all digits; a PIN is not enough. After 10 wrong ones only a link works.
A login ends after 30 minutes without use, even if the page stays open, and after 12 hours.

**Backups, restoring them, rotating all keys, moving the database and changing the password** need the server's
password again, and then every 15 minutes without such an action. Without a password they are
off, so set one first. A restore starts with a backup of what is there, with the audit log if
the restore replaces it: in `backup.dir`, or downloaded by your browser. Rotating all keys goes on when you close the page. Nobody is
asked anything meanwhile, so a host whose key changed fails; its account keeps the old key.

**To move to another database**, for example from SQLite to PostgreSQL, enter its DSN on the
database page and test it. It has to be empty. The server copies everything, also what a backup
leaves out: paired devices, the password, its identity, and what a rollback needs. Then it puts
the new database into the profile it runs with and ends with an error, so that systemd or
Docker start it again; otherwise start it yourself. The old database is not touched. To go
back, stop the server and make its profile, such as `default-old`, the default; changes made
since are only in the new one. If a flag or variable such as `KEYMASTER_DATABASE_DSN` names
the database, as is usual in containers, the server cannot move by itself.

**To undo what a device did**, open its page, pick the day it started, and look at the
preview. The server undoes exactly that: if anything changed since, it refuses and you look
again. The commands, TUI and GUI are as strict.

**Only browsers on the server itself and in `trusted_networks` get in**, and they have to
log in there, too. From elsewhere, an SSH tunnel makes your browser one on the server:
`ssh -L 8444:127.0.0.1:8444 server`, then open the link.

- **On `127.0.0.1`** it is not encrypted, as nothing leaves the machine. On another address it
  uses the `tls` setting. With `self`, browsers warn about the certificate, and again after
  each restart; `files` avoids that.
- **Behind a proxy**, enter it in `trusted_proxies`, have it pass `X-Forwarded-For` and the
  `Host` header on, and set `admin_url` to the address in the browser. The proxy has to
  take a path such as `/admin/` off.
- **In a container**, `127.0.0.1` is the container's own. Use `:8444`, publish the port, and put your home
  network into `trusted_networks`. If the page says that the server sees you at an address of
  Docker, put a proxy in front instead: trusting that address would trust everyone.
  The status page says that the server runs in a container. The server is called by its profile there, or
  by the type of its database if a variable names that; elsewhere by its hostname.

### Admin passkeys

To enable passkeys, set `server.admin_url` to the trusted HTTPS URL used
by browsers and set `server.admin_passkey_file` to a file in a private
directory writable by the server. The admin URL must use a DNS hostname
covered by the HTTPS certificate. For example:

```yaml
server:
  admin_url: https://keys.example.org:8444/
  admin_passkey_file: /var/lib/keymaster/admin-passkeys.json
```

In the admin UI, open **Settings → Passkeys**. Give the passkey a name and
enter the current server password, then complete the browser prompt. After
signing out, use **Sign in with a passkey**. Passwords and one-time login
links remain available.

A passkey ends with the server password it was added under. Changing or removing
that password removes all passkeys and logs out all other browsers, so nobody who knew
the old one keeps a way in; add yours again afterwards. This also holds if you
change it with `keymaster server password` while the server is stopped. To revoke
a single one, remove it under **Settings → Passkeys**: browsers signed in with it are logged out.
The Activity page records additions, removals and refused sign-ins.

Back up the passkey file and keep the same admin origin to preserve access across
a restore.

### Keys in other files

An SSH server can take keys from more places than the file Keymaster manages.
Debian and Ubuntu, for example, also read `.ssh/authorized_keys2`. Whenever
Keymaster adds, deploys to or verifies a host, it looks at the server's
configuration (`sshd_config` and what it includes) and tells you if there are keys
elsewhere. You see it on the account, in the analytics and in
`keymaster account health`. Keymaster never removes those keys, and nothing fails
because of them.

It cannot always tell for sure, and then says so:

- On Red Hat, AlmaLinux, Fedora and openSUSE only root may read the configuration.
  With another user, Keymaster only looks for `authorized_keys2`.
- `Match` blocks count for certain only if they depend on the user name alone.
- A program can supply keys (`AuthorizedKeysCommand`, as on Arch). Keymaster names it,
  but does not know its keys. The same goes for certificates, which it does not check.
- It does not see options given to `sshd` on the command line.
- It is tested on Linux. macOS and FreeBSD should work the same; on Windows
  Keymaster does not find the configuration.

This finds forgotten keys. A host that someone took over can hide them.

On OpenWrt, Dropbear reads root's keys only from `/etc/dropbear/authorized_keys`: set
that as the path below.

### Custom SSH authorized-keys paths

Set the SSH connector's **Authorized keys path** account field to the file
the host uses, as seen by SFTP. It keeps letter case and is not subject to
tag length limits. An empty field uses `.ssh/authorized_keys`. For an account
that already uses an `authorized_keys_path:` tag, the tag is still read.

To move an existing tag into the field, enter the exact same SFTP path in
the field, verify the account, and remove the tag only after verification
succeeds. A conflicting field and tag stop the operation. On first use of
an older tag-based account, Keymaster checks the file against its last
recorded deployment before rewriting it.

An account that was added manually and verified before upgrading may have a
cached file hash even if Keymaster never deployed to it. The old cache can
make verify and deploy fail with `authorized_keys_path_change` after you set
a custom path. If you know Keymaster never deployed to that account, record
its settings and account-specific rules, remove the account record from
Keymaster, then add it again manually. Set **Authorized keys path** and restore
any account-specific rules before the first verify or deploy.

Changing a deployed account to a different file is a separate host
migration. Keymaster refuses to switch the recorded path in place. Keep an
independent login, reconcile and revoke stale keys in the old file, and
set up the account for the new file only after verifying the host's SSH
configuration and access. Keymaster does not automatically delete the old
file.

### In a container

The image `ghcr.io/toeirei/keymaster` runs `keymaster serve`, for AMD64 and ARM64,
without root and without a shell. With the
[compose file](contrib/docker/compose.yaml) and its
[settings](contrib/docker/.env.example):

```bash
cp .env.example .env      # optional settings
docker compose up -d
docker compose logs       # shows the fingerprint
docker compose exec keymaster keymaster server password
docker compose exec keymaster keymaster device add laptop "ssh-ed25519 AAAA..."
```

The database is SQLite in the volume `/data` unless you name another. The volume
also holds the identity of the server: without it, devices refuse the server as
a different one. The settings above come from the environment, such as
`KEYMASTER_SERVER_TRUSTED_PROXIES`.

To keep a backup outside the container, download it in the [admin UI](#admin-ui), or
make it in the container and copy it out:

```bash
docker compose exec keymaster keymaster backup /data/backup.json.zst
docker compose cp keymaster:/data/backup.json.zst .
```

### Behind Nginx

[`contrib/nginx/keymaster.conf`](contrib/nginx/keymaster.conf) is an example, for a
host name of its own or a path such as `/keymaster`. Two lines matter:
`X-Forwarded-For`, as otherwise every device seems to be the proxy, and
`client_max_body_size 5m`. The usual timeouts are fine, also for long
deployments. The certificate has to be one that your devices trust.

### As a systemd service

[`contrib/systemd/keymaster.service`](contrib/systemd/keymaster.service) runs the
server as a user of its own; the setup is described in the file.

### Only the client

A device that only uses a server needs no database engine and nothing that
connects to hosts. The `client` build leaves both out; see
[build profiles](CONTRIBUTING.md#build-profiles). It has all interfaces, and works
with server profiles only.

## Onboarding an account

An account represents an existing remote login, such as
`deploy@server.example.com`, together with its SSH port and an optional
description. Keymaster does not create that login on the host. A user can have
one account per port of a host, for example for the system sshd and a Gitea
sshd next to it.

For an SSH account that needs a custom authorized-keys file, add the account
manually and set its **Authorized keys path** before the first deploy.
Onboarding installs and records the default file. Keymaster refuses an in-place
switch to a different file after the managed path is recorded.

To onboard an SSH account in the TUI:

1. Open **Accounts** and add the user, host, port, and optional description.
2. Choose a one-time login method: an SSH agent, a password, a private key, or
   manually adding the displayed public key to the host. A supplied password or
   private key is used temporarily and is not stored as the connector secret.
3. Verify the host key fingerprint and choose which existing keys to import.
4. Review the warnings and confirm. Keymaster generates a system key for the
   account, installs it with restrictions, and verifies that it can connect.

**Onboarding rewrites `authorized_keys`.** Unselected keys and skipped lines
are removed if you proceed. Review them carefully and keep independent recovery
access in case onboarding or rollback fails. Subsequent deployments also
rewrite the managed file, so manual edits can be overwritten.

When upgrading an older database, account labels become descriptions. Labels
already discarded by an earlier upgrade cannot be recovered, and legacy account
tags are discarded. Accounts migrated from a shared system key can still share
it; rotate each account to give it an independent key.

## Managing accounts and keys

Use **Accounts** and **Public Keys** in the TUI. In both lists, `space` checks
rows and `m` opens the actions for the checked rows (or the current one), such
as deploy or verify. Or use the CLI:

```sh
keymaster account list
keymaster account show user@host
keymaster key list
keymaster key show 1
keymaster key set-description 1 "Proxmox host 1"
```

Replace example IDs with the IDs shown by the list commands. To give a key to
an account, add a [rule](#tags-and-rules) for the two (the account is an ID,
host, `user@host` or `user@host:port`); `rule delete` takes it away again:

```sh
keymaster rule add --key 2 --account user@host
```

Rules also give keys to many accounts at once. `account assign-key` and
`unassign-key` still work but are deprecated. Key descriptions are optional local metadata;
they are not written to `authorized_keys`. Different keys may share an SSH
comment. Use `--description` when adding a key, or `set-description` to edit
one (pass an empty string to clear it). `keymaster key --help` describes adding,
deleting, and setting expiry. Account and key changes
must be [deployed](#deployment-and-audit) to reach hosts.

`keymaster account create` creates an account record using the connector secret
supplied to it; it does not perform the guided host onboarding described above.
Use the TUI onboarding flow when adding a host for the first time.

To import public keys from an `authorized_keys` file:

```sh
keymaster import /path/to/authorized_keys
```

Use `-` instead of a filename to read from standard input. Imported keys are
not given to any account automatically. Invalid lines, lines without comments, and keys
whose comments already exist are skipped. The importer does **not** preserve
`authorized_keys` options; do not rely on restrictions in the source file
being retained when those keys are deployed.

To see the user keys that reach an account now, through rules:

```sh
keymaster show-keys user@host
```

This is not the complete remote file: it omits the system key, header, and
connector-specific options.

To generate SSH client configuration for active accounts:

```sh
keymaster export-ssh-client-config ./keymaster-ssh-config
```

The output file is overwritten if it exists. Omit the filename to print the
generated configuration to standard output; do not overwrite an existing SSH
configuration unintentionally.

## Tags and rules

Tags mark keys and accounts: `mine`, `nitrokey`, `os:debian`,
`site:berlin`, `customer:acme`. Keys and accounts share one set of tags. A tag is
lowercase letters, digits and `. _ : / -`, starts with a letter or digit and
has at most 64 characters; Keymaster lowercases what you type. A `:` has no
special meaning; `os:debian` is a convention you may follow, and the TUI can
group lists by the part before it.

```sh
keymaster key tag 3 mine nitrokey
keymaster account tag web1.example.com os:debian site:berlin
keymaster account untag web1.example.com site:berlin
keymaster key list --tag mine
keymaster account list --tag os:debian --tag site:berlin   # both tags
```

`key add` and `account create` take `--tag` too.

A **rule** gives keys to accounts while it lasts: one key, every key with a
tag or all keys, to one account, every account with a tag, or all accounts.
All keys for all accounts is refused.

```sh
# One key for one host
keymaster rule add --key 7 --account web1.example.com

# The ansible key on every Debian host
keymaster rule add --key 7 --account-tag os:debian

# All my keys on one host, until the end of the year (expiry is at the
# start of the given day, UTC)
keymaster rule add --key-tag mine --account web1.example.com --expires 2027-01-01

# Every key on the lab hosts
keymaster rule add --all-keys --account-tag lab

keymaster rule list            # --expired includes expired rules
keymaster rule set-expiry 2 2027-06-30
keymaster rule delete 2
```

In the TUI you need no rule for that first kind: press `l` (or the button) on
a key under **Public Keys** to check the accounts it goes to, or on an account
under **Accounts** to check its keys with `space`, `enter` or a click, then
save with `ctrl+s`. **Filter** narrows the list by tag or access, **View**
groups it by tag, and checking a group checks all in it. Each check is a rule
for that one key and account. What a wider rule gives stays checked, with the
rule named beside it; change that under **Rules**. New checks never expire, and
a changed account still has to be deployed.

Rules are live: a host tagged `os:debian` later gets the ansible key on its
next deployment, and untagging it takes the key away. Such changes mark the
accounts as outdated, so `keymaster deploy` picks them up. A rule may name a
tag nobody uses yet; `rule add` then warns, and the TUI asks before saving
(it offers the tags it knows, so create others from the CLI).

A key reaches an account through every rule that applies; it stays as
long as the longest of them, but never past the key's own expiry. To see what
reaches an account and why:

```sh
keymaster account show web1.example.com
```

lists each key with its expiry and the rules it comes from (`rule N`).
In the TUI, **Accounts** → `m` → **Effective keys** shows the same.

Tags can carry a color and a description, both optional: a hint for whoever
works with the tag later.

```sh
keymaster tag list
keymaster tag show os:debian          # its keys, accounts and rules
keymaster tag set os:debian --color blue --description "bookworm and later"
keymaster tag set os:debian --color auto   # back to the calculated color
keymaster tag rename debian os:debian      # merges if os:debian exists
keymaster tag delete os:debian             # off all keys and accounts, with its rules
```

Every tag has a color calculated from its name, the same everywhere. A chosen
color is one of `gray`, `red`, `orange`, `yellow`, `green`, `cyan`, `blue`,
`magenta` (matching the theme) or a hex color such as `#3b82f6`.

In the TUI, the key and account forms have a tags field (`enter` adds a tag)
and the lists a tags column; search finds tags, and **View** groups by tag or
by the part before `:`. The lists also count the rules naming each key or
account, and the keys or accounts they reach, as active/total (`2/3`). **Tags** renames and deletes tags and
sets colors and descriptions; **Rules** creates, edits and deletes rules and warns about a rule that matches nothing
yet. It picks each side from a grouped list (all, tags, then the keys or
accounts); type to search it.

To keep one tag from turning up in many spellings, tags fields suggest the
tags that exist while you type: `↓`/`↑` pick one and `enter` adds it, `tab`
completes the input. `enter` without a pick adds what you typed. A tag that
does not exist yet is marked **new tag**, and when it looks like existing
ones (`web-server` and `webserver`, `debian` and `os:debian`, a typo or a
plural) they are named. To clean up variants that exist already, the
**Tags** page has a **Look-alikes** column and a filter for it: check the
variants, choose **Merge** and pick the name to keep. Their keys, accounts
and rules get that tag, all in one step.

**Delete** on that page takes a tag off all keys and accounts at once. The rules
using it are deleted too, as they would match nothing any more, so the access
they gave ends with the next deployment; Keymaster asks before that.

Links from older versions became rules for one key and one account, with the
same expiry, and global keys became rules for all accounts; their hosts do not
change. `key add --all-accounts` gives a new key to all accounts, and
`key list --all-accounts yes` lists the keys a rule gives to all accounts.
`--global`, `key enable-global` and `key disable-global` still work but are
deprecated.

## Deployment and audit

```sh
# Deploy pending changes to all active accounts
keymaster deploy

# Deploy to one account
keymaster deploy user@host

# Check active accounts for drift, or check one account
keymaster audit
keymaster audit user@host

# Only the active accounts with all of these tags, e.g. from cron
keymaster audit --tag os:debian --tag site:berlin
keymaster deploy --tag os:debian
```

An unknown tag is an error; a known tag without active accounts prints
"No accounts to process." and succeeds. In the TUI, **Deploy** and **Verify**
have a tags field that narrows the chosen accounts (outdated or all) to those
with all of the tags.

In the graphical interface, **Deploy** and **Verify** take the whole window.
Both choose the accounts first and then read the hosts, which writes nothing.
The review shows per account, per key or as lines of `authorized_keys` what is
added, removed or updated, and the rule or reason behind it. Untick an account
to leave it as it is. A host that does not answer is listed with its error and
is not deployed to. Keys that Keymaster does not know can be added from there,
with a rule for the accounts they are on; otherwise a deploy removes them.
After a verify, bringing hosts in line starts a deploy with its own review.
Changes made on a host between the review and the deploy are overwritten, as
with every deploy.

Commands that accept an account selector generally accept its ID, hostname,
`user@host` or `user@host:port`. If a hostname or `user@host` matches multiple
accounts, add the port or use the numeric ID from `keymaster account list`.

Deployment renders the managed `authorized_keys` from the database. A
successful deployment is necessary for access changes to take effect on
the host. Removing a key does not terminate existing SSH sessions.

An audit compares the remote file with the configuration rendered from the
database, normalizing line endings and trailing whitespace. It does not repair
drift. The TUI's **Audit Log** is different: it records Keymaster activity.
Select a log entry and press Enter to inspect its complete recorded details;
scroll with the arrow keys or `j`/`k`, and close with Esc.
Press `f` in the audit log to cycle between all activity, notable activity, and
activity needing attention. Notable activity hides successful verification
checks and their requests; activity needing attention shows recorded failures
and partial outcomes. Unknown or incomplete historical entries remain visible
under notable activity. Filters never remove recorded entries.

The dashboard defaults to notable activity. Change it under **Settings →
Dashboard activity**, or set `dashboard_audit_filter` to `all`, `notable`, or
`attention` in the configuration file.

## Dashboard and analytics

The dashboard shows four tiles, most important first: **Attention** (the
findings below), **Deployment** (how many hosts are up to date), **Accounts &
keys** (with keys that expire soon or are weak) and **SSH servers** (the most
common releases). Recent activity fills the space left. On small terminals,
down to 80x24, the tiles lose their frames and the least important parts are
left out.

**Analytics** in the menu is one page of tiles:

- **Attention**: what to look at, most serious first.
- **SSH servers**: server software and version, with how many accounts run
  each.
- **System keys**: the types of Keymaster's own keys, for example to find the
  hosts still on RSA.
- **User keys**: key algorithms, with weak keys (DSA, RSA below 2048 bits)
  counted apart.
- **Key expiry**: keys that expired, expire within 30 days, later or never.

The arrow keys move through the rows, `tab` jumps to the next tile. A box
below the tiles explains the selected row; on tall terminals it also says
what the colors mean (red needs action soon, yellow is worth a look). `enter`
lists the accounts or keys behind a row. In an account list, `m` deploys to
the checked accounts or rotates their system key, and `enter` shows what
Keymaster knows about the host.

The findings, as `keymaster account health` prints them:

| Finding | Meaning |
| --- | --- |
| `failing` | The last 3 or more deploys or verifies failed; the detail is the kind of error |
| `nothing_works` | The host test found no key line that works |
| `rotation_pending` | A system key rotation did not finish; the old key may still work |
| `stale` | Keymaster has not reached the host for 30 days |
| `never_reached` | Keymaster has never reached the host |
| `keys_not_read` | The server does not read the file Keymaster writes |
| `other_keys` | The server also takes keys from the files listed, which Keymaster does not manage |
| `possible_keys` | There are keys in the files listed; Keymaster could not find out whether the server reads them |
| `foreign_login` | The last login used your SSH agent, not Keymaster's key |
| `weak_key_line` | Keymaster's key is `restricted` or `plain`, not limited to SFTP |
| `untested` | The host does not run OpenSSH and was never tested |
| `unusual_server` | The host does not run OpenSSH; support is best effort |

See [Keys in other files](#keys-in-other-files) for the ones about key files.
Inactive accounts have no findings. None of this contacts a host: it reads
what Keymaster recorded when it last logged in.

## System key and security

For SSH accounts, Keymaster stores its connector private key in the database
so it can reconnect without a separate `~/.ssh` directory or SSH agent. Newly
onboarded SSH accounts receive their own generated Ed25519 key. Legacy
accounts may still share a migrated key until rotated.

Account connector secrets, including system private keys, are stored
**unencrypted** in the database and included in backups. Imported user access
keys are public keys; deployments write public keys to the remote host. Anyone
who can read the database or a backup can obtain its connector secrets.

**Treat the database, SQLite sidecar files, backups, and database credentials
as secrets.** Restrict access and file permissions (for example, `0600` where
supported) and store them securely. The configuration can also contain
database credentials.

### System key restrictions

For SSH accounts, Keymaster adds restrictions to its system public key when
deploying. On a server that honors these options, the key directly permits
SFTP only, not an interactive shell or forwarding. **This is not a filesystem
sandbox:** SFTP can access files allowed by the remote account's permissions,
including potentially `authorized_keys`. A compromised system key is still
dangerous.

The managed file contains a header with the serial (the
[version of the system key](#rotating-the-system-key)), key fingerprint, payload
hash, and a one-line shell command to check the hash. This example is schematic;
the actual header contains the full command and key:

```text
# Keymaster Managed Keys (Serial: 1)
# Managed Key Fingerprint: SHA256:...
# Payload Hash: sha256:...
# Verify: h=$(sed '1,/^$/d' ~/.ssh/authorized_keys | ...) ...
command="internal-sftp",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAA... do not remove
```

`command="internal-sftp"` forces SFTP, the `no-*-forwarding` options disable
the listed forwarding methods, and `no-pty` prevents terminal allocation.
The payload hash is a local consistency check, **not a signature**: someone
able to change the file can also change the recorded hash.

### Hosts that do not run OpenSSH

`internal-sftp` exists only in OpenSSH. Other SSH servers refuse the line above
or close the session, so each SSH account has a setting for how its system key
is restricted (**Restriction of Keymaster's key on the host** in the account's
connector settings, `--secret key_line=...` on the CLI):

| Restriction | Line options | For |
| --- | --- | --- |
| `sftp` (default) | `command="internal-sftp",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty` | OpenSSH, PKIX-SSH |
| `sftp-server` | `command="<path>",no-...,no-pty` with `--secret sftp_server_path=/usr/lib/sftp-server` | Dropbear and other servers that run a forced command but have no `internal-sftp` |
| `restricted` | `no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty` | servers that take the options but run no SFTP-only command; **the key can run commands** |
| `plain` | none | TinySSH, wolfSSH and others that reject options; **the key has the account's full access** |

Pick the strongest one the host accepts. Keymaster remembers which SSH server
answered at the last login: account lists mark hosts that do not run OpenSSH
(the `SERVER` column of `keymaster account list`), and the account's edit page
and `keymaster account show` list the server, the key type it accepted, its
`server-sig-algs` and, if the account uses another restriction, the strongest
one known to work on that server. You can change it any time: the next
deploy writes the new line, and if Keymaster cannot log in with it, the
previous `authorized_keys` is restored and the deploy fails, so a wrong choice
does not lock you out. Account transfer needs `sftp`, because only OpenSSH is
known to let the temporary key expire on its own (`expiry-time`).

Onboarding picks the restriction known to work on the server it talks to:
`sftp` for OpenSSH and unknown servers, `sftp-server` with
`/usr/lib/sftp-server` for Dropbear, `plain` for TinySSH and wolfSSH. If you
tested the host during onboarding, the test result wins. Should the line not
work after all, onboarding fails safely (the previous `authorized_keys` is
restored). The review page shows the key type and restriction before you
finish, with a warning for `restricted` and `plain`. A key without options
commented just `do not remove` may be an old Keymaster key; it is listed
unticked. The bootstrap key shown for manual onboarding carries the `sftp`
options; on a host without OpenSSH, paste it without the options (from `ssh-`
on).

To see which SSH servers your hosts run, open **Analytics** in
the TUI menu or run `keymaster account servers`: one line per software and
version with how many accounts run it, most accounts first; hosts Keymaster
has not logged in to yet are listed as unknown. The dashboard shows the most
common ones. Both read what Keymaster recorded at the last login and contact
no host.

### Testing a host

If you do not trust what a host reports about itself, let Keymaster find out:

```sh
keymaster probe user@host
```

In the TUI, press **m** on an account and choose **Test host (temporary
keys)**. Keymaster logs in with its own key, adds temporary keys to
`authorized_keys` and logs in with each of them: one per key type the host's
`server-sig-algs` does not rule out, then one per restriction, strongest first,
until one still allows SFTP. Afterwards it writes the original file back and
reads it back to check. The temporary keys exist only in memory.

Keys the host refuses count there as failed logins, so fail2ban, sshd's
`PerSourcePenalties` and similar tools may briefly block your address.
Keymaster says how many logins the test may take and asks before it starts;
without a terminal to ask on, it refuses. It pauses a second between logins.
If the host stops answering during the test (blocked, or gone from the
network), the test stops, puts `authorized_keys` back and keeps no result,
since it could no longer tell a refused key from a blocked address.

The result (accepted and refused key types, the strongest restriction that
worked) shows up in the account's host details and `keymaster account show`,
and is suggested there if the account uses a different restriction. Keymaster
does not change the setting itself.

During onboarding in the TUI, the review page offers **Test host** when the
host can be tested over the onboarding connection. The test runs the same
way; the new account then gets the best key type and the strongest restriction
that worked. If nothing worked, finishing stops before anything is written.

### Rotating the system key

```sh
keymaster rotate-key user@host

# Rotate every active account; failures do not stop the others
keymaster rotate-key --all

# Switch to another key type
keymaster rotate-key --type mldsa44-ed25519 user@host
```

In the TUI, check one or more accounts, press **m** and choose **Rotate system
key**.

The new key has the same type as the old one unless `--type` is given. A type
Keymaster cannot generate, such as DSA, is replaced by Ed25519.

| `--type` | Use |
| --- | --- |
| `ed25519` | Default for new accounts |
| `ecdsa-p384` | Hosts or policies that do not accept Ed25519 |
| `ecdsa-p256` | Older hosts that take neither Ed25519 nor P-384 |
| `rsa` | 3072-bit RSA for old or embedded SSH servers; signs with `rsa-sha2-512` or `rsa-sha2-256` where the host names them |
| `mldsa44-ed25519` | Post-quantum hybrid, needs OpenSSH 10.6 or later on the host |

Before it changes anything on the host, `rotate-key` asks the host which
public key algorithms it accepts (`server-sig-algs`, RFC 8308). This works
with any SSH server that sends the list and does not depend on the version the
host reports. If the list leaves out the new key type, the rotation stops
there. If the host sends no list, or one that is plainly incomplete, Keymaster
asks whether to try the key type; with no one to ask, the rotation stops. A
try is safe: if the host does not accept the new type, the previous
`authorized_keys` is restored and the old key stays in use.

Onboarding picks the key type the same way: the first type of the table above
(post-quantum last) that the host names in `server-sig-algs`. A host that
sends no list gets Ed25519; the login check after writing restores the host
if it refuses that.

With every deploy, audit, rotation and onboarding Keymaster records with the
account what the host said about itself: the server's identification string
(for example `SSH-2.0-OpenSSH_9.6`), when it was seen and the type of the
system key that logged in.

Each account counts the versions of its system key: the first is 1, and every
rotation, or a key you replace by hand, adds one. So after replacing a
compromised version 3, the account is at version 4. You find it as `Serial` in
`keymaster account show`, on the edit page in the TUI, in the header of
`authorized_keys` on the host, and in the audit log of the rotation. Accounts
from releases that did not count yet show the old number, usually 0, until their
next rotation.

Rotation installs and tests a new key before removing the old one. If final
cleanup fails, both keys may remain authorized; investigate and retry
deployment. Keep independent recovery access in case rotation or rollback
fails.

For vulnerability reporting, see the [Security Policy](SECURITY.md).

## Account transfer

On the source instance, select the account in the TUI, press **m** and choose
**Transfer**, or run:

```sh
keymaster transfer create user@host --out transfer.key
```

The TUI can display, copy with **c**, or save the temporary private key. The
source account is deactivated, but its existing key remains available until
takeover. The transfer key expires after 24 hours by default; `--ttl` can set
another duration up to 720 hours. The target SSH server must support the
`expiry-time` authorized-keys option. The CLI writes to a new file with
`--out`, or to standard output if it is omitted.

On the receiving instance, add the account using **Private key (used once,
never stored)**, entering the host, user, and port and supplying the temporary
private key. Review the existing-key selection and warnings before confirming.
Successful onboarding replaces the transfer key and the source instance's key
with the receiving instance's own key. Skipped lines are removed if you
proceed.

The temporary key grants access to the host. Share it securely and delete saved
copies after use; a copied key remains in the clipboard until replaced. If
takeover fails, investigate before retrying or reactivating the source. A
database failure after the receiving instance changes the host can leave
neither instance able to connect; retain independent recovery access.

## Backups, restore, and database migration

```sh
# Create a compressed backup
keymaster backup ./keymaster-backup.json.zst

# Include the audit log of the last 90 days, at most 10000 entries
keymaster backup ./keymaster-backup.json.zst --audit --audit-days 90 --audit-max 10000

# Replace all accounts, public keys, tags and rules with the backup, after confirmation
keymaster restore ./keymaster-backup.json.zst
```

The TUI's **Database** page does the same: back up to a file, restore from
one, or migrate into another database. With a profile on a server, all of this
works only on the server itself or in its [admin UI](#admin-ui).

Backups contain connector secrets, including system private keys. Protect them
like the database. The audit log is included only with `--audit`;
`--audit-days` and `--audit-max` keep the file small by dropping older entries.
An existing output file is overwritten; without an output path the name is
`keymaster-backup-YYYY-MM-DD.json.zst`. A restore is destructive; it also
replaces the audit log if the backup includes one, and keeps the current one
otherwise. Backups without the audit log keep the previous file format, so
older versions can still restore them.

Backups record the latest migration of the source database. Restore rejects
backups whose migration is unknown to this Keymaster version; upgrade the
client before restoring them. Version 1 backups have no migration metadata and
cannot be verified or restored. Upgrade the source installation and create a
new backup instead. Import and export also require the live database's
migrations to match the running client.

To migrate the configured database to a separate PostgreSQL database:

```sh
keymaster migrate --type postgres --dsn "host=localhost user=keymaster dbname=keymaster"
```

The target's schema is created as needed and its accounts, keys, tags and
rules are replaced. The audit log is copied as well; trim it with
`--audit-days` and `--audit-max`, or leave it out with `--audit=false`. Use a separate
target, then point your profile's `type` and `dsn` at it, or add it as a new
[profile](#profiles).
The command also supports `sqlite` and `mysql` targets; use a DSN appropriate
to the chosen backend.

For database maintenance:

```sh
keymaster db-maintain
```

This runs the configured database's VACUUM or OPTIMIZE operation.

## Decommissioning an account

```sh
keymaster decommission user@host
```

Keymaster removes its system key and header from the host, leaving other keys
in place, then deletes the account and the rules naming it. If the host cannot be
cleaned up, the account is kept. `--force` deletes it anyway, leaving
Keymaster's key on the host; `--yes` skips the confirmation prompt.
`keymaster account delete <id>` provides the same operation by account ID.

## Troubleshooting

Use `keymaster -vv <command>` for startup and configuration diagnostics, and
look into the [log file](#logging). `keymaster debug` shows which configuration
file is used, why it could not be read, and the settings, flags and
environment Keymaster sees, with the database connection string and other
secrets hidden. Review diagnostic output before sharing. Use
`keymaster version` to report the installed version.

In the TUI, choose **Help → Report a bug** to draft a bug report on GitHub. The
draft includes the Keymaster version, OS/architecture and configured database
type, but no database connection string or key data. If a browser cannot be
opened, copy the displayed link (press `c` to use the clipboard, or remove line
breaks when copying manually). Review the draft and
any logs or screenshots for sensitive information before submitting. Report
security vulnerabilities privately as described in the [security policy](SECURITY.md).

For command syntax, run `keymaster <command> --help`. For common questions
about accounts, identity, and security, see the [FAQ](FAQ.md).

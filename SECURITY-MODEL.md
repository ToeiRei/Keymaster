<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# Security model

How Keymaster decides whom to ask for what, and why. This is for people who work on
Keymaster. What an attacker can and cannot do is in [SECURITY.md](SECURITY.md), how to set
things up in [DOCUMENTATION.md](DOCUMENTATION.md#keymaster-on-a-server).

Keymaster is there to take work off people's hands, so its security must not feel like
we hate our users. People unlock their client like a phone, with a short PIN or a
fingerprint. Scripts get a token. How strict that is depends on where the client is, and on
a setting.

Parts marked **planned** are agreed on, but not built yet. Whoever builds one updates it here.

## Checklist for a new feature

1. Does it give someone access, hand out secrets, or destroy something nobody can get
   back? **If not, don't ask.** We call these *important changes*.
2. Which right does it need: `read`, `deploy` or `all`?
3. Can the client answer without the user typing, with a fingerprint or a token?
4. If the answer is no, does the message say how to go on?

## Principles

- **It works well without setting anything.** Settings are for those who want more or less.
- **Ask once, not for each change.** People who are asked all the time stop reading the question.
- **Use what the client can do:** fingerprint before PIN, PIN before password.
- **No dead ends.** In the worst case the client is locked, and the message says how to
  unlock it.
- **We assume basic decency:** an encrypted disk and a screen lock. The PIN is for what is
  left, such as a laptop left open or a copied key file.
- **A client alone is not enough to give someone access.** If that does not hold, the rest is
  pointless.

## Who uses Keymaster

| | How | What they notice |
|---|---|---|
| Single user | local | nothing, is never asked |
| Power user | several clients, one server | a PIN before important changes, at most every 8 hours |
| Automation | scripts and AI agents (MCP) | a token, nothing to type |
| Enterprise | many people, one server | stricter defaults; a login per person comes later |

## Where the client is

| Way in | Who can use it | Asked for |
|---|---|---|
| Named pipe (Windows) or socket (Linux, macOS) | only the same user, which the system checks | nothing |
| `127.0.0.1` | every user and program on that computer | pairing and PIN |
| Home network or VPN | whoever is in it | pairing and PIN; no PIN if it is in `trusted_networks` |
| Anywhere else | everyone | pairing and PIN |

**`127.0.0.1` is not the same as local.** Behind Nginx, a tunnel or Docker, all of the
internet can seem to come from there, and Keymaster cannot always tell. So it never trusts
that address by itself. Someone without a proxy can put it into `trusted_networks`.

Today it is the server's password instead of a PIN.

## The PIN (planned)

- Each client has its own, at least 4 digits, chosen when it is first needed.
- Asked before the first important change, then not for 8 hours, in all windows and commands
  of that client. Looking, verifying and deploying never ask.
- Three wrong ones lock the client. It is unlocked on the server, in the admin UI, or from
  another client.
- **The server checks it and counts the tries.** That is why 4 digits are enough. If the PIN
  only protected a file on the client, all 10,000 could be tried in no time.
- 1234, 0000 and the like are refused: they are the three a thief would try.
- It is worth nothing without the key of its client.
- Clients paired before there were PINs give the server's password once to choose one.
  Without a password, that works for 24 hours after pairing or unlocking. Otherwise a thief
  could choose the PIN of a client that never had one.

## Fingerprint and face (planned)

They take the place of the PIN; nobody needs both.

| Client | With |
|---|---|
| Android | fingerprint, face or the phone's PIN; first, together with the Android client |
| Windows, macOS | Windows Hello, Touch ID |
| Linux, KDE and GNOME alike | the desktop's own dialog (polkit): a fingerprint if one is set up, otherwise the login password |
| All | a FIDO2 stick |

On Linux the desktop only tells the client that it was the user, while a phone keeps the
key itself in secure hardware. That is weaker, but good enough given the encrypted disk and
the screen lock.

## Admin UI

- It takes the server's password, a link or a passkey, never a PIN.
- **Planned:** whoever logged in with the password is not asked for it again until they are
  logged out, which happens after 30 minutes without doing anything. Whoever came by link or
  passkey gives it once, and only for backups, restoring, moving the database, rotating all
  keys and changing the password. Today everyone gives it again for these.

## Tokens (planned)

For everything without a person in front of it:

```bash
keymaster token add ci --may deploy                  # on the server; prints the token once
KEYMASTER_TOKEN=kmt_... keymaster deploy ...         # in the script
```

- **As easy as a bearer token, but it is never sent.** It holds the server's address, its
  fingerprint and a private key, and the client logs in by signing, as every client does. A
  proxy or its log never sees it.
- What it can do is fixed when it is made:

  | Right | Allows |
  |---|---|
  | `read` | look and verify |
  | `deploy` (default) | that, and deploying and rotating single accounts |
  | `all` | that, and keys, rules, tags and accounts |

- Never, even with `all`: managing clients and tokens, passwords, backups and restoring. A
  stolen token must not be able to make more of them.
- It can have an end and a network it works from. With `all` and neither, Keymaster warns.
- **MCP is the CLI with a token**, better not with `all`: an agent reads texts from hosts,
  where someone could hide instructions.
- The CLI a person types into is a normal client and shares its PIN. If it skipped it, a
  thief would just use the CLI.

## Settings (planned)

```yaml
server:
  mode: normal           # or enterprise
  pin_length: 4
  pin_tries: 3
  ask_every: 8h          # 0: for each important change
  trusted_networks: []   # exists already
```

`mode: enterprise` only changes the defaults; each can still be set by itself:

| | `normal` | `enterprise` |
|---|---|---|
| PIN | 4 digits | 6 digits |
| Asked | every 8 hours | for each important change |
| Admin UI | password once per login | again for each sensitive action |
| Tokens | may have no end | need one |

- With more than 5 clients, or one from a public address, Keymaster suggests this once: "It
  looks like you are running a server for several people. Do you want stricter settings?" A no
  is a no.
- Only the server and its admin UI change these settings. Otherwise a stolen client would
  just turn its PIN off.

## Not decided yet

- A login per person instead of per client, for teams.
- A second person who approves important changes. The same could let an AI agent suggest a
  change that a person approves.

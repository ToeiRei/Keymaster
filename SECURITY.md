<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# Security Policy

The Keymaster project takes security seriously. We appreciate responsible disclosure of security vulnerabilities and will make every reasonable effort to acknowledge and address valid reports.

## Supported Versions

Keymaster is maintained by a small development team with limited resources. Consequently, **only the latest stable release receives security updates and support**.

Older releases are not actively maintained and will not receive backported security fixes. Users are strongly encouraged to upgrade to the latest stable release to benefit from the most recent security improvements and bug fixes.

You can obtain the latest release from the [GitHub releases page](https://github.com/ToeiRei/Keymaster/releases) or install it using:

```bash
go install github.com/toeirei/keymaster/v2@latest
```

## Reporting a Vulnerability

If you believe you have discovered a security vulnerability in Keymaster, please **do not open a public GitHub issue**.

Instead, report it privately via email to:

**security@stargazer.at**
Please include as much of the following information as possible:

- A description of the vulnerability and its potential impact.
- Steps to reproduce the issue, including relevant configurations or prerequisites.
- The affected Keymaster version.
- Proof-of-concept code or scripts, if available.

We aim to acknowledge security reports within **48 hours** of receipt. We will investigate reported vulnerabilities and work towards an appropriate fix.

We ask reporters to give us reasonable time to investigate and address vulnerabilities before publicly disclosing them. Coordinated disclosure helps protect Keymaster users while a fix is being developed and released.

Thank you for helping keep Keymaster secure.

## Threat Model of the Server

What `keymaster serve` protects against, and what it does not. How to set it up
is in the [documentation](DOCUMENTATION.md#keymaster-on-a-server).

**What is worth protecting:** the database. It holds the private keys that
reach your hosts, unencrypted. Whoever can read it, its backups, or the memory
of the server can log in to every managed account.

| Someone who ... | can |
|---|---|
| reaches the server over the network | see that it is a Keymaster server and its fingerprint; nothing else without a paired key |
| sits between device and server | not read or change anything with `tls: self`, as devices know the server's fingerprint; with a certificate from a CA, only by getting a false one for your host name |
| runs the proxy that ends the encryption | read and change everything, the password included |
| has a paired device, not the password | read all records but no secrets, deploy, verify, rotate keys, onboard and add accounts, switch accounts on and off, and take access away |
| has a paired device and the password | change everything, also decommission accounts, pair more devices and change the password; get temporary keys for single accounts with transfers. A backup with all private keys, or restoring one, is refused; the same password opens the admin UI, though, so limit `trusted_networks` of the admin UI and change the password when someone leaves |
| is the server's user, or root there | do everything; there the password is not asked for |
| opens the admin UI | nothing from outside `trusted_networks`; from there, only log in with a link or the password. PINs do not work, and after ten wrong passwords only a link does |
| is logged in to the admin UI | manage devices, the password and sessions, read the log, and see what each device did; with the server's password as well, which it asks for again, take a backup with all private keys, replace everything with another one, move the server to another database, make it connect to a database address of their choice, and rotate all keys; to reach keys and accounts, pair a device of their own, which the audit log shows |
| controls a managed host | not log in elsewhere: each account has a key of its own, unless accounts share one after an upgrade |

**The password** is checked by the server, which slows down wrong attempts and
locks the device after ten. `second_factor: off` and `trusted_networks` give it up,
for all paired devices or for those in a network. The server only sees
addresses: if Docker, a router or a proxy hides them, do not trust that network.

**A lost device** can be cut off at once and its changes undone for as long as they
are kept (30 days by default). What it did on hosts, and what it read, stays.

**Not covered:** denial of service, a compromised server, and a compromised
device while its owner uses it.

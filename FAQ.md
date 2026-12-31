<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->

# Frequently Asked Questions

## What does Keymaster do?

Keymaster helps you manage which SSH public keys are deployed to the
`authorized_keys` files of your managed accounts. It keeps your desired
configuration in a database and uses SSH/SFTP to deploy it without an agent
on the remote host.

## What is an account?

An account is a **remote login on a host**, such as `root@server.example.com`.
Keymaster also records the SSH port and can store a description to help you
recognize it.

For example, `root@server.example.com` and `deploy@server.example.com` are two
different accounts on the same host. Likewise, `root` on two different hosts
means two accounts. An account is not necessarily a person: several people may
use their own keys to log in to the same remote account.

## Does Keymaster create users or manage identities?

No. The remote login must already exist. Keymaster does not create operating
system users, manage groups or permissions, or replace an identity provider or
IAM system. You remain responsible for deciding who should have access and
what they are allowed to do after logging in.

## Is Keymaster a complete security solution?

No. Managing SSH public keys is one part of security, not a substitute for
system hardening, access reviews, monitoring, backups, or incident response.
Keymaster does not configure the SSH server, disable other authentication
methods, or prevent access through other accounts or services.

## How do keys relate to accounts?

Rules give keys to accounts: one key, all keys with a tag or all keys, to one
account, every account with a tag or all accounts. This determines which accounts receive the key when changes
are deployed; the SSH server still decides whether
to allow authentication. A key does not identify a person on its own; your
organization is responsible for tracking who controls it.

## Do changes take effect immediately?

Changes to keys and rules must be deployed to the affected accounts.
Until deployment succeeds, a host may still have the previous configuration.
Removing a key does not terminate SSH sessions that are already established,
and does not remove that key from accounts or systems you do not update.

## What happens to keys already on a host?

During onboarding, Keymaster lets you review and select existing keys to
import. Onboarding rewrites `authorized_keys`: unselected keys and skipped
lines are removed if you proceed. Later deployments manage the file based on
Keymaster's configuration, so manual edits can be overwritten. Keep
independent recovery access and review changes before deploying.

## What is the system key?

It is the key Keymaster uses to reconnect to a managed SSH account and update
its keys. Newly onboarded accounts receive their own system key. Its public
key is installed with SFTP-only restrictions on servers that honor them, but
SFTP can still access files permitted to that account; it is not a filesystem
sandbox.

Keymaster stores the system private key and other connector secrets unencrypted
in its database. Protect the database, its sidecar files, backups, and
database credentials. See [System key and security](DOCUMENTATION.md#system-key-and-security)
for details.

## What is the difference between the audit log and an audit?

The **audit log** records Keymaster activity. The `keymaster audit` command
checks managed accounts for differences between the remote `authorized_keys`
file and the configuration Keymaster expects. Neither is a replacement for
host-level logging or a complete security audit.

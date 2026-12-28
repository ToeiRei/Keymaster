# Keymaster browser management prototype

This optional build exposes a browser version of Keymaster's management GUI
over HTTPS. The web process is separate from the desktop and terminal entry
points. It uses a single operator account, a private network allowlist, and
an explicit inventory for operations that affect SSH accounts.

## Build

From the repository root, using Go 1.27.5:

```sh
mkdir -p out/keymaster-web/site
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o out/keymaster-web/keymaster-web ./cmd/production-web
GOOS=js GOARCH=wasm go build -trimpath -ldflags '-s -w' -o out/keymaster-web/site/main.wasm ./cmd/browser-demo
cp contrib/keymaster-web/site/* out/keymaster-web/site/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" out/keymaster-web/site/
go mod download github.com/go-gui-org/go-gui
gui_source=$(go list -m -f '{{.Dir}}' github.com/go-gui-org/go-gui)
cp "$gui_source/gui/backend/web/gogui.js" out/keymaster-web/site/
```

Run `keymaster-web` with the web assets, an existing Keymaster SQLite database,
an operator verifier, and a certificate chain and private key for your chosen
HTTPS hostname. The included systemd unit is an example. Adjust the local
paths and service account to match the installation.

## Configure an installation

Set `--origin` to the HTTPS origin operators open in their browsers, for
example `https://keys.example.org:8443`. Use the hostname covered by the
certificate and omit port 443 for standard HTTPS. Keymaster uses that
origin to enforce same-origin writes and its hostname as the WebAuthn
relying party. Clients use the origin they loaded, so a site-specific WASM
build is unnecessary. Keep the same hostname to continue using enrolled
passkeys.

| Option | Purpose | Default |
| --- | --- | --- |
| `--origin` | Browser-facing HTTPS origin | Required |
| `--listen` | Local IPv4 listen address and port | `127.0.0.1:8443` |
| `--allow-cidr` | Allowed direct client IPv4 subnet | `127.0.0.0/8` |
| `--site` | Static assets directory | `/usr/local/share/keymaster-web` |
| `--cert`, `--key` | HTTPS certificate chain and private key | Required |
| `--verifier` | Existing operator password verifier file | Required |
| `--database` | Keymaster SQLite database | `/var/lib/keymaster/keymaster.db` |
| `--inventory` | Approved SSH account list | `/etc/keymaster/guard.json` |
| `--lock` | Operation lock shared with scheduled jobs | `/var/lib/keymaster/operation.lock` |
| `--timers` | Comma-separated systemd timer unit names checked before writes | `keymaster-sync.timer,keymaster-audit.timer,keymaster-backup.timer` |

The example systemd unit loads its origin and network settings from
`/etc/keymaster-web/web.env`. Set them before starting the service. For
example, this binds to loopback only and expects the configured DNS name to
resolve there for your browser:

```ini
KEYMASTER_WEB_ORIGIN=https://keys.example.org:8443
KEYMASTER_WEB_LISTEN=127.0.0.1:8443
KEYMASTER_WEB_ALLOW_CIDR=127.0.0.0/8
```

For LAN access, use the server's LAN address in `KEYMASTER_WEB_LISTEN`
and the intended client network in `KEYMASTER_WEB_ALLOW_CIDR`. Operators
must connect over HTTPS using `KEYMASTER_WEB_ORIGIN`. Set alternative
paths or timer names with the corresponding flags in the service command.

The inventory is a JSON array of `[username, host, customPath]` rows.
Use `null` for an account that uses the default path. For a Synology
account, keep the existing custom path in both the inventory and Keymaster's
`authorized_keys_path` account tag. The guard still checks the exact account
and path against the database before a write. For example:

```json
[
  ["nasuser", "nas.example.org", "/var/services/homes/nasuser/.ssh/authorized_keys"],
  ["ops", "host.example.org", null]
]
```

## Web build 2.2.0-dev

**Settings → Operator sign-in → Manage Passkeys** lists the operator’s
passkeys. Enter a name and the current operator password, then select
**Add passkey** and complete the browser prompt. After signing out, choose
**Sign in with a passkey** on the HTTPS sign-in page. Use a current browser
with WebAuthn support. The operator password still works for sign-in and
recovery.

Removing a passkey stops it from signing in to Keymaster. To remove its
entry from your device or password manager, delete it there too. Sign out
to end the current session.

Keymaster stores public WebAuthn credentials in the private
`operator-passkeys.json` file alongside `operator.verifier`. Include that
file in the web-service state backup to preserve enrollments across
recovery. The browser or authenticator holds the private keys. The
credential store is bound to the configured LAN hostname.

Rebuild the server and WASM and use the updated site assets together.

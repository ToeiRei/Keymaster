//go:build js && wasm

package main

import (
	"context"
	"fmt"
	"net/http"
	"syscall/js"
	"time"

	"github.com/toeirei/keymaster/v2/ui/gui"
)

func main() {
	if err := run(); err != nil {
		js.Global().Get("document").Get("body").Call("setAttribute", "data-startup-error", err.Error())
		js.Global().Get("console").Call("error", err.Error())
	}
}

func run() error {
	location := js.Global().Get("location")
	if location.Get("protocol").String() != "https:" {
		return fmt.Errorf("Keymaster web requires HTTPS")
	}
	origin := location.Get("origin").String()
	ctx := context.Background()
	production := &liveClient{origin: origin, http: &http.Client{Timeout: 15 * time.Second}}
	if err := production.refresh(ctx); err != nil {
		return err
	}
	return gui.Run(ctx, gui.Options{Client: production, BrowserLive: true, OpenPassword: openPasswordForm, OpenPasskeys: openPasskeys, OpenSessionTimeout: openSessionTimeout, SignOut: signOut, CheckNavigation: production.checkNavigation, Profile: "Production", Version: "2.2.0-dev", Database: "SQLite"})
}

func openPasskeys() { js.Global().Call("openKeymasterPasskeys") }

func openPasswordForm() {
	dialog := js.Global().Get("document").Call("getElementById", "operator-password")
	dialog.Call("showModal")
}

func signOut() {
	form := js.Global().Get("document").Call("getElementById", "operator-signout-form")
	form.Call("requestSubmit")
}

func openSessionTimeout() { js.Global().Call("openKeymasterSessionTimeout") }

func redirectToSignIn() { js.Global().Get("location").Call("replace", "/signin") }

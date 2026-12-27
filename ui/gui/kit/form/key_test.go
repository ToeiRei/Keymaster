// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the private key field never shows the key and keeps a
// stored one until replaced.

package form

import (
	"crypto/ed25519"
	"encoding/pem"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) (private, line, fingerprint string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	public, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block)), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(public))),
		// as it is on screen: after its kind
		strings.TrimPrefix(ssh.FingerprintSHA256(public), "SHA256:")
}

// shown is the text on screen without its line breaks.
func shown(w *gg.Window) string {
	return strings.Join(strings.Fields(kittest.Texts(w)), "")
}

func TestAPrivateKeyIsNeverShown(t *testing.T) {
	private, _, fingerprint := newKey(t)
	secret := strings.Split(private, "\n")[1]
	value := ""
	w := kittest.Window(t, nil, New(NewPrivateKey("key", "Key", &value)).View)
	value = private[:len(private)/2]
	if read(w.TestRender(nil), secret) {
		t.Fatal("screen readers get half a key")
	}
	if kittest.Shown(w, "key_show") {
		t.Fatal("it can be unmasked")
	}
	value = private
	w.TestRender(nil)
	s := shown(w)
	if strings.Contains(s, secret) {
		t.Fatal("the key is shown")
	}
	if !strings.Contains(s, "ssh-ed25519") || !strings.Contains(s, fingerprint) {
		t.Fatalf("no type and fingerprint:\n%s", s)
	}
	kittest.Click(t, w, RemoveID("key"))
	if value != "" {
		t.Fatal("not removed")
	}
}

func TestAStoredKeyStaysUntilReplaced(t *testing.T) {
	_, line, fingerprint := newKey(t)
	value := ""
	f := New(NewPrivateKey("key", "Key", &value).Stored(StoredKey{Public: line, Serial: "7"}))
	w := kittest.Window(t, nil, f.View)
	if s := shown(w); !strings.Contains(s, fingerprint) || !strings.Contains(s, strings.ReplaceAll(i18n.T("gui.form.key_serial", "7"), " ", "")) {
		t.Fatalf("shows:\n%s", s)
	}
	if kittest.Shown(w, "key") {
		t.Fatal("a field without being asked for it")
	}
	kittest.Click(t, w, ReplaceID("key"))
	value = "no key"
	w.TestRender(nil)
	if f.Validate() {
		t.Fatal("takes what is no key")
	}
	kittest.Click(t, w, "key_keep")
	if value != "" || !f.Validate() || !strings.Contains(shown(w), fingerprint) {
		t.Fatal("the stored key is not back")
	}
}

// read tells whether a screen reader gets text.
func read(l *gg.Layout, text string) bool {
	if l.Shape != nil && l.Shape.TC != nil && l.Shape.A11YRole != gg.AccessRoleNone && strings.Contains(l.Shape.TC.Text, text) {
		return true
	}
	for i := range l.Children {
		if read(&l.Children[i], text) {
			return true
		}
	}
	return false
}

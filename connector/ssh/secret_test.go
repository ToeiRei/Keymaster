// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
)

func TestParseSecret_RoundTrip(t *testing.T) {
	c := &Connector{}

	// SecretFields is the blank template for a new account; ParseSecret is for
	// stored JSON only and rejects an empty string.
	if _, err := c.ParseSecret(""); err == nil {
		t.Fatal("expected ParseSecret to reject an empty raw secret")
	}

	fields := c.SecretFields()
	if len(fields) != 6 {
		t.Fatalf("expected 6 blank fields, got %d", len(fields))
	}
	for _, field := range fields[:2] {
		if field.Value != "" {
			t.Fatalf("expected blank field %q to have no value, got %q", field.Key, field.Value)
		}
	}
	if !fields[0].Multiline || fields[0].Masked {
		t.Fatal("expected the private key field to be multiline and unmasked")
	}
	if fields[1].Multiline || !fields[1].Masked {
		t.Fatal("expected the passphrase field to be single-line and masked")
	}
	if !fields[0].Sensitive || !fields[1].Sensitive || fields[2].Sensitive {
		t.Fatal("expected only the private key and passphrase to be sensitive")
	}
	if fields[2].Key != "omit_passphrase" || fields[2].Value != "false" {
		t.Fatalf("expected a blank secret to default to storing the passphrase, got %+v", fields[2])
	}
	if fields[3].Key != "key_line" || fields[3].Value != profileSFTP || len(fields[3].Choices) != len(hardeningProfiles) {
		t.Fatalf("expected a blank secret to default to the OpenSSH key line, with every profile offered, got %+v", fields[3])
	}
	if fields[4].Key != "sftp_server_path" || fields[4].Value != "" {
		t.Fatalf("expected no sftp-server path by default, got %+v", fields[4])
	}
	if fields[5].Key != "authorized_keys_path" || fields[5].Value != "" || fields[5].Sensitive {
		t.Fatalf("expected a blank non-sensitive authorized-keys path, got %+v", fields[5])
	}
	for _, field := range fields {
		if field.Key == "public_key" {
			t.Fatal("expected the derived public key to stay out of the editable fields")
		}
	}

	// An encrypted key, so the passphrase is one the secret is allowed to keep.
	privateKey, err := generateEncryptedTestPrivateKeyPEM("hunter2")
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}

	fromValues, err := c.ParseSecretFromValues(map[string]string{
		"private_key": privateKey,
		"passphrase":  "hunter2",
	})
	if err != nil {
		t.Fatalf("ParseSecretFromValues: %v", err)
	}
	raw, err := fromValues.Serialize()
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}

	parsed, err := c.ParseSecret(raw)
	if err != nil {
		t.Fatalf("ParseSecret(%q): %v", raw, err)
	}
	secret := parsed.(*secret)
	if secret.PrivateKey != privateKey {
		t.Fatalf("private key did not survive the round trip: %q", secret.PrivateKey)
	}
	if secret.Passphrase != "hunter2" {
		t.Fatalf("passphrase did not survive the round trip: %q", secret.Passphrase)
	}

	wantPublicKey, _, err := publicKeyFromPrivateKey(privateKey, "hunter2")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}
	if secret.PublicKey != wantPublicKey {
		t.Fatalf("public key did not survive the round trip: got %q, want %q", secret.PublicKey, wantPublicKey)
	}
}

func TestParseSecretFromValues_Validates(t *testing.T) {
	c := &Connector{}
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}
	encryptedKey, err := generateEncryptedTestPrivateKeyPEM("hunter2")
	if err != nil {
		t.Fatalf("generate encrypted test private key: %v", err)
	}

	for name, values := range map[string]map[string]string{
		"no values":              {},
		"blank private key":      {"private_key": "  \n"},
		"unparsable private key": {"private_key": "pem"},
		"missing passphrase":     {"private_key": encryptedKey},
		"wrong passphrase":       {"private_key": encryptedKey, "passphrase": "hunter3"},
		"unparsable omit option": {"private_key": privateKey, "omit_passphrase": "maybe"},
		// Nothing downstream reads a passphrase for a key that is not encrypted,
		// so storing one would persist material that is never used again.
		"needless passphrase": {"private_key": privateKey, "passphrase": "hunter2"},
	} {
		if _, err := c.ParseSecretFromValues(values); err == nil {
			t.Fatalf("expected ParseSecretFromValues to reject %s", name)
		}
	}
}

// TestParseSecret_Validates covers the structural checks the read path can
// afford, and, just as importantly, the two shapes it must keep accepting: a
// key whose passphrase was deliberately not stored, and a secret backfilled
// before the public key field was written.
func TestParseSecret_Validates(t *testing.T) {
	c := &Connector{}
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}
	encryptedKey, err := generateEncryptedTestPrivateKeyPEM("hunter2")
	if err != nil {
		t.Fatalf("generate encrypted test private key: %v", err)
	}
	encoded, err := json.Marshal(privateKey)
	if err != nil {
		t.Fatalf("marshal private key: %v", err)
	}

	for name, raw := range map[string]string{
		"empty":               "",
		"blank private key":   `{"private_key":"  \n"}`,
		"no private key":      `{"public_key":"ssh-rsa AAAA"}`,
		"garbage private key": `{"private_key":"pem"}`,
		"unparsable public key": `{"private_key":` + string(encoded) +
			`,"public_key":"not a key"}`,
	} {
		if _, err := c.ParseSecret(raw); err == nil {
			t.Errorf("expected ParseSecret to reject %s", name)
		}
	}

	encryptedPublicKey, _, err := publicKeyFromPrivateKey(encryptedKey, "hunter2")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}

	// An encrypted key with no passphrase is what omit_passphrase stores, and it
	// must not cost a key derivation to accept.
	encryptedEncoded, err := json.Marshal(&secret{encryptedKey, "", true, encryptedPublicKey, hardening{}, ""})
	if err != nil {
		t.Fatalf("marshal encrypted secret: %v", err)
	}
	if _, err := c.ParseSecret(string(encryptedEncoded)); err != nil {
		t.Fatalf("expected an encrypted key without a passphrase to parse: %v", err)
	}

	// The legacy backfill writes a private key and nothing else; such a row has
	// to stay listable, and fails later at deploy instead.
	if _, err := c.ParseSecret(`{"private_key":` + string(encoded) + `}`); err != nil {
		t.Fatalf("expected a secret without a public key to parse: %v", err)
	}

	// omit_passphrase steers the form and the derivation, not the stored pair, so
	// a row holding both is left exactly as it is.
	both := &secret{encryptedKey, "hunter2", true, encryptedPublicKey, hardening{}, ""}
	bothEncoded, err := json.Marshal(both)
	if err != nil {
		t.Fatalf("marshal secret: %v", err)
	}
	parsed, err := c.ParseSecret(string(bothEncoded))
	if err != nil {
		t.Fatalf("expected an omitted passphrase that is stored anyway to parse: %v", err)
	}
	if *parsed.(*secret) != *both {
		t.Fatalf("expected the stored pair to be left alone, got %+v", parsed)
	}
}

func TestParseSecretFromValues_DerivesPublicKeyFromEncryptedKey(t *testing.T) {
	c := &Connector{}
	encryptedKey, err := generateEncryptedTestPrivateKeyPEM("hunter2")
	if err != nil {
		t.Fatalf("generate encrypted test private key: %v", err)
	}
	wantPublicKey, _, err := publicKeyFromPrivateKey(encryptedKey, "hunter2")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}

	parsed, err := c.ParseSecretFromValues(map[string]string{
		"private_key": encryptedKey,
		"passphrase":  "hunter2",
	})
	if err != nil {
		t.Fatalf("ParseSecretFromValues: %v", err)
	}
	secret := parsed.(*secret)
	if secret.Passphrase != "hunter2" {
		t.Fatalf("expected the passphrase to be kept, got %q", secret.Passphrase)
	}
	if secret.PublicKey != wantPublicKey {
		t.Fatalf("unexpected public key: got %q, want %q", secret.PublicKey, wantPublicKey)
	}
}

func TestParseSecretFromValues_OmitsPassphraseButKeepsPublicKey(t *testing.T) {
	c := &Connector{}
	encryptedKey, err := generateEncryptedTestPrivateKeyPEM("hunter2")
	if err != nil {
		t.Fatalf("generate encrypted test private key: %v", err)
	}
	wantPublicKey, _, err := publicKeyFromPrivateKey(encryptedKey, "hunter2")
	if err != nil {
		t.Fatalf("publicKeyFromPrivateKey: %v", err)
	}

	parsed, err := c.ParseSecretFromValues(map[string]string{
		"private_key":     encryptedKey,
		"passphrase":      "hunter2",
		"omit_passphrase": "true",
	})
	if err != nil {
		t.Fatalf("ParseSecretFromValues: %v", err)
	}
	secret := parsed.(*secret)
	if secret.Passphrase != "" {
		t.Fatalf("expected the passphrase to be dropped, got %q", secret.Passphrase)
	}
	if secret.PublicKey != wantPublicKey {
		t.Fatalf("unexpected public key: got %q, want %q", secret.PublicKey, wantPublicKey)
	}

	raw, err := secret.Serialize()
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	if strings.Contains(raw, "hunter2") {
		t.Fatalf("expected the omitted passphrase to stay out of the serialized secret: %q", raw)
	}

	// The stored public key spares the deploy path from decrypting the key it can
	// no longer unlock.
	if publicKey, err := secret.publicKey(); err != nil || publicKey != wantPublicKey {
		t.Fatalf("expected the stored public key to be reused, got %q err=%v", publicKey, err)
	}

	// An edit form re-offers the choice the secret was stored with.
	fields := secret.Fields()
	if got := fields[2]; got.Key != "omit_passphrase" || got.Value != "true" {
		t.Fatalf("expected the omit option to stay on, got %+v", got)
	}
}

// TestSecretPublicKey_NeverDerives pins the reason the public key is stored at
// all: authorized_keys has to stay byte-stable, so the deploy path may only use
// the key that was written when the secret was saved. A secret without one is an
// error, never a re-derivation.
func TestSecretPublicKey_NeverDerives(t *testing.T) {
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatalf("generate test private key: %v", err)
	}

	if _, err := (&secret{PrivateKey: privateKey}).publicKey(); err == nil {
		t.Fatal("expected publicKey to refuse deriving from the private key")
	}

	got, err := (&secret{privateKey, "", false, "ssh-rsa AAAAstored", hardening{}, ""}).publicKey()
	if err != nil {
		t.Fatalf("publicKey: %v", err)
	}
	if got != "ssh-rsa AAAAstored" {
		t.Fatalf("expected the stored public key, got %q", got)
	}
}

func TestSecret_Redacts(t *testing.T) {
	secret := &secret{"-----BEGIN RSA PRIVATE KEY-----\nsupersecret\n", "hunter2", false, "ssh-rsa AAAApublic", hardening{}, ""}

	for _, formatted := range []string{
		secret.String(),
		fmt.Sprintf("%v", secret),
		fmt.Sprintf("%#v", secret),
		fmt.Sprintf("%s", secret),
	} {
		if strings.Contains(formatted, "supersecret") || strings.Contains(formatted, "hunter2") {
			t.Fatalf("secret leaked through formatting: %q", formatted)
		}
	}
}

func TestSecret_PassphraseBytesNilWhenUnset(t *testing.T) {
	if got := (&secret{PrivateKey: "pem"}).passphraseBytes(); got != nil {
		t.Fatalf("expected nil passphrase bytes when unset, got %v", got)
	}
	if got := (&secret{"pem", "hunter2", false, "", hardening{}, ""}).passphraseBytes(); string(got) != "hunter2" {
		t.Fatalf("unexpected passphrase bytes: %q", got)
	}
}

func TestSecretOf_RejectsForeignSecret(t *testing.T) {
	if _, err := secretOf(connector.DeployData{Secret: foreignSecret{}}); err == nil {
		t.Fatal("expected secretOf to reject a secret from another connector")
	}
}

type foreignSecret struct{}

func (foreignSecret) Serialize() (string, error)      { return "", nil }
func (foreignSecret) Fields() []connector.SecretField { return nil }
func (foreignSecret) String() string                  { return "[SECRET]" }

func TestSameKeyIgnoresHowTheKeyIsStored(t *testing.T) {
	stored := &secret{"PEM", "", false, "ssh-ed25519 AAAAone", hardening{}, ""}
	for _, test := range []struct {
		name  string
		other connector.Secret
		want  bool
	}{
		{"encrypted and restricted otherwise", &secret{"OTHER PEM", "hunter2", false, "ssh-ed25519 AAAAone comment", hardening{Profile: "plain"}, ""}, true},
		{"another key", &secret{"PEM", "", false, "ssh-ed25519 AAAAtwo", hardening{}, ""}, false},
		{"no public key, same private one", &secret{"PEM\n", "", false, "", hardening{}, ""}, true},
		{"no public key, another private one", &secret{"OTHER PEM", "", false, "", hardening{}, ""}, false},
		{"another connector", foreignSecret{}, false},
	} {
		if got := stored.SameKey(test.other); got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

func TestAuthorizedKeysPathSurvivesAccountStorage(t *testing.T) {
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	const longPath = "/var/services/homes/Ops Backup Account With Mixed Case/.ssh/authorized_keys"
	c := &Connector{}
	for _, tc := range []struct{ name, input, want string }{
		{"preserves case and internal spaces", longPath, longPath},
		{"trims pasted whitespace", " \t" + longPath + " \n", longPath},
		{"preserves explicit default", " .ssh/authorized_keys ", ".ssh/authorized_keys"},
		{"whitespace-only uses the default", " \t ", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := c.ParseSecretFromValues(map[string]string{
				"private_key": privateKey, "authorized_keys_path": tc.input,
			})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := parsed.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := c.ParseSecret(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := loaded.(*secret).AuthorizedKeysPath; got != tc.want {
				t.Fatalf("stored path = %q, want %q", got, tc.want)
			}
		})
	}
}

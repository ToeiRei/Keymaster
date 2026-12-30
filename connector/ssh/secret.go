// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// secret holds the SSH identity used to reach a target.
type secret struct {
	PrivateKey     string `json:"private_key"`
	Passphrase     string `json:"passphrase,omitempty"`
	OmitPassphrase bool   `json:"omit_passphrase,omitempty"`
	PublicKey      string `json:"public_key"` // derived from the private key once, when the secret is parsed from user input
	// Hardening restricts the system key line; the zero value is the
	// OpenSSH line every secret had before the field existed.
	Hardening          hardening `json:"hardening,omitzero"`
	AuthorizedKeysPath string    `json:"authorized_keys_path,omitempty"`
}

// implements [connector.Secret]
var _ connector.Secret = (*secret)(nil)

// implements [fmt.Stringer] for redaction
var _ fmt.Stringer = (*secret)(nil)

// implements [fmt.Formatter] for redaction
var _ fmt.Formatter = (*secret)(nil)

func (s *secret) Serialize() (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", i18n.WrapError(err, "errors.connector.serialize_secret")
	}
	return string(raw), nil
}

func (s *secret) Fields() []connector.SecretField {
	return []connector.SecretField{
		{Key: "private_key", Label: i18n.Text("connector.ssh.secret.private_key"), Value: s.PrivateKey, Multiline: true, Masked: false, Sensitive: true, Public: s.PublicKey},
		{Key: "passphrase", Label: i18n.Text("connector.ssh.secret.passphrase"), Value: s.Passphrase, Multiline: false, Masked: true, Sensitive: true},
		{Key: "omit_passphrase", Label: i18n.Text("connector.ssh.secret.omit_passphrase"), Value: strconv.FormatBool(s.OmitPassphrase), Multiline: false, Masked: false},
		{Key: "key_line", Label: i18n.Text("connector.ssh.secret.key_line"), Value: s.Hardening.profile(), Choices: hardeningChoices()},
		{Key: "sftp_server_path", Label: i18n.Text("connector.ssh.secret.sftp_server_path"), Value: s.Hardening.SFTPServerPath},
		{Key: "authorized_keys_path", Label: i18n.Text("connector.ssh.secret.authorized_keys_path"), Value: s.AuthorizedKeysPath},
	}
}

// hardeningChoices offers the profiles, strongest first, with what each allows.
func hardeningChoices() []connector.SecretChoice {
	choices := make([]connector.SecretChoice, len(hardeningProfiles))
	for i, profile := range hardeningProfiles {
		choices[i] = connector.SecretChoice{profile, i18n.Text("connector.ssh.hardening." + strings.ReplaceAll(profile, "-", "_"))}
	}
	return choices
}

// *[secret] implements [connector.KeyTyped]
var _ connector.KeyTyped = (*secret)(nil)

// KeyType names the type of the system key by its public key.
func (s *secret) KeyType() string {
	algorithm, _, _ := strings.Cut(s.PublicKey, " ")
	if t, ok := keyTypeOf(algorithm); ok {
		return t.name
	}
	return cleanKeyType(algorithm)
}

// *[secret] implements [connector.KeyCompared]
var _ connector.KeyCompared = (*secret)(nil)

// SameKey implements [connector.KeyCompared]. The private key itself decides
// only if a public one is missing: it can be written in several ways.
func (s *secret) SameKey(other connector.Secret) bool {
	o, ok := other.(*secret)
	if !ok {
		return false
	}
	if s.PublicKey == "" || o.PublicKey == "" {
		return strings.TrimSpace(s.PrivateKey) == strings.TrimSpace(o.PrivateKey)
	}
	return keyOf(s.PublicKey) == keyOf(o.PublicKey)
}

// keyOf is publicKey without its comment.
func keyOf(publicKey string) string {
	fields := strings.Fields(publicKey)
	return strings.Join(fields[:min(2, len(fields))], " ")
}

func (s *secret) String() string { return "[SECRET]" }

func (s *secret) Format(f fmt.State, c rune) {
	if _, err := io.WriteString(f, "[SECRET]"); err != nil {
		_ = err // intentionally ignore write error when formatting secrets for logs
	}
}

// passphraseBytes returns nil rather than an empty slice for an unset
// passphrase, so the deployer keeps taking its no-passphrase branch.
func (s *secret) passphraseBytes() []byte {
	if s.Passphrase == "" {
		return nil
	}
	return []byte(s.Passphrase)
}

// signer parses the private key, with the passphrase if it is encrypted, for a
// login that must use this key and nothing else.
func (s *secret) signer() (ssh.Signer, error) {
	signer, err := ssh.ParsePrivateKey([]byte(s.PrivateKey))
	if _, ok := errors.AsType[*ssh.PassphraseMissingError](err); ok {
		if s.Passphrase == "" {
			return nil, i18n.NewError("errors.connector.passphrase_required")
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(s.PrivateKey), []byte(s.Passphrase))
	}
	if err != nil {
		return nil, i18n.WrapError(err, "errors.connector.parse_private_key")
	}
	return signer, nil
}

// publicKey returns the public key stored alongside the private one. It is
// never re-derived here: authorized_keys, and therefore the hash drift
// detection compares, has to stay byte-stable, so the key that was written
// when the secret was stored is the only one that may reach a target. A secret
// stored without one has to be saved again.
func (s *secret) publicKey() (string, error) {
	if s.PublicKey == "" {
		return "", i18n.NewError("errors.connector.missing_public_key")
	}
	return s.PublicKey, nil
}

// publicKeyFromPrivateKey parses the PEM-encoded private key, decrypting it with
// passphrase when it is encrypted, and returns its public key in
// authorized_keys wire format (without a trailing newline). It also reports
// whether the key was encrypted, so a caller can tell a passphrase that was
// needed from one that was beside the point.
func publicKeyFromPrivateKey(privateKey, passphrase string) (string, bool, error) {
	encrypted := false
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if _, ok := errors.AsType[*ssh.PassphraseMissingError](err); ok {
		encrypted = true
		if passphrase == "" {
			return "", encrypted, i18n.NewError("errors.connector.passphrase_required")
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(privateKey), []byte(passphrase))
	}
	if err != nil {
		return "", encrypted, i18n.WrapError(err, "errors.connector.parse_private_key")
	}
	// MarshalAuthorizedKey appends a single trailing newline; strip just that
	// so the key can be embedded on a line of its own.
	pubKey := ssh.MarshalAuthorizedKey(signer.PublicKey())
	return strings.TrimSuffix(string(pubKey), "\n"), encrypted, nil
}

// validate checks a secret as far as it can be checked cheaply: the private key
// has to be a key, and any public key stored beside it has to be one too.
// Whether the passphrase really opens the private key is settled once, in
// ParseSecretFromValues -- ParseSecret runs for every account of every listing,
// so it must not pay for a key derivation.
func (s *secret) validate() error {
	if strings.TrimSpace(s.PrivateKey) == "" {
		return i18n.NewError("errors.connector.missing_private_key")
	}
	// An encrypted key reports itself before any key derivation runs, so a
	// structural check stays affordable even on the read path.
	if _, err := ssh.ParseRawPrivateKey([]byte(s.PrivateKey)); err != nil {
		if _, encrypted := errors.AsType[*ssh.PassphraseMissingError](err); !encrypted {
			return i18n.WrapError(err, "errors.connector.parse_private_key")
		}
	}
	if s.PublicKey != "" {
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s.PublicKey)); err != nil {
			return i18n.WrapError(err, "errors.connector.parse_public_key")
		}
	}
	if err := validateKeyPath(s.AuthorizedKeysPath); err != nil {
		return err
	}
	return s.Hardening.validate()
}

func (c *Connector) SecretFields() []connector.SecretField {
	return (&secret{}).Fields()
}

func (c *Connector) ParseSecret(raw string) (connector.Secret, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, i18n.NewError("errors.connector.missing_secret")
	}
	parsed := &secret{}
	if err := json.Unmarshal([]byte(raw), parsed); err != nil {
		return nil, i18n.WrapError(err, "errors.connector.parse_secret")
	}
	if err := parsed.validate(); err != nil {
		return nil, err
	}
	return parsed, nil
}

// ParseSecretFromValues validates the submitted values, derives the public key
// from the private key, using the passphrase when the key is encrypted, and
// drops the passphrase again when the caller asked for it not to be stored.
// This is the only place the connector derives the public key; every later
// reader takes the stored one, so what reaches authorized_keys cannot drift.
func (c *Connector) ParseSecretFromValues(values map[string]string) (connector.Secret, error) {
	privateKey := values["private_key"]
	passphrase := values["passphrase"]

	omitPassphrase := false
	if raw := strings.TrimSpace(values["omit_passphrase"]); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, i18n.WrapError(err, "errors.connector.parse_secret")
		}
		omitPassphrase = parsed
	}

	if strings.TrimSpace(privateKey) == "" {
		return nil, i18n.NewError("errors.connector.missing_private_key")
	}

	publicKey, encrypted, err := publicKeyFromPrivateKey(privateKey, passphrase)
	if err != nil {
		return nil, err
	}
	// The deployer only ever reads the passphrase for an encrypted key, so
	// storing one here would persist material nothing goes on to use.
	if !encrypted && passphrase != "" {
		return nil, i18n.NewError("errors.connector.passphrase_unexpected")
	}

	if omitPassphrase {
		passphrase = ""
	}
	// A form keeps the path field when another profile is picked; it means
	// nothing there, so it is dropped rather than refused.
	keyLine := hardening{strings.TrimSpace(values["key_line"]), strings.TrimSpace(values["sftp_server_path"])}
	if keyLine.profile() == profileSFTP {
		keyLine.Profile = ""
	}
	if keyLine.profile() != profileSFTPServer {
		keyLine.SFTPServerPath = ""
	}
	parsed := &secret{PrivateKey: privateKey, Passphrase: passphrase, OmitPassphrase: omitPassphrase, PublicKey: publicKey, Hardening: keyLine, AuthorizedKeysPath: strings.TrimSpace(values["authorized_keys_path"])}
	if err := parsed.validate(); err != nil {
		return nil, err
	}
	return parsed, nil
}

// secretOf narrows the deploy data's secret to this connector's type.
func secretOf(deployData connector.DeployData) (*secret, error) {
	parsed, ok := deployData.Secret.(*secret)
	if !ok {
		return nil, i18n.NewError("errors.connector.secret_type", fmt.Sprintf("%T", deployData.Secret))
	}
	return parsed, nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file provides the form field that takes a private key and only ever
// shows its type and fingerprint.

package form

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// PrivateKey takes a private key and never shows it: what is typed or pasted
// is masked, without a way to unmask it. Once it is a key, only its type and
// fingerprint are shown, as those of a stored one.
type PrivateKey struct {
	id, label string
	value     *string
	stored    *StoredKey
	required  bool
	// replacing shows the empty field in place of the stored key
	replacing bool
	msg       string

	// what is known of the value, read once per value
	read  string
	known StoredKey
	ok    bool
}

// StoredKey is what may be shown of a private key.
type StoredKey struct {
	// Public is its public half as an authorized_keys line, if known.
	Public string
	// Serial is its serial number as in the header of authorized_keys, "" for a
	// key that has none yet.
	Serial string
}

// [PrivateKey] implements [Field]
var _ Field = (*PrivateKey)(nil)

// NewPrivateKey is a field for the private key value.
func NewPrivateKey(id, label string, value *string) *PrivateKey {
	return &PrivateKey{id: id, label: label, value: value}
}

// Required refuses an empty value.
func (k *PrivateKey) Required() *PrivateKey { k.required = true; return k }

// Stored shows the key that stays while the value is empty.
func (k *PrivateKey) Stored(key StoredKey) *PrivateKey { k.stored = &key; return k }

// ID is that of the field.
func (k *PrivateKey) ID() string { return k.id }

// ReplaceID is the ID of the button of a [PrivateKey] that asks for another
// key, RemoveID that of the one that drops the entered key.
func ReplaceID(id string) string { return id + "_replace" }

// RemoveID is described at [ReplaceID].
func RemoveID(id string) string { return id + "_remove" }

// FingerprintID is the ID of the fingerprint a [PrivateKey] shows.
func FingerprintID(id string) string { return id + "_fingerprint" }

// parsed tells whether the value is a private key.
func (k *PrivateKey) parsed() bool {
	if k.read != *k.value {
		k.read = *k.value
		line, ok := sshkey.PublicHalf(strings.TrimSpace(k.read) + "\n")
		k.known, k.ok = StoredKey{Public: line}, ok
	}
	return k.read != "" && k.ok
}

func (k *PrivateKey) view(s *stage.Stage, width float32) gg.View {
	// deferred: only there is the path of the field known, for the focus
	return gg.ViewFunc(func(w *gg.Window) gg.View { return k.draw(stage.New(w), width) })
}

func (k *PrivateKey) draw(s *stage.Stage, width float32) gg.View {
	path := s.W.EffID(k.id)
	switch {
	case k.parsed():
		return s.Labelled(k.label, k.card(s, k.known, width, stage.Button{ID: RemoveID(k.id), Label: i18n.T("gui.form.key_remove"), Icon: stage.IconCross, Kind: stage.Link,
			Do: func(w *gg.Window) { *k.value, k.msg = "", "" }}), i18n.T("gui.form.key_new"), k.msg, width)
	case k.stored != nil && !k.replacing && *k.value == "":
		return s.Labelled(k.label, k.card(s, *k.stored, width, stage.Button{ID: ReplaceID(k.id), Label: i18n.T("gui.form.key_replace"), Icon: stage.IconReload, Kind: stage.Link,
			Do: func(w *gg.Window) { k.replacing = true; w.SetFocus(path) }}), "", k.msg, width)
	}
	field := s.Labelled(k.label, s.Input(stage.Input{ID: k.id, Value: *k.value, Placeholder: i18n.T("gui.form.key_paste"), Label: k.label, Width: width,
		Multiline: true, Hidden: true, Bad: k.msg != "",
		Change: func(_ *gg.Window, v string) { *k.value, k.msg = v, "" },
	}), i18n.T("gui.form.key_hint"), k.msg, width)
	if k.stored == nil {
		return field
	}
	return stage.Column(width, 6, field, s.Button(stage.Button{ID: k.id + "_keep", Label: i18n.T("gui.form.key_keep"), Icon: stage.IconLeft, Kind: stage.Link, FlushLeft: true,
		Do: func(*gg.Window) { *k.value, k.msg, k.replacing = "", "", false }}))
}

// card tells which key it is: its type and serial number, and the
// fingerprint below, to compare it.
func (k *PrivateKey) card(s *stage.Stage, key StoredKey, width float32, do stage.Button) gg.View {
	kind, data, _ := strings.Cut(key.Public, " ")
	data, _, _ = strings.Cut(data, " ")
	if kind == "" {
		kind = i18n.T("gui.form.key_unknown")
	}
	const pad = 14
	inner := width - 2*pad
	text := inner - 36 - 2*12 - s.ButtonWidth(do.Label)
	lines := []gg.View{s.Paragraph(kind, s.Colors.Text, stage.SizeText, true, text)}
	if key.Serial != "" {
		lines = append(lines, s.Text(i18n.T("gui.form.key_serial", key.Serial), s.Muted, stage.SizeSmall, false))
	}
	inset := func(v gg.View) gg.View {
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(12, pad), Content: []gg.View{v}}))
	}
	parts := []gg.View{inset(stage.Row(inner, 12, s.Tile(stage.IconKey, 36, s.Accent, s.Selected), stage.Column(text, 2, lines...), s.Button(do)))}
	if f := sshkey.Fingerprint(data); f != "" {
		parts = append(parts, s.Line(), inset(s.Fingerprint(stage.Fingerprint{ID: FingerprintID(k.id), Value: f, Label: i18n.T("gui.public_key.fingerprint"), Copy: i18n.T("gui.copy_fingerprint"), Copied: i18n.T("gui.flow.copied")}, inner)))
	}
	return s.Boxed(width, parts...)
}

func (k *PrivateKey) state() string { return *k.value }

func (k *PrivateKey) validate() string {
	k.msg = ""
	switch {
	case strings.TrimSpace(*k.value) == "":
		if k.required {
			k.msg = i18n.T("form.required")
		}
	case !k.parsed():
		k.msg = i18n.T("gui.form.key_bad")
	}
	return k.msg
}

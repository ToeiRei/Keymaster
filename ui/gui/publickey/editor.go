// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file provides the editors that create, duplicate and change public
// keys and shows key lines.

package publickey

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// data is what the editors edit.
type data struct {
	Line, Comment, Description string
	ExpiresAt                  time.Time
	Tags                       []string
}

func checkKey(line string) error {
	if _, _, _, _, err := sshkey.Parse(line); err != nil {
		return errors.New(i18n.T("public_key.parse_error"))
	}
	return nil
}

// warning is what sshkey warns about line, "" for nothing.
func warning(line string) string {
	_, _, _, w, _ := sshkey.Parse(line)
	switch {
	case errors.Is(w, sshkey.ErrCertificate):
		return i18n.T("public_key.warning.certificate")
	case errors.Is(w, sshkey.ErrWeakRSA):
		return i18n.T("public_key.warning.weak_rsa")
	case w != nil:
		return w.Error()
	}
	return ""
}

func (p *Page) shared(d *data) []form.Field {
	return []form.Field{
		form.NewText("publickey_description", i18n.T("public_key.form.description_label"), &d.Description).
			Placeholder(i18n.T("public_key.form.description_placeholder")),
		form.Expiry("publickey_expires", i18n.T("public_key.form.expires_at_label"), &d.ExpiresAt),
		form.NewChoices("publickey_tags", i18n.T("tags.form.label"), &d.Tags, p.knownTags).Colors(p.tags.Color).
			New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")),
	}
}

func (p *Page) createEditor() *crud.Editor { return p.newKey(&data{}) }

func (p *Page) duplicateEditor(r record) *crud.Editor {
	k := r.key
	return p.newKey(&data{k.Algorithm + " " + k.Data, k.Comment, k.Description, k.ExpiresAt, k.Tags})
}

func (p *Page) newKey(d *data) *crud.Editor {
	fields := append([]form.Field{
		form.NewText(KeyID, i18n.T("public_key.form.key_label"), &d.Line).Mono().
			Placeholder(i18n.T("public_key.form.key_placeholder")).Required().Check(checkKey),
		form.NewText("publickey_comment", i18n.T("public_key.form.comment_label"), &d.Comment).
			Placeholder(i18n.T("public_key.form.comment_from_key")),
	}, p.shared(d)...)
	return &crud.Editor{
		Title:     i18n.T("gui.public_key.add_key"),
		SaveLabel: i18n.T("gui.public_key.add_key"),
		Form:      form.New(fields...),
		Warn:      func() string { return warning(d.Line) },
		Save: func(ctx context.Context) error {
			algorithm, keyData, comment, _, err := sshkey.Parse(d.Line)
			if err != nil {
				return err
			}
			_, err = p.cl.AddPublicKey(ctx, client.NewPublicKey{Algorithm: algorithm, Data: keyData, Comment: cmp.Or(d.Comment, comment), Description: d.Description, ExpiresAt: d.ExpiresAt, Tags: d.Tags})
			return err
		},
	}
}

// hold reserves the key of r for its editor.
func (p *Page) hold(ctx context.Context, r record) (record, func(), error) {
	k, release, err := client.HoldPublicKey(ctx, p.cl, r.key.Id)
	r.key = k
	return r, release, err
}

func (p *Page) editEditor(r record) *crud.Editor {
	k := r.key
	d := &data{k.Algorithm + " " + k.Data, k.Comment, k.Description, k.ExpiresAt, k.Tags}
	fields := append([]form.Field{
		form.NewText(KeyID, i18n.T("public_key.form.key_label"), &d.Line).Mono().ReadOnly(),
		form.NewText("publickey_comment", i18n.T("public_key.form.comment_label"), &d.Comment).
			Placeholder(i18n.T("public_key.form.comment_placeholder")),
	}, p.shared(d)...)
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + subject([]record{r}),
		Form:  form.New(fields...),
		Save: func(ctx context.Context) error {
			_, err := p.cl.EditPublicKey(ctx, k.Id, d.Comment, d.Description, d.ExpiresAt, d.Tags)
			return err
		},
	}
}

// show lists the keys as authorized_keys lines, to read or copy.
func (p *Page) show(w *gg.Window, rs []record) {
	lines := make([]string, len(rs))
	for i, r := range rs {
		lines[i] = strings.TrimSpace(strings.Join([]string{r.key.Algorithm, r.key.Data, r.key.Comment}, " "))
	}
	text := strings.Join(lines, "\n\n")
	copied := false
	kit.Dialog(w, gg.DialogCfg{
		Title:   subject(rs),
		Width:   720,
		FocusID: CloseID,
		CustomView: func(w *gg.Window) gg.View {
			s, room := stage.New(w), kit.Room(w)
			content := []gg.View{s.Input(stage.Input{ID: "publickey_lines", Value: text, Label: i18n.T("public_key.btn_show"),
				Width: room, Height: min(360, max(96, float32(len(rs))*88)), Multiline: true, ReadOnly: true, Mono: true})}
			if copied {
				content = append(content, s.Text(i18n.T("public_key.copied"), s.Muted, stage.SizeSmall, false))
			}
			return kit.DialogBody(w, append(content, kit.Buttons(
				kit.Button(CopyID, i18n.T("public_key.btn_copy"), func(w *gg.Window) {
					w.SetClipboard(text)
					copied = true
				}, kit.Icon(stage.IconCopy)),
				kit.PrimaryButton(CloseID, i18n.T("popup.ok"), func(w *gg.Window) { w.DialogDismiss() }),
			))...)
		},
	}, kit.ClickAway)
}

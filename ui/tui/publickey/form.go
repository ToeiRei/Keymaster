// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// authorizedKey is a key as written in authorized_keys.
type authorizedKey struct {
	Algorithm, Data, Comment string
}

func parseKey(line string) (authorizedKey, error) {
	algorithm, data, comment, _, err := sshkey.Parse(line)
	if err != nil {
		return authorizedKey{}, errors.New(i18n.T("public_key.parse_error"))
	}
	return authorizedKey{algorithm, data, comment}, nil
}

// confirmKey asks before saving a key that sshkey warns about.
func confirmKey(d createData) fmt.Stringer {
	_, _, _, warning, _ := sshkey.Parse(d.Key.String())
	switch {
	case errors.Is(warning, sshkey.ErrCertificate):
		return i18n.Text("public_key.warning.certificate")
	case errors.Is(warning, sshkey.ErrWeakRSA):
		return i18n.Text("public_key.warning.weak_rsa")
	case warning != nil:
		return i18n.RawText(warning.Error())
	}
	return nil
}

func (k authorizedKey) String() string {
	return strings.TrimSpace(strings.Join([]string{k.Algorithm, k.Data, k.Comment}, " "))
}

type createData struct {
	Key         authorizedKey `form:"key"`
	Comment     string        `form:"comment"`
	Description string        `form:"description"`
	ExpiresAt   time.Time     `form:"expires_at"`
	Tags        []string      `form:"tags"`
}

type updateData struct {
	Key         string    `form:"key"` // read-only
	Comment     string    `form:"comment"`
	Description string    `form:"description"`
	ExpiresAt   time.Time `form:"expires_at"`
	Tags        []string  `form:"tags"`
}

// hold reserves the key of r for its editor.
func (k *store) hold(ctx context.Context, r record) (record, func(), error) {
	key, release, err := client.HoldPublicKey(ctx, k.cl, r.key.Id)
	r.key = key
	return r, release, err
}

func toUpdate(r record) updateData {
	k := r.key
	return updateData{authorizedKey{k.Algorithm, k.Data, ""}.String(), k.Comment, k.Description, k.ExpiresAt, k.Tags}
}

// duplicate starts a new key from r; the comment stays a field of its own.
func duplicate(r record) createData {
	k := r.key
	return createData{authorizedKey{k.Algorithm, k.Data, ""}, k.Comment, k.Description, k.ExpiresAt, k.Tags}
}

func (k *store) createRows() []form.Part {
	key := form.NewParsed("key", i18n.Text("public_key.form.key_label"), parseKey, authorizedKey.String).
		Placeholder(i18n.Text("public_key.form.key_placeholder")).
		Required()
	comment := form.NewText("comment", i18n.Text("public_key.form.comment_label")).
		Placeholder(i18n.Text("public_key.form.comment_from_key"))
	return append([]form.Part{key, comment}, k.sharedRows()...)
}

func (k *store) updateRows() []form.Part {
	key := form.NewText("key", i18n.Text("public_key.form.key_label")).Disable(true)
	comment := form.NewText("comment", i18n.Text("public_key.form.comment_label")).
		Placeholder(i18n.Text("public_key.form.comment_placeholder"))
	return append([]form.Part{key, comment}, k.sharedRows()...)
}

func (k *store) sharedRows() []form.Part {
	return []form.Part{
		form.NewText("description", i18n.Text("public_key.form.description_label")).
			Placeholder(i18n.Text("public_key.form.description_placeholder")),
		form.NewDateTime("expires_at", i18n.Text("public_key.form.expires_at_label")),
		tags.Field("tags", &k.meta),
	}
}

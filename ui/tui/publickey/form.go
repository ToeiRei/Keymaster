// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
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

type accountChip = links.Chip[client.AccountId]

type createData struct {
	Key         authorizedKey `form:"key"`
	Comment     string        `form:"comment"`
	Description string        `form:"description"`
	IsGlobal    bool          `form:"is_global"`
	ExpiresAt   time.Time     `form:"expires_at"`
	Tags        []string      `form:"tags"`
	Accounts    []accountChip `form:"accounts"`
}

type updateData struct {
	Comment     string        `form:"comment"`
	Description string        `form:"description"`
	IsGlobal    bool          `form:"is_global"`
	ExpiresAt   time.Time     `form:"expires_at"`
	Tags        []string      `form:"tags"`
	Accounts    []accountChip `form:"accounts"`
}

func toUpdate(r record) updateData {
	k := r.key
	return updateData{k.Comment, k.Description, k.AllAccounts, k.ExpiresAt, k.Tags, r.links}
}

// duplicate starts a new key from r; the comment stays a field of its own.
func duplicate(r record) createData {
	k := r.key
	return createData{authorizedKey{k.Algorithm, k.Data, ""}, k.Comment, k.Description, k.AllAccounts, k.ExpiresAt, k.Tags, r.links}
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
	comment := form.NewText("comment", i18n.Text("public_key.form.comment_label")).
		Placeholder(i18n.Text("public_key.form.comment_placeholder"))
	return append([]form.Part{comment}, k.sharedRows()...)
}

func (k *store) sharedRows() []form.Part {
	return []form.Part{
		form.NewText("description", i18n.Text("public_key.form.description_label")).
			Placeholder(i18n.Text("public_key.form.description_placeholder")),
		form.NewCheckbox("is_global", i18n.Text("public_key.form.global_label")),
		form.NewDateTime("expires_at", i18n.Text("public_key.form.expires_at_label")),
		tags.Field("tags", &k.meta),
		links.NewField("accounts", i18n.Text("public_key.form.accounts_label"),
			links.Texts{i18n.Text("account.entity_singular"), i18n.Text("account.entity_plural")}, k.accountChips),
	}
}

// accountChips are all accounts a key can be linked to.
func (k *store) accountChips() []accountChip {
	accounts := k.knownAccounts()
	chips := make([]accountChip, len(accounts))
	for i, a := range accounts {
		chips[i] = accountChip{a.Id, a.String(), time.Time{}}
	}
	return chips
}

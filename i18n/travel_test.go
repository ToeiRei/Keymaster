// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package i18n_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
)

// again makes a text from its parts alone, as the far end of a wire does.
func again(t *testing.T, s fmt.Stringer) fmt.Stringer {
	t.Helper()
	switch s := s.(type) {
	case i18n.Joined:
		parts := s.Parts()
		for i, p := range parts {
			parts[i] = again(t, p)
		}
		return i18n.Join(s.Separator(), parts...)
	case i18n.Localized:
		return i18n.Text(s.MessageID(), s.Args()...)
	case i18n.RawText:
		return s
	}
	t.Fatalf("%T cannot travel", s)
	return nil
}

func TestTextsCanBeMadeAgainFromTheirParts(t *testing.T) {
	t.Cleanup(func() { i18n.SetLang("en") })
	texts := []fmt.Stringer{
		i18n.Text("all"),
		i18n.Text("dashboard.need_deploy", 7),
		i18n.RawText("web"),
		i18n.Join(", ", i18n.Text("all"), i18n.Join("-", i18n.RawText("a"), i18n.Text("dashboard.need_deploy", 2))),
		i18n.NewError("errors.client.account_not_found", 3),
		i18n.WrapError(errors.New("boom"), "errors.connector.serialize_secret"),
	}
	for _, text := range texts {
		made := again(t, text)
		for _, lang := range []string{"en", "de"} {
			i18n.SetLang(lang)
			if made.String() != text.String() {
				t.Errorf("%s: made %q again, want %q", lang, made, text)
			}
		}
	}
}

func TestArgsAreACopy(t *testing.T) {
	err := i18n.NewError("errors.client.account_not_found", 3)
	err.Args()[0] = 4
	if err.Args()[0] != 3 {
		t.Fatal("changing the arguments changed the error")
	}
}

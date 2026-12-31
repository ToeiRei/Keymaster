// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package i18n_test

import (
	"sync"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestInitAndAvailableLocales(t *testing.T) {
	i18n.Init("en")
	if i18n.GetLang() != "en" {
		t.Fatalf("expected lang 'en', got %q", i18n.GetLang())
	}

	av := i18n.GetAvailableLocales()
	wantKeys := []string{"en", "de", "art-x-ang"}
	for _, k := range wantKeys {
		if _, ok := av[k]; !ok {
			t.Fatalf("expected available locale %q to be present", k)
		}
	}

	// special display name for art-x-ang
	if name, ok := av["art-x-ang"]; !ok || name != "Ænglisc (Olde English)" {
		t.Fatalf("unexpected display name for art-x-ang: %v", av["art-x-ang"])
	}
}

func TestT_BasicAndFormatting(t *testing.T) {
	i18n.Init("en")

	if got := i18n.T("all"); got != "All" {
		t.Fatalf("expected 'All', got %q", got)
	}

	// fmt-style formatting via non-map template args
	got := i18n.T("dashboard.need_deploy", 7)
	if got != "7 need a deploy" {
		t.Fatalf("unexpected formatted translation: %q", got)
	}

	// switch language to German
	i18n.SetLang("de")
	if i18n.GetLang() != "de" {
		t.Fatalf("expected lang 'de', got %q", i18n.GetLang())
	}
	if got := i18n.T("all"); got != "Alle" {
		t.Fatalf("expected German 'Alle', got %q", got)
	}
}

// Texts are made in the background while someone picks another language.
func TestTheLanguageChangesWhileTextsAreMade(t *testing.T) {
	defer i18n.SetLang(i18n.GetLang())
	var made sync.WaitGroup
	made.Go(func() {
		for range 200 {
			if i18n.T("menu.deploy") == "menu.deploy" {
				t.Error("no text")
			}
		}
	})
	for range 100 {
		i18n.SetLang("de")
		i18n.SetLang("en")
	}
	made.Wait()
}

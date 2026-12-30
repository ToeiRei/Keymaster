// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package i18n handles internationalization for Keymaster.
// It uses go-i18n to load and manage translation files, and provides
// a simple interface for the rest of the application to get translated strings.
package i18n

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/toeirei/keymaster/v2/locales"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"gopkg.in/yaml.v3"
)

var (
	bundle           *i18n.Bundle
	current          atomic.Pointer[active]
	availableLocales map[string]string
)

// active is the language in use, replaced as a whole: texts are made in the
// background while someone picks another one.
type active struct {
	lang      string
	localizer *i18n.Localizer
}

func init() {
	// initialize package with english as default to prevent panics when global state was not already initialized
	Init(language.English.String())
}

// Init initializes the i18n bundle, discovers available locales, and sets the default language.
func Init(defaultLang string) {
	bundle = i18n.NewBundle(language.English) // English is the fallback

	bundle.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)

	availableLocales = make(map[string]string)

	// Discover and load all locale files from the embedded filesystem.
	files, err := locales.LocaleFS.ReadDir(".")
	if err != nil {
		// This should not happen with a valid embed.
		panic(fmt.Sprintf("failed to read embedded locales directory: %v", err))
	}

	for _, file := range files {
		fileName := file.Name()
		if strings.HasPrefix(fileName, "active.") && (strings.HasSuffix(fileName, ".yaml")) {
			// Extract language code, e.g., "en" from "active.en.yaml"
			langCode := strings.TrimPrefix(fileName, "active.")
			langCode = strings.TrimSuffix(langCode, ".yaml")

			var displayName string
			// Special case for Old English, which has a custom display name.
			if langCode == "art-x-ang" {
				displayName = "Ænglisc (Olde English)"
			} else {
				// For all other languages, try to get the native display name.
				tag, err := language.Parse(langCode)
				if err == nil {
					displayName = display.Self.Name(tag)
				} else {
					displayName = langCode // Fallback to the code itself if parsing fails.
				}
			}
			availableLocales[langCode] = displayName

			// Load the file into the bundle
			_, err := bundle.LoadMessageFileFS(locales.LocaleFS, fileName)
			if err != nil {
				panic(fmt.Sprintf("failed to load locale file %s: %v", fileName, err))
			}
		}
	}

	SetLang(defaultLang)
}

// SetLang changes the current language for the application.
func SetLang(lang string) {
	// Using 'art-x-ang' treats it as a standalone language, so no special
	// fallback logic is needed. The library will just use the messages as-is.
	current.Store(&active{lang, i18n.NewLocalizer(bundle, lang)})
}

// GetLang returns the currently active language code.
func GetLang() string {
	return current.Load().lang
}

// GetAvailableLocales returns a map of language codes to their display names.
func GetAvailableLocales() map[string]string {
	return availableLocales
}

// Localized is a text or error that names its message, so it can be sent
// elsewhere and rendered there: [Text] and [NewError] make it again.
type Localized interface {
	MessageID() string
	// Args are the printf arguments. They can be of any type, texts, errors
	// and times among them.
	Args() []any
}

// Joined is a text made by [Join].
type Joined interface {
	Separator() string
	Parts() []fmt.Stringer
}

// RawText is a text that is the same in every language.
type RawText string

func (m RawText) String() string { return string(m) }

// Text is the message messageID, resolved in the current language each time it
// is rendered.
func Text(messageID string, args ...any) text {
	return text{messageID, args}
}

type text struct {
	messageID string
	args      []any
}

func (m text) String() string { return T(string(m.messageID), m.args...) }

// MessageID returns the i18n key backing this text, for tests and introspection.
func (m text) MessageID() string { return m.messageID }

// Args implements [Localized].
func (m text) Args() []any { return slices.Clone(m.args) }

// text implements [Localized].
var _ Localized = text{}

// Join returns a fmt.Stringer that joins parts' resolved strings with sep,
// evaluated at String() call time so it stays lazy under a language switch.
func Join(sep string, parts ...fmt.Stringer) fmt.Stringer {
	return joinedText{sep, parts}
}

type joinedText struct {
	sep   string
	parts []fmt.Stringer
}

// Separator implements [Joined].
func (j joinedText) Separator() string { return j.sep }

// Parts implements [Joined].
func (j joinedText) Parts() []fmt.Stringer { return slices.Clone(j.parts) }

// joinedText implements [Joined].
var _ Joined = joinedText{}

func (j joinedText) String() string {
	strs := make([]string, len(j.parts))
	for i, p := range j.parts {
		strs[i] = p.String()
	}
	return strings.Join(strs, j.sep)
}

// T is the main translation function. It retrieves a translated string by its ID.
// It supports pluralization and template variables.
func T(messageID string, templateData ...any) string {
	// Only use pluralization when a template data map provides a Count value.
	var data map[string]any
	var pluralCount any
	if len(templateData) > 0 {
		if m, ok := templateData[0].(map[string]any); ok {
			data = m
			if c, ok := m["Count"]; ok {
				pluralCount = c
			}
		}
	}

	msg, err := current.Load().localizer.Localize(&i18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: data,
		PluralCount:  pluralCount,
	})
	if err != nil {
		// Fallback for missing translations
		msg = messageID
	}

	// Support for legacy `printf` style formatting when args are provided and not a map.
	if len(templateData) > 0 {
		if _, isMap := templateData[0].(map[string]any); !isMap {
			return fmt.Sprintf(msg, templateData...)
		}
	}

	return msg
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"

	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Text is a single line text input.
type Text struct {
	textInput[Text, string]
}

// [Text] implements [Element]
var _ Element = (*Text)(nil)

// [Text] implements [Part]
var _ Part = (*Text)(nil)

// [Text] implements [Sizer]
var _ Sizer = (*Text)(nil)

// [Text] implements [kit.Keyed]
var _ kit.Keyed = (*Text)(nil)

// [Text] implements [kit.KeyEater]
var _ kit.KeyEater = (*Text)(nil)

// [Text] implements [kit.Handler]
var _ kit.Handler = (*Text)(nil)

// [Text] implements [kit.Focuser]
var _ kit.Focuser = (*Text)(nil)

// [Text] implements [kit.Disabler]
var _ kit.Disabler = (*Text)(nil)

func NewText(id string, label fmt.Stringer) *Text {
	t := &Text{}
	t.init(t, id, label)
	return t
}

func (t *Text) Value() any     { return t.input.Value() }
func (t *Text) SetValue(v any) { t.input.SetValue(toString(v)) }

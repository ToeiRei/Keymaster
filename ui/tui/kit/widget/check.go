// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

// Check is the state of a checkbox. CheckPartial is derived, e.g. for a
// group with some of its items checked.
type Check int

const (
	CheckOff Check = iota
	CheckOn
	CheckPartial
)

func CheckOf(on bool) Check {
	if on {
		return CheckOn
	}
	return CheckOff
}

// Box draws the checkbox, three columns wide.
func (c Check) Box() string {
	switch c {
	case CheckOn:
		return "[x]"
	case CheckPartial:
		return "[-]"
	}
	return "[ ]"
}

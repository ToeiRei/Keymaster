// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package links

import (
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// Chip is a link in a form: the record on the other side and when the link
// expires.
type Chip[ID comparable] struct {
	ID      ID
	Label   string
	Expires time.Time
}

// Active reports whether the link has not expired at now.
func (ch Chip[ID]) Active(now time.Time) bool { return !Expired(ch.Expires, now) }

// Expiries are the links of chips as the client sets them: the expiry per id.
func Expiries[ID comparable](chips []Chip[ID]) map[ID]time.Time {
	expiries := make(map[ID]time.Time, len(chips))
	for _, ch := range chips {
		expiries[ch.ID] = ch.Expires
	}
	return expiries
}

// Expired reports whether an expiry has passed at now, as the client decides
// it: the zero time never expires.
func Expired(expires, now time.Time) bool { return !expires.IsZero() && now.After(expires) }

// FormatTime shows a time in the local zone; the zero time is never.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}

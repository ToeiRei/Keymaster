// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"time"
)

// Now is the time scenario times are relative to: whole seconds in UTC, which
// every engine stores exactly.
var Now = time.Now().UTC().Truncate(time.Second)

// Never is the expiry of what never expires.
var Never time.Time

const (
	Hour = time.Hour
	Day  = 24 * time.Hour
)

// In is d after [Now]. Offsets below a minute would put scenarios next to the
// moment the client compares expiries with, so they are refused.
func In(d time.Duration) time.Time { return Now.Add(coarse(d)) }

// Ago is d before [Now], see [In].
func Ago(d time.Duration) time.Time { return Now.Add(-coarse(d)) }

func coarse(d time.Duration) time.Duration {
	if d < time.Minute || d%time.Second != 0 {
		panic(fmt.Sprintf("clienttest: %v is too close to now or not whole seconds", d))
	}
	return d
}

// formatTime renders a time like the audit log: RFC 3339, or never.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(time.RFC3339)
}

// untilText renders an expiry for messages.
func untilText(t time.Time) string {
	if t.IsZero() {
		return "forever"
	}
	return "until " + t.UTC().Format(time.RFC3339Nano)
}

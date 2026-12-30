// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package api

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// MaxCommentLength is the longest comment of a public key, in bytes. Some SSH
// servers ignore longer lines, and with them the key.
const MaxCommentLength = 1024

// ShortComment is comment, cut if it is too long to be stored.
func ShortComment(comment string) string {
	const dots = "..."
	if len(comment) <= MaxCommentLength {
		return comment
	}
	end := MaxCommentLength - len(dots)
	for end > 0 && !utf8.RuneStart(comment[end]) {
		end--
	}
	return comment[:end] + dots
}

// ImportCheck tells what keeping a key found on a host brings with it.
type ImportCheck struct {
	// Known keys are in the database already.
	Known bool
	// Weak keys are of an old type or too short.
	Weak bool
	// Spreads is set for a new key while a rule gives all keys: it gets into
	// Reaches other accounts by now, and into all the rule names later.
	Spreads bool
	Reaches int
}

// CheckImports checks the keys found on a host against what is in the
// database.
func CheckImports(found []PublicKey, data AccessData, accounts []Account, now time.Time) []ImportCheck {
	all := slices.DeleteFunc(slices.Clone(data.Rules), func(r Rule) bool { return !r.AllKeys() || Expired(r.ExpiresAt, now) })
	reached := 0
	for _, a := range accounts {
		if slices.ContainsFunc(all, func(r Rule) bool { return r.MatchesAccount(a.Id, a.Tags) }) {
			reached++
		}
	}
	checks := make([]ImportCheck, len(found))
	for i, f := range found {
		c := ImportCheck{Weak: sshkey.Weak(f.Algorithm, f.Data)}
		c.Known = slices.ContainsFunc(data.Keys, func(k PublicKey) bool { return k.Algorithm == f.Algorithm && k.Data == f.Data })
		if !c.Known && len(all) > 0 {
			c.Spreads, c.Reaches = true, reached
		}
		checks[i] = c
	}
	return checks
}

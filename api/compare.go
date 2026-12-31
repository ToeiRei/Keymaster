// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file defines how an account's host differs from Keymaster and works
// out what a deploy would change there.

package api

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/toeirei/keymaster/v2/i18n"
)

// Difference is what sets an account's host apart from Keymaster, and so what
// a deploy would change there; see Service.CompareAccounts. It is plain data:
// a frontend shows it without knowing hosts, files or connectors.
type Difference struct {
	Account AccountId
	// InSync is set if a deploy would change nothing.
	InSync bool
	// Detailed is unset if the connector can only tell whether the host
	// matches; Keys and Lines are empty then.
	Detailed bool
	// Keys are the keys of either side, by comment.
	Keys []KeyDifference
	// Lines are the host's file with the changes a deploy would make.
	Lines []LineDifference
}

// Changed are the keys a deploy would add, remove or change.
func (d Difference) Changed() []KeyDifference {
	return slices.DeleteFunc(slices.Clone(d.Keys), func(k KeyDifference) bool { return k.Change == Unchanged })
}

// OutOfSync reports whether err says that a host does not match, as an
// account's progress does after a verify or compare that did read it.
func OutOfSync(err error) bool {
	var l *i18n.LocalizedError
	return errors.As(err, &l) && l.MessageID() == "errors.client.out_of_sync"
}

// Change is what a deploy does to a key or a line of a host.
type Change int

// The changes, from the host's point of view.
const (
	Unchanged Change = iota
	// Added is on Keymaster's side only.
	Added
	// Removed is on the host only.
	Removed
	// Changed is on both sides, but not alike. Lines are never Changed.
	Changed
)

// ChangeReason is why a key differs.
type ChangeReason int

const (
	// ReasonNone is for unchanged keys.
	ReasonNone ChangeReason = iota
	// ReasonRule: the rules in Via give an added key.
	ReasonRule
	// ReasonNoRule: no rule gives a removed key.
	ReasonNoRule
	// ReasonExpired: a removed key, or every rule giving it, has expired.
	ReasonExpired
	// ReasonUnknown: Keymaster does not have a removed key.
	ReasonUnknown
	// ReasonExpiry: a changed key stops working at another time.
	ReasonExpiry
	// ReasonText: a changed key has another comment or other options. With
	// other options, it may stop working at another time as well.
	ReasonText
	// ReasonSystem: the key is Keymaster's own.
	ReasonSystem
	// ReasonMarked: a removed key is marked as Keymaster's, but is neither its
	// current one nor known: a leftover, or someone else's in disguise.
	ReasonMarked
)

// KeyDifference is a key of an account's host, of Keymaster, or of both.
type KeyDifference struct {
	Change Change
	Reason ChangeReason
	// PublicKey is the key in Keymaster, 0 if it has none such.
	PublicKey PublicKeyId
	Algorithm string
	Data      string
	// Comment is Keymaster's, or the host's if only that has the key.
	Comment string
	// HostComment and HostOptions are what the host has beside the key.
	HostComment, HostOptions string
	// System is set for the keys Keymaster logs in with.
	System bool
	// HostExpiresAt and ExpiresAt are when the host stops accepting the key
	// now and after a deploy; zero never. Only the side that has the key
	// counts.
	HostExpiresAt, ExpiresAt time.Time
	// Via are the rules an added, changed or unchanged key comes through.
	Via []AccessSource
}

// LineDifference is a line of a host's file; Change is not Changed.
type LineDifference struct {
	Change Change
	Text   string
}

// Comparison is what a connector read from a host and what a deploy would
// write; the texts are not sanitized yet.
type Comparison struct {
	// InSync is set if a deploy would change nothing.
	InSync bool
	// Held and Wanted are the keys now and after a deploy, in file order.
	Held, Wanted []HostKey
	// HeldFile and WantedFile are the files they come from.
	HeldFile, WantedFile string
}

// HostKey is a key a host lets in.
type HostKey struct {
	Algorithm string
	Data      string
	Comment   string
	// Options restrict the key, without its expiry.
	Options string
	// ExpiresAt is when the host stops accepting it; zero never.
	ExpiresAt time.Time
	// System is set for the key Keymaster logs in with.
	System bool
	// Marked is set for any other key in a line as only Keymaster writes them.
	// Anyone who can write to the host can imitate that.
	Marked bool
}

// CompareData is what [Compare] needs besides the comparison: the access the
// account has now, what it would have if nothing expired, and all keys; Now
// is when the host was read.
type CompareData struct {
	Now     time.Time
	Access  []Access
	Expired []Access
	Keys    []PublicKey
}

// Compare works out the difference of account from what its connector read.
// Texts from the host lose characters that are not printable.
func Compare(account AccountId, c Comparison, data CompareData) Difference {
	type id struct{ algorithm, data string }
	idOf := func(k HostKey) id { return id{k.Algorithm, k.Data} }

	known := make(map[id][]PublicKey, len(data.Keys))
	for _, k := range data.Keys {
		known[id{k.Algorithm, k.Data}] = append(known[id{k.Algorithm, k.Data}], k)
	}
	access := make(map[PublicKeyId]Access, len(data.Access))
	for _, a := range data.Access {
		access[a.PublicKey.Id] = a
	}
	c.Held = withoutOver(c.Held, data.Now)
	held, want := map[id][]HostKey{}, map[id][]HostKey{}
	for _, k := range c.Held {
		held[idOf(k)] = append(held[idOf(k)], k)
	}
	for _, k := range c.Wanted {
		// what Keymaster itself writes is no disguise
		k.System, k.Marked = k.System || k.Marked, false
		want[idOf(k)] = append(want[idOf(k)], k)
	}
	// Keymaster may have a key more than once, with other comments
	storedAs := func(k HostKey) (best PublicKeyId) {
		most := -1
		for _, p := range known[idOf(k)] {
			fits := 0
			if _, ok := access[p.Id]; ok {
				fits += 2
			}
			if p.Comment == k.Comment {
				fits++
			}
			if fits > most {
				best, most = p.Id, fits
			}
		}
		return best
	}

	d := Difference{Account: account, InSync: c.InSync, Detailed: true, Lines: compareLines(c.HeldFile, c.WantedFile)}
	entry := func(k HostKey) KeyDifference {
		return KeyDifference{PublicKey: storedAs(k), Algorithm: printable(k.Algorithm), Data: k.Data, Comment: printable(k.Comment), System: k.System}
	}
	wanted := map[id]bool{}
	for _, k := range c.Wanted {
		if wanted[idOf(k)] {
			continue
		}
		wanted[idOf(k)] = true
		k = want[idOf(k)][0]
		// a key may be there twice, on either side; a line that has no like on
		// the other one is the news
		on := held[idOf(k)]
		h, odd := oddLine(on, want[idOf(k)])
		if news, ok := oddLine(want[idOf(k)], on); ok {
			k = news
		} else if !odd && len(on) > 0 {
			h = on[slices.IndexFunc(on, func(o HostKey) bool { return alike(o, k) })]
		}
		e := entry(k)
		e.ExpiresAt, e.Via = k.ExpiresAt, access[e.PublicKey].Via
		if len(on) == 0 {
			e.Change, e.Reason = Added, ReasonRule
		} else {
			e.HostExpiresAt, e.HostComment, e.HostOptions = h.ExpiresAt, printable(h.Comment), printable(h.Options)
			switch {
			case h.Options != k.Options:
				// matters more than an end, which shows in the times
				e.Change, e.Reason = Changed, ReasonText
			case !h.ExpiresAt.Equal(k.ExpiresAt):
				e.Change, e.Reason = Changed, ReasonExpiry
			case h.Comment != k.Comment:
				e.Change, e.Reason = Changed, ReasonText
			}
		}
		if e.System && e.Change != Unchanged {
			e.Reason = ReasonSystem
		}
		d.Keys = append(d.Keys, e)
	}
	gone := map[id]bool{}
	for _, k := range c.Held {
		if wanted[idOf(k)] || gone[idOf(k)] {
			continue
		}
		gone[idOf(k)] = true
		// one that is there twice works as long as the line that lasts longest
		lines := held[idOf(k)]
		k = slices.MaxFunc(lines, func(a, b HostKey) int { return compareEnds(a.ExpiresAt, b.ExpiresAt) })
		marked := !slices.ContainsFunc(lines, func(l HostKey) bool { return !l.Marked })
		e := entry(k)
		e.Change, e.HostExpiresAt, e.HostComment, e.HostOptions = Removed, k.ExpiresAt, e.Comment, printable(k.Options)
		expired := slices.ContainsFunc(data.Expired, func(a Access) bool { return a.PublicKey.Id == e.PublicKey })
		switch {
		case e.System:
			e.Reason = ReasonSystem
		case e.PublicKey == 0 && marked:
			e.Reason = ReasonMarked
		case e.PublicKey == 0:
			e.Reason = ReasonUnknown
		case expired:
			e.Reason = ReasonExpired
		default:
			e.Reason = ReasonNoRule
		}
		d.Keys = append(d.Keys, e)
	}
	slices.SortStableFunc(d.Keys, func(a, b KeyDifference) int {
		return strings.Compare(strings.ToLower(a.Comment), strings.ToLower(b.Comment))
	})
	return d
}

// withoutOver leaves out the lines that are over at now if the key has another
// one that is not: they change nothing about who gets in, or until when.
func withoutOver(lines []HostKey, now time.Time) []HostKey {
	return slices.DeleteFunc(slices.Clone(lines), func(l HostKey) bool {
		return Expired(l.ExpiresAt, now) && slices.ContainsFunc(lines, func(o HostKey) bool {
			return o.Algorithm == l.Algorithm && o.Data == l.Data && !Expired(o.ExpiresAt, now)
		})
	})
}

// compareEnds orders ends by time; zero, which is never, comes last.
func compareEnds(a, b time.Time) int {
	switch {
	case a.IsZero() && b.IsZero():
		return 0
	case a.IsZero():
		return 1
	case b.IsZero():
		return -1
	}
	return a.Compare(b)
}

// alike tells whether two lines for the same key say the same.
func alike(a, b HostKey) bool {
	return a.ExpiresAt.Equal(b.ExpiresAt) && a.Comment == b.Comment && a.Options == b.Options
}

// oddLine is the first of lines that none of others is like, if there is one,
// else the first of all.
func oddLine(lines, others []HostKey) (line HostKey, odd bool) {
	for _, l := range lines {
		if !slices.ContainsFunc(others, func(o HostKey) bool { return alike(l, o) }) {
			return l, true
		}
	}
	if len(lines) > 0 {
		line = lines[0]
	}
	return line, false
}

// compareLines turns the lines of old into those of new with as few changes
// as possible. Line endings and trailing blanks do not count, as they do not
// for a connector.
func compareLines(old, new string) []LineDifference {
	a, b := fileLines(old), fileLines(new)
	var out []LineDifference
	add := func(c Change, lines ...string) {
		for _, l := range lines {
			out = append(out, LineDifference{c, printable(l)})
		}
	}
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	add(Unchanged, a[:start]...)
	tail := a[len(a)-end:]
	a, b = a[start:len(a)-end], b[start:len(b)-end]
	if len(a)*len(b) > maxLineTable {
		add(Removed, a...)
		add(Added, b...)
		add(Unchanged, tail...)
		return out
	}

	// common[i][j] is how many lines a[i:] and b[j:] can keep.
	common := make([][]int32, len(a)+1)
	for i := range common {
		common[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			add(Unchanged, a[i])
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && common[i+1][j] >= common[i][j+1]:
			add(Removed, a[i])
			i++
		default:
			add(Added, b[j])
			j++
		}
	}
	add(Unchanged, tail...)
	return out
}

// maxLineTable bounds the work on files that have little in common.
const maxLineTable = 4_000_000

func fileLines(content string) []string {
	content = strings.TrimRight(strings.ReplaceAll(content, "\r\n", "\n"), " \t\n")
	if content == "" {
		return nil
	}
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	return lines
}

// printable replaces what could disguise a text from a host, such as control
// characters and marks that turn the writing direction.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case !unicode.IsPrint(r):
			return unicode.ReplacementChar
		}
		return r
	}, s)
}

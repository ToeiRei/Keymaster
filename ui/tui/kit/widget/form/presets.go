// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/toeirei/keymaster/v2/i18n"
)

// layoutTokens are the parts of a Go time layout a template supports, with
// the placeholder letter's translation id.
var layoutTokens = []layoutToken{
	{"2006", "form.ph_year"},
	{"01", "form.ph_month"},
	{"02", "form.ph_day"},
	{"15", "form.ph_hour"},
	{"04", "form.ph_minute"},
	{"05", "form.ph_second"},
}

type layoutToken struct{ token, hint string }

// layoutHint is the translated placeholder of a time layout, e.g. "hh:mm".
type layoutHint string

func (l layoutHint) String() string {
	var b strings.Builder
	walkLayout(string(l), func(token, hint string, lit rune) {
		if hint == "" {
			b.WriteRune(lit)
			return
		}
		b.WriteString(strings.Repeat(i18n.T(hint), len(token)))
	})
	return b.String()
}

// walkLayout calls fn for each supported token (with its hint id) and each
// literal of a Go time layout.
func walkLayout(layout string, fn func(token, hint string, lit rune)) {
	for layout != "" {
		i := slices.IndexFunc(layoutTokens, func(t layoutToken) bool { return strings.HasPrefix(layout, t.token) })
		if i < 0 {
			r, size := utf8.DecodeRuneInString(layout)
			fn("", "", r)
			layout = layout[size:]
			continue
		}
		t := layoutTokens[i]
		fn(t.token, t.hint, 0)
		layout = layout[len(t.token):]
	}
}

func layoutPattern(layout string) (pattern string, hasDate bool) {
	var b strings.Builder
	walkLayout(layout, func(token, hint string, lit rune) {
		switch {
		case hint != "":
			b.WriteString(strings.Repeat("d", len(token)))
			hasDate = hasDate || token == "2006" || token == "01" || token == "02"
		case strings.ContainsRune(`dax*h\`, lit):
			b.WriteRune('\\')
			b.WriteRune(lit)
		default:
			b.WriteRune(lit)
		}
	})
	return b.String(), hasDate
}

// NewTimeLayout is a template for a Go time layout built from 2006, 01, 02,
// 15, 04 and 05 and literals, e.g. "02.01.2006". Layouts with a date are
// read and shown in local time; time-only layouts keep the wall clock as
// is, on year 0, so 00:00 is not the zero time. The zero time is empty.
// Parts may be typed short ("9:5" is 09:05, see [Template.Pad]).
func NewTimeLayout(id string, label fmt.Stringer, layout string) *Template[time.Time] {
	pattern, hasDate := layoutPattern(layout)
	loc := time.UTC
	if hasDate {
		loc = time.Local
	}
	return NewTemplate(id, label, pattern,
		func(s string) (time.Time, error) { return time.ParseInLocation(layout, s, loc) },
		func(v time.Time) string {
			if hasDate {
				v = v.In(loc)
			}
			return v.Format(layout)
		}).Placeholder(layoutHint(layout)).Pad()
}

// NewTime is a time of day, hh:mm.
func NewTime(id string, label fmt.Stringer) *Template[time.Time] {
	return NewTimeLayout(id, label, "15:04")
}

// NewTimeSeconds is a time of day with seconds, hh:mm:ss.
func NewTimeSeconds(id string, label fmt.Stringer) *Template[time.Time] {
	return NewTimeLayout(id, label, "15:04:05")
}

// NewDate is a date, yyyy-mm-dd.
func NewDate(id string, label fmt.Stringer) *Template[time.Time] {
	return NewTimeLayout(id, label, "2006-01-02")
}

// NewDateTime is a date with a time of day, yyyy-mm-dd hh:mm.
func NewDateTime(id string, label fmt.Stringer) *Template[time.Time] {
	return NewTimeLayout(id, label, "2006-01-02 15:04")
}

// NewDuration is hours and minutes, hh:mm, up to 99:59. A zero duration is
// empty.
func NewDuration(id string, label fmt.Stringer) *Template[time.Duration] {
	return NewTemplate(id, label, "dd:dd",
		func(s string) (time.Duration, error) {
			h, _ := strconv.Atoi(s[:2])
			m, _ := strconv.Atoi(s[3:])
			if m > 59 {
				return 0, ErrInvalid
			}
			return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute, nil
		},
		func(d time.Duration) string {
			return fmt.Sprintf("%02d:%02d", int(d.Hours()), int(d.Minutes())%60)
		}).Placeholder(layoutHint("15:04")).Pad()
}

// NewMAC is a MAC address, six hex pairs separated by colons, in lower case.
func NewMAC(id string, label fmt.Stringer) *Template[string] {
	return NewTemplate(id, label, "hh:hh:hh:hh:hh:hh",
		func(s string) (string, error) { return strings.ToLower(s), nil },
		func(s string) string { return s })
}

// NewIP is an IPv4 or IPv6 address as free text; NewIPv6 and NewIP are no
// templates because "::" stands for any number of parts.
func NewIP(id string, label fmt.Stringer) *Parsed[netip.Addr] {
	return newAddr(id, label, i18n.RawText("192.0.2.1 / 2001:db8::1"), func(netip.Addr) bool { return true }, isAddrRune)
}

// NewIPv4 is an IPv4 address as a padded template: "10.0.0.1" may be typed
// short, each part ends at its dot.
func NewIPv4(id string, label fmt.Stringer) *Template[netip.Addr] {
	return NewTemplate(id, label, "ddd.ddd.ddd.ddd",
		func(s string) (netip.Addr, error) {
			var b [4]byte
			for i, part := range strings.Split(s, ".") {
				n, err := strconv.Atoi(part)
				if err != nil || n > 255 {
					return netip.Addr{}, ErrInvalid
				}
				b[i] = byte(n)
			}
			return netip.AddrFrom4(b), nil
		},
		func(a netip.Addr) string {
			if a = a.Unmap(); !a.Is4() {
				return ""
			}
			b := a.As4()
			return fmt.Sprintf("%03d.%03d.%03d.%03d", b[0], b[1], b[2], b[3])
		}).PadBlank()
}

// NewIPv6 is an IPv6 address as free text.
func NewIPv6(id string, label fmt.Stringer) *Parsed[netip.Addr] {
	return newAddr(id, label, i18n.RawText("2001:db8::1"), netip.Addr.Is6, isAddrRune)
}

func isAddrRune(r rune) bool {
	return r == '.' || r == ':' || strings.ContainsRune(hexDigits, r)
}

func newAddr(id string, label, placeholder fmt.Stringer, kind func(netip.Addr) bool, allow func(rune) bool) *Parsed[netip.Addr] {
	return NewParsed(id, label, func(s string) (netip.Addr, error) {
		a, err := netip.ParseAddr(s)
		if err != nil || !kind(a) {
			return netip.Addr{}, ErrInvalid
		}
		return a, nil
	}, netip.Addr.String).Placeholder(placeholder).Allow(allow)
}

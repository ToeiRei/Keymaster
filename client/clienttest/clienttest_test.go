// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestSetDiffNamesWhatIsMissingAndUnexpected(t *testing.T) {
	if diff := setDiff([]string{"a", "b", "b"}, []string{"b", "a", "b"}); diff != "" {
		t.Fatalf("same multiset in another order: %q", diff)
	}
	diff := setDiff([]string{"a", "b", "b"}, []string{"b", "c"})
	for _, want := range []string{"missing:    a; b", "unexpected: c", "got:        b; c"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff lacks %q:\n%s", want, diff)
		}
	}
}

func TestSequenceDiffMarksEachLine(t *testing.T) {
	diff := sequenceDiff([]string{"a", "b"}, []string{"a", "c", "d"})
	want := "  = a\n  - b\n  + c\n  + d\n"
	if diff != want {
		t.Fatalf("got\n%s\nwant\n%s", diff, want)
	}
}

func TestTimesStayAwayFromNow(t *testing.T) {
	if In(Hour).Sub(Now) != Hour || Now.Sub(Ago(Day)) != Day || Now.Nanosecond() != 0 || Now.Location() != time.UTC {
		t.Fatal("scenario times are whole seconds in UTC relative to Now")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("offsets below a minute must be refused")
		}
	}()
	In(time.Second)
}

func TestErrorsMatchByIdentityMessageIdAndText(t *testing.T) {
	sentinel := errors.New("sentinel")
	err := fmt.Errorf("outer: %w", errors.Join(i18n.WrapError(sentinel, "errors.client.rotate_store"), errors.New("other")))
	for _, want := range []any{sentinel, "errors.client.rotate_store", Containing("other")} {
		if !errorMatches(err, want) {
			t.Errorf("%v is in the chain", want)
		}
	}
	for _, want := range []any{errors.New("sentinel"), "errors.client.rotate_cleanup_pending", Containing("missing")} {
		if errorMatches(err, want) {
			t.Errorf("%v is not in the chain", want)
		}
	}
	if chain := describeError(err); !strings.Contains(chain, "errors.client.rotate_store") {
		t.Errorf("the chain names message ids:\n%s", chain)
	}
}

func TestKeysAreStablePerAlias(t *testing.T) {
	alice := Key("alice")
	if alice.Data() != Key("alice").Tagged("ops").Data() || alice.Data() == Key("bob").Data() {
		t.Fatal("key material depends on the alias only")
	}
	if alias, ok := aliasOfData(alice.Data()); !ok || alias != "alice" {
		t.Fatalf("material maps back to its alias: %q", alias)
	}
	if line := alice.Line(); !strings.HasPrefix(line, "ssh-ed25519 AAAA") {
		t.Fatalf("an authorized_keys line: %q", line)
	}
}

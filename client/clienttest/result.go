// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
)

// Result is the outcome of an action tried with [Keymaster.Try]. One of its
// Should methods has to be called, or the test fails.
type Result struct {
	km      *Keymaster
	what    string
	err     error
	checked bool
}

func (km *Keymaster) result(what string, err error) *Result {
	r := &Result{km, what, err, false}
	km.checks.results = append(km.checks.results, r)
	return r
}

// ShouldSucceed checks the action succeeded.
func (r *Result) ShouldSucceed() {
	r.km.t.Helper()
	r.checked = true
	if r.err != nil {
		r.km.errorf("%s failed:\n%s", r.what, describeError(r.err))
	}
}

// ShouldFail checks the action failed, for whatever reason.
func (r *Result) ShouldFail() {
	r.km.t.Helper()
	r.checked = true
	if r.err == nil {
		r.km.errorf("%s succeeded, want it to fail", r.what)
	}
}

// ShouldFailWith checks the action failed with want somewhere in its error
// chain: an error compared with errors.Is, an i18n message id, or
// [Containing] text.
func (r *Result) ShouldFailWith(want any) {
	r.km.t.Helper()
	r.checked = true
	if r.err == nil {
		r.km.errorf("%s succeeded, want it to fail with %v", r.what, want)
		return
	}
	if !errorMatches(r.err, want) {
		r.km.errorf("%s failed with the wrong error, want %v:\n%s", r.what, want, describeError(r.err))
	}
}

// Err is the action's error, counting as checked.
func (r *Result) Err() error {
	r.checked = true
	return r.err
}

// Containing matches an error whose text contains it.
type Containing string

// errorMatches reports whether want is in err's chain, see
// [Result.ShouldFailWith].
func errorMatches(err error, want any) bool {
	switch w := want.(type) {
	case error:
		return errors.Is(err, w)
	case Containing:
		return strings.Contains(err.Error(), string(w))
	case string:
		found := false
		walkErrors(err, func(e error) {
			if withId, ok := e.(interface{ MessageID() string }); ok && withId.MessageID() == w {
				found = true
			}
		})
		return found
	}
	panic(fmt.Sprintf("clienttest: cannot match an error with %T", want))
}

func walkErrors(err error, fn func(error)) {
	if err == nil {
		return
	}
	fn(err)
	switch unwrapped := err.(type) {
	case interface{ Unwrap() error }:
		walkErrors(unwrapped.Unwrap(), fn)
	case interface{ Unwrap() []error }:
		for _, e := range unwrapped.Unwrap() {
			walkErrors(e, fn)
		}
	}
}

// describeError renders err and its chain, with message ids.
func describeError(err error) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  %v\n", err)
	depth := map[error]int{}
	walkErrors(err, func(e error) {
		d := depth[e]
		label := reflect.TypeOf(e).String()
		if withId, ok := e.(interface{ MessageID() string }); ok {
			label += " " + withId.MessageID()
		}
		fmt.Fprintf(&b, "  %s- %s\n", strings.Repeat("  ", d), label)
		switch unwrapped := e.(type) {
		case interface{ Unwrap() error }:
			if inner := unwrapped.Unwrap(); inner != nil {
				depth[inner] = d + 1
			}
		case interface{ Unwrap() []error }:
			for _, inner := range unwrapped.Unwrap() {
				depth[inner] = d + 1
			}
		}
	})
	return b.String()
}

// Outcome is the outcome of a deploy, verify, rotation, decommission or other
// call on targets, with its progress.
type Outcome struct {
	*Result
	log *ProgressLog
	// accountIds are the accounts of a call on several accounts.
	accountIds []client.AccountId
}

func (km *Keymaster) outcome(what string, log *ProgressLog, err error, ids ...client.AccountId) *Outcome {
	km.t.Helper()
	log.km = km
	if changed := log.changedAfterSending(); len(changed) > 0 {
		km.errorf("%s changed progress reports %v after sending them:\n%s", what, changed, log)
	}
	// a call that failed as a whole may not have started any account
	for _, id := range ids {
		if last, ok := log.last(id); err == nil && (!ok || last.Progress != 1) {
			km.errorf("%s left the progress of %s at %v:\n%s", what, km.accountName(id), last.Progress, log)
		}
	}
	return &Outcome{km.result(what, err), log, ids}
}

// Progress is what the call reported while it ran. It does not check the
// outcome itself.
func (r *Outcome) Progress() *ProgressLog { return r.log }

// ShouldSucceed checks the call and, for a call on several accounts, each
// account succeeded.
func (r *Outcome) ShouldSucceed() {
	r.km.t.Helper()
	r.Result.ShouldSucceed()
	for _, id := range r.accountIds {
		if last, _ := r.log.last(id); last.Err != nil {
			r.km.errorf("%s failed for %s:\n%s", r.what, r.km.accountName(id), describeError(last.Err))
		}
	}
}

// ShouldSucceedFor checks the call on several accounts succeeded for each of
// accounts.
func (r *Outcome) ShouldSucceedFor(accounts ...AccountSpec) {
	r.km.t.Helper()
	r.checked = true
	if r.err != nil {
		r.km.errorf("%s failed as a whole:\n%s", r.what, describeError(r.err))
		return
	}
	for _, a := range accounts {
		last, ok := r.log.last(r.km.accountId(a))
		switch {
		case !ok:
			r.km.errorf("%s reported nothing for %s", r.what, a)
		case last.Err != nil:
			r.km.errorf("%s failed for %s:\n%s", r.what, a, describeError(last.Err))
		}
	}
}

// ShouldFailFor checks the call on several accounts failed for account with
// want, see [Result.ShouldFailWith].
func (r *Outcome) ShouldFailFor(a AccountSpec, want any) {
	r.km.t.Helper()
	r.checked = true
	last, ok := r.log.last(r.km.accountId(a))
	switch {
	case !ok:
		r.km.errorf("%s reported nothing for %s", r.what, a)
	case last.Err == nil:
		r.km.errorf("%s succeeded for %s, want it to fail with %v", r.what, a, want)
	case !errorMatches(last.Err, want):
		r.km.errorf("%s failed for %s with the wrong error, want %v:\n%s", r.what, a, want, describeError(last.Err))
	}
}

// failure is the error of the call, or of the first account it failed for.
func (r *Outcome) failure() error {
	r.checked = true
	if r.err != nil {
		return r.err
	}
	for _, id := range r.accountIds {
		if last, _ := r.log.last(id); last.Err != nil {
			return fmt.Errorf("%s: %w", r.km.accountName(id), last.Err)
		}
	}
	return nil
}

// must fails the test unless the run succeeded.
func (r *Outcome) must() *Outcome {
	r.km.t.Helper()
	r.checked = true
	if r.err != nil {
		r.km.fatalf("%s failed:\n%s", r.what, describeError(r.err))
	}
	for _, id := range r.accountIds {
		if last, _ := r.log.last(id); last.Err != nil {
			r.km.fatalf("%s failed for %s:\n%s", r.what, r.km.accountName(id), describeError(last.Err))
		}
	}
	return r
}

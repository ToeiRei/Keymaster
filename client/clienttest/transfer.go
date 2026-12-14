// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"bytes"
	"errors"
	"io"
	"time"
)

// Transfer is the outcome of handing an account over with a temporary key.
type Transfer struct {
	*Outcome
	account AccountSpec
	ttl     time.Duration
	written *bytes.Buffer
	// started and finished bound the moment the key's lifetime began.
	started, finished time.Time
}

// Transfer hands an account over: a temporary key valid for ttl is
// installed and written out, and the account deactivated. It must succeed.
func (km *Keymaster) Transfer(a AccountSpec, ttl time.Duration) *Transfer {
	km.t.Helper()
	tr := km.transfer(a, ttl, nil)
	tr.must()
	return tr
}

func (km *Keymaster) transfer(a AccountSpec, ttl time.Duration, w io.Writer) *Transfer {
	km.t.Helper()
	written := &bytes.Buffer{}
	if w == nil {
		w = written
	}
	started := time.Now()
	log, err := km.call().CreateAccountTransfer(km.accountId(a), ttl, w)
	finished := time.Now()
	return &Transfer{km.outcome("transfer "+a.alias, log, err), a, ttl, written, started, finished}
}

// ShouldBeInstalled checks the key written out is installed on the target,
// committed, and expires ttl after the transfer.
func (tr *Transfer) ShouldBeInstalled() {
	km := tr.km
	km.t.Helper()
	key := tr.written.String()
	for _, tmp := range km.Target(tr.account).Temporary() {
		if tmp.Key != key {
			continue
		}
		if !tmp.Committed {
			km.errorf("the transfer key of %s was installed but not committed", tr.account)
		}
		if tmp.ExpiresAt.Before(tr.started.Add(tr.ttl)) || tmp.ExpiresAt.After(tr.finished.Add(tr.ttl)) {
			km.errorf("the transfer key of %s expires at %v, want %v after the transfer", tr.account, tmp.ExpiresAt, tr.ttl)
		}
		return
	}
	km.errorf("the transfer key written out (%q) is not on the target of %s", key, tr.account)
}

// Key is what the transfer wrote out.
func (tr *Transfer) Key() string { return tr.written.String() }

// FailingWriter is an output that refuses every write.
func FailingWriter() io.Writer { return failingWriter{} }

type failingWriter struct{}

// [failingWriter] implements [io.Writer]
var _ io.Writer = failingWriter{}

// ErrWriteFailed is what [FailingWriter] fails with.
var ErrWriteFailed = errors.New("clienttest: write failed")

func (failingWriter) Write([]byte) (int, error) { return 0, ErrWriteFailed }

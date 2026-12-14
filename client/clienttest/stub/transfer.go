// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
)

// *[Connector] implements [connector.TransferPreparer]
var _ connector.TransferPreparer = (*Connector)(nil)

func (c *Connector) PrepareTransfer(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, expiresAt time.Time, requester connector.UserRequester, progress chan<- connector.Progress) (connector.TransferPreparation, error) {
	t, s, err := c.target(ctx, data, conn)
	call := Call{Op: OpPrepareTransfer, ExpiresAt: expiresAt}
	if err != nil {
		return nil, t.refuse(call, err)
	}
	call.Gen = s.Gen
	var prepared *preparation
	err = t.do(ctx, call, requester, progress, func() error {
		if err := t.login(s.Gen); err != nil {
			return err
		}
		t.world.nextKey++
		key := fmt.Sprintf("stub-transfer-key-%d", t.world.nextKey)
		t.temporary = append(t.temporary, Temporary{key, expiresAt, false})
		prepared = &preparation{t, key}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return prepared, nil
}

type preparation struct {
	target *Target
	key    string
}

// *[preparation] implements [connector.TransferPreparation]
var _ connector.TransferPreparation = (*preparation)(nil)

// PrivateKey returns a fresh copy each time: the client wipes it.
func (p *preparation) PrivateKey() []byte { return []byte(p.key) }

func (p *preparation) Commit() {
	t := p.target
	t.locked(func() {
		for i := range t.temporary {
			if t.temporary[i].Key == p.key {
				t.temporary[i].Committed = true
			}
		}
		t.world.calls = append(t.world.calls, Call{Op: OpCommit, Target: t.name})
	})
}

func (p *preparation) Abort() error {
	t := p.target
	var err error
	t.locked(func() {
		err = t.abortErr
		if err == nil {
			t.temporary = slices.DeleteFunc(t.temporary, func(tmp Temporary) bool { return tmp.Key == p.key })
		}
		t.world.calls = append(t.world.calls, Call{Op: OpAbort, Target: t.name, Err: err})
	})
	return err
}

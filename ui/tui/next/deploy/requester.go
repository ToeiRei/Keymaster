// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"fmt"
	"sync"

	"github.com/toeirei/keymaster/v2/client"
)

// request is a connector's question: a text prompt, or a choice if choices
// is set.
type request struct {
	prompt  fmt.Stringer
	choices []fmt.Stringer
}

// requester hands connector questions to the run popup and blocks until it
// replies. A cancelled run unblocks it with the abort sentinels "" and -1.
type requester struct {
	ctx      context.Context
	requests chan request
	replies  chan any
	mu       sync.Mutex
}

// *[requester] implements [client.UserRequester]
var _ client.UserRequester = (*requester)(nil)

func newRequester(ctx context.Context) *requester {
	return &requester{ctx, make(chan request), make(chan any), sync.Mutex{}}
}

func (r *requester) ask(req request) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case r.requests <- req:
	case <-r.ctx.Done():
		return nil, false
	}
	select {
	case v := <-r.replies:
		return v, true
	case <-r.ctx.Done():
		return nil, false
	}
}

// reply answers the pending request; it never blocks past cancellation.
func (r *requester) reply(v any) {
	select {
	case r.replies <- v:
	case <-r.ctx.Done():
	}
}

func (r *requester) RequestText(prompt fmt.Stringer) string {
	v, ok := r.ask(request{prompt, nil})
	s, _ := v.(string)
	if !ok {
		return ""
	}
	return s
}

func (r *requester) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	v, ok := r.ask(request{question, choices})
	i, isInt := v.(int)
	if !ok || !isInt {
		return -1
	}
	return i
}

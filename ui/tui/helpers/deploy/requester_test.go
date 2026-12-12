// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestConcurrentRequestsReceiveTheirOwnReplies(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := newUserRequester(ctx)
	text := make(chan string, 1)
	choice := make(chan int, 1)
	go func() { text <- r.RequestText(i18n.RawText("text")) }()
	go func() { choice <- r.RequestChoice(i18n.RawText("choice"), nil) }()
	for range 2 {
		select {
		case req := <-r.request:
			switch req.(type) {
			case TextRequest:
				r.ReplyText("answer")
			case ChoiceRequest:
				r.ReplyChoice(2)
			default:
				t.Fatalf("unexpected request %T", req)
			}
		case <-ctx.Done():
			t.Fatal("request did not arrive")
		}
	}
	if got := <-text; got != "answer" {
		t.Fatalf("text reply = %q", got)
	}
	if got := <-choice; got != 2 {
		t.Fatalf("choice reply = %d", got)
	}
}

func TestReplyReturnsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := newUserRequester(ctx)
	cancel()
	done := make(chan struct{})
	go func() {
		r.ReplyText("late")
		r.ReplyChoice(0)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("late reply blocked after cancellation")
	}
}

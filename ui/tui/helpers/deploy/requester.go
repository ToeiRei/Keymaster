// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"fmt"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
)

func newUserRequester(ctx context.Context) *userRequester {
	return &userRequester{ctx: ctx, request: make(chan any), reply: make(chan any)}
}

type TextRequest fmt.Stringer
type TextReply string

// ChoiceRequest asks the user to pick one of Choices, with Question explaining
// why. A nil Question falls back to a generic prompt.
type ChoiceRequest struct {
	Question fmt.Stringer
	Choices  []fmt.Stringer
}
type ChoiceReply int

type userRequester struct {
	ctx     context.Context
	request chan any
	reply   chan any
	mu      sync.Mutex
}

func (ur *userRequester) ReplyText(text string) {
	select {
	case ur.reply <- TextReply(text):
	case <-ur.ctx.Done():
	}
}

func (ur *userRequester) ReplyChoice(index int) {
	select {
	case ur.reply <- ChoiceReply(index):
	case <-ur.ctx.Done():
	}
}

// replyTextCmd wraps the blocking [userRequester.ReplyText] send in a [tea.Cmd]
// so that replying never blocks the UI render loop.
func (ur *userRequester) replyTextCmd(text string) tea.Cmd {
	return func() tea.Msg { ur.ReplyText(text); return nil }
}

// replyChoiceCmd wraps the blocking [userRequester.ReplyChoice] send in a
// [tea.Cmd] so that replying never blocks the UI render loop.
func (ur *userRequester) replyChoiceCmd(index int) tea.Cmd {
	return func() tea.Msg { ur.ReplyChoice(index); return nil }
}

// *[userRequester] implements [client.UserRequester]
var _ client.UserRequester = (*userRequester)(nil)

// RequestText sends a text request to the TUI and blocks until the user
// replies. It selects on the context so a cancelled operation unblocks the
// parked connector goroutine, returning "" as an abort sentinel.
func (ur *userRequester) RequestText(promt fmt.Stringer) string {
	ur.mu.Lock()
	defer ur.mu.Unlock()
	select {
	case ur.request <- TextRequest(promt):
	case <-ur.ctx.Done():
		return ""
	}

	select {
	case reply, ok := <-ur.reply:
		if !ok {
			return ""
		}
		if reply, ok := reply.(TextReply); ok {
			return string(reply)
		}
		return ""
	case <-ur.ctx.Done():
		return ""
	}
}

// RequestChoice sends a choice request to the TUI and blocks until the user
// replies. It selects on the context so a cancelled operation unblocks the
// parked connector goroutine, returning -1 as an abort sentinel.
func (ur *userRequester) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	ur.mu.Lock()
	defer ur.mu.Unlock()
	select {
	case ur.request <- ChoiceRequest{Question: question, Choices: choices}:
	case <-ur.ctx.Done():
		return -1
	}

	select {
	case reply, ok := <-ur.reply:
		if !ok {
			return -1
		}
		if reply, ok := reply.(ChoiceReply); ok {
			return int(reply)
		}
		return -1
	case <-ur.ctx.Done():
		return -1
	}
}

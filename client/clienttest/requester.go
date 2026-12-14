// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"sync"

	"github.com/toeirei/keymaster/v2/client"
)

// Answer is a scripted answer of the user, see [Keymaster.Answering].
type Answer struct {
	choice int
	text   string
	isText bool
}

// Choose answers a choice with the index-th option.
func Choose(index int) Answer { return Answer{index, "", false} }

// Abort answers a choice by aborting.
func Abort() Answer { return Answer{-1, "", false} }

// Text answers a request for text.
func Text(text string) Answer { return Answer{0, text, true} }

// Answers is the user scenarios hand to the client: it answers from a
// script and records every question.
type Answers struct {
	km         *Keymaster
	mu         sync.Mutex
	queue      []Answer
	asked      []string
	unexpected []string
}

// *[Answers] implements [client.UserRequester]
var _ client.UserRequester = (*Answers)(nil)

func (a *Answers) add(answers ...Answer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.queue = append(a.queue, answers...)
}

func (a *Answers) next(question string, text bool) (Answer, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, question)
	if len(a.queue) == 0 || a.queue[0].isText != text {
		a.unexpected = append(a.unexpected, question)
		return Answer{}, false
	}
	answer := a.queue[0]
	a.queue = a.queue[1:]
	return answer, true
}

func (a *Answers) RequestText(prompt fmt.Stringer) string {
	answer, _ := a.next(prompt.String(), true)
	return answer.text
}

func (a *Answers) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	answer, ok := a.next(question.String(), false)
	if !ok {
		return -1
	}
	return answer.choice
}

// Asked are the questions the user was asked so far.
func (km *Keymaster) Asked() []string {
	km.answers.mu.Lock()
	defer km.answers.mu.Unlock()
	return append([]string(nil), km.answers.asked...)
}

func (a *Answers) checkUsed() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.unexpected) > 0 {
		a.km.errorf("the user was asked without a scripted answer: %q", a.unexpected)
	}
	if len(a.queue) > 0 {
		a.km.errorf("%d scripted answers were never asked for", len(a.queue))
	}
}

// ShouldHaveAsked checks the user was asked exactly questions, in order.
func (km *Keymaster) ShouldHaveAsked(questions ...string) {
	km.t.Helper()
	if diff := sequenceDiff(questions, km.Asked()); diff != "" {
		km.errorf("the user was asked other questions:\n%s", diff)
	}
}

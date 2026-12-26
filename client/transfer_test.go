// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

// script answers choices and texts in order.
type script struct {
	choices []int
	texts   []string
}

func (s *script) RequestText(fmt.Stringer) string {
	t := s.texts[0]
	s.texts = s.texts[1:]
	return t
}

func (s *script) RequestChoice(_ fmt.Stringer, _ []fmt.Stringer) int {
	if len(s.choices) == 0 {
		return -1
	}
	c := s.choices[0]
	s.choices = s.choices[1:]
	return c
}

func TestHandoverSavesThenFinishes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	ur := &script{choices: []int{0, 1}, texts: []string{path}} // save, done (no copy offered)
	h := &client.Handover{ur, client.Account{}, nil}
	if _, err := h.Write([]byte("PRIVATE")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "PRIVATE" {
		t.Fatalf("file holds %q, %v", got, err)
	}
}

func TestHandoverCopiesAndRefuses(t *testing.T) {
	var copied string
	copyKey := func(k string) error { copied = k; return nil }
	h := &client.Handover{&script{choices: []int{0, 2}}, client.Account{}, copyKey}
	if _, err := h.Write([]byte("K")); err != nil || copied != "K" {
		t.Fatalf("copied %q, %v", copied, err)
	}
	// done without keeping asks; going back and then aborting refuses
	h = &client.Handover{&script{choices: []int{2, 0}}, client.Account{}, copyKey}
	if _, err := h.Write([]byte("K")); !errors.Is(err, client.ErrTransferRefused) {
		t.Fatalf("err %v, want refused", err)
	}
}

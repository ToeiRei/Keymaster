// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import (
	"bytes"
	"io"
	"os"
	"testing"
	"time"
)

// TestRun verifies the shared-client probe's active and total account output.
func TestRun(t *testing.T) {
	// Capture stderr (charm log writes to stderr)
	oldOut := os.Stdout
	oldErr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe failed: %v", err)
	}
	os.Stdout = w
	os.Stderr = w

	done := make(chan struct{})
	var buf bytes.Buffer
	go func() {
		// Read output in background
		_, _ = io.Copy(&buf, r)
		close(done)
	}()

	err = run()

	// Restore stdout/stderr and close writer so reader finishes
	_ = w.Close()
	os.Stdout = oldOut
	os.Stderr = oldErr

	// Wait for reader goroutine with timeout (longer in CI)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("timeout waiting for main output")
	}

	if err != nil {
		t.Fatalf("run: %v", err)
	}
	out := buf.String()
	if out == "" {
		t.Fatalf("expected main to print output, got empty string")
	}
	// Basic sanity checks
	if !bytes.Contains(buf.Bytes(), []byte("active accounts: 2")) {
		t.Fatalf("expected two active accounts, got %q", out)
	}
	if !bytes.Contains(buf.Bytes(), []byte("all accounts: 3")) {
		t.Fatalf("expected three accounts in total, got %q", out)
	}
	if bytes.Count(buf.Bytes(), []byte("user3@host3.com")) != 1 {
		t.Fatalf("inactive account should appear only in the full list, got %q", out)
	}
}

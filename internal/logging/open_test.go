// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func noReport(string, error) {}

func TestSymlinkLogPathIsRefused(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "unrelated.txt")
	if err := os.WriteFile(target, []byte("keep\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"keymaster.log", "keymaster.log.lock"} {
		t.Run(link, func(t *testing.T) {
			sub := t.TempDir()
			if err := os.Symlink(target, filepath.Join(sub, link)); err != nil {
				t.Skipf("cannot create symlinks here: %v", err)
			}
			if w, err := newDailyWriter(filepath.Join(sub, "keymaster.log"), 0, time.Now, noReport); err == nil {
				_ = w.Close()
				t.Fatal("a symlinked log path was accepted")
			}
			if data, _ := os.ReadFile(target); string(data) != "keep\n" {
				t.Fatalf("the symlink target was written: %q", data)
			}
		})
	}
}

func TestOpenRegularAcceptsOnlyRegularFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keymaster.log")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openRegular(path, os.O_WRONLY|os.O_APPEND)
	if err != nil {
		t.Fatalf("a regular file was refused: %v", err)
	}
	_ = f.Close()
	if _, err := openRegular(filepath.Dir(path), os.O_RDONLY); err == nil {
		t.Fatal("a directory was accepted")
	}
}

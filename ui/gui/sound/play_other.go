//go:build !windows && !(darwin && arm64)

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file plays WAV sounds with a command line player on systems other than
// macOS and Windows.

package sound

import (
	"context"
	"os"
	"os/exec"
	"time"
)

// players are the programs that play a file.
var players = []string{"pw-play", "paplay", "aplay"}

// stop ends the player at work.
var stop = func() {}

// Play plays a WAV file in place of what sounds, and does not wait for it.
// What it returns tells how much of it was heard, and whether it still sounds;
// it is nil where nobody knows. All of this is for one thread.
func Play(file []byte) func() (time.Duration, bool) {
	Stop()
	for _, name := range players {
		if player, err := exec.LookPath(name); err == nil {
			ctx, cancel := context.WithCancel(context.Background())
			over := make(chan struct{})
			stop = func() {
				cancel()
				// the program may end right after, and the file has to go
				<-over
			}
			go func() {
				defer close(over)
				play(ctx, player, file)
			}()
			break
		}
	}
	return nil
}

// Stop ends what sounds.
func Stop() { stop() }

func play(ctx context.Context, player string, file []byte) {
	f, err := os.CreateTemp("", "keymaster-*.wav")
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(file)
	if f.Close() != nil || err != nil {
		return
	}
	cmd := exec.CommandContext(ctx, player, f.Name()) //nolint:gosec // one of players
	cmd.WaitDelay = time.Second
	_ = cmd.Run()
}

//go:build !windows

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package sound

import (
	"os"
	"os/exec"
)

// players are the programs that play a file, those of macOS and Linux.
var players = []string{"/usr/bin/afplay", "pw-play", "paplay", "aplay"}

// Play plays a WAV file and does not wait for it. Without a player it is silent.
func Play(file []byte) {
	for _, name := range players {
		if player, err := exec.LookPath(name); err == nil {
			go play(player, file)
			return
		}
	}
}

func play(player string, file []byte) {
	f, err := os.CreateTemp("", "keymaster-*.wav")
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(file)
	if f.Close() != nil || err != nil {
		return
	}
	_ = exec.Command(player, f.Name()).Run() //nolint:gosec // one of players
}

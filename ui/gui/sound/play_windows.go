// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file plays WAV sounds on Windows.

package sound

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var playSound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

// Play plays a WAV file in place of what sounds, and does not wait for it.
// What it returns tells how much of it was heard, and whether it still sounds;
// it is nil where nobody knows. All of this is for one thread.
func Play(file []byte) func() (time.Duration, bool) {
	Stop()
	if len(file) == 0 || playSound.Find() != nil {
		return nil
	}
	// SND_MEMORY|SND_NODEFAULT; it comes back when the sound is over, so the
	// file stays in memory that long
	const how = 0x4 | 0x2
	go func() { _, _, _ = playSound.Call(uintptr(unsafe.Pointer(&file[0])), 0, how) }()
	return nil
}

// Stop ends what sounds.
func Stop() {
	if playSound.Find() == nil {
		_, _, _ = playSound.Call(0, 0, 0)
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package sound

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var playSound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

// Play plays a WAV file and does not wait for it.
func Play(file []byte) {
	if len(file) == 0 || playSound.Find() != nil {
		return
	}
	// SND_MEMORY|SND_NODEFAULT; it comes back when the sound is over, so the
	// file stays in memory that long
	const how = 0x4 | 0x2
	go func() { _, _, _ = playSound.Call(uintptr(unsafe.Pointer(&file[0])), 0, how) }()
}

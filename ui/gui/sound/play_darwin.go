//go:build darwin && arm64

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file plays WAV sounds on macOS.

package sound

import (
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// load finds what plays sounds in the program itself, so that it begins at
// once and is over when the program is.
var load = sync.OnceValue(func() objc.Class {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AVFAudio.framework/AVFAudio", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return 0
	}
	return objc.GetClass("AVAudioPlayer")
})

// playing is what sounds now, or did last.
var playing objc.ID

// Play plays a WAV file in place of what sounds, and does not wait for it.
// What it returns tells how much of it was heard, and whether it still sounds;
// it is nil where nobody knows. All of this is for one thread.
func Play(file []byte) func() (time.Duration, bool) {
	Stop()
	class := load()
	if class == 0 || len(file) == 0 {
		return nil
	}
	data := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"), unsafe.Pointer(&file[0]), uint(len(file)))
	player := objc.ID(class).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithData:error:"), data, uintptr(0))
	if player == 0 {
		return nil
	}
	playing = player
	if !objc.Send[bool](player, objc.RegisterName("play")) {
		Stop()
		return nil
	}
	return func() (time.Duration, bool) {
		if playing != player || !objc.Send[bool](player, objc.RegisterName("isPlaying")) {
			return 0, false
		}
		return time.Duration(objc.Send[float64](player, objc.RegisterName("currentTime")) * float64(time.Second)), true
	}
}

// Stop ends what sounds.
func Stop() {
	if playing != 0 {
		playing.Send(objc.RegisterName("stop"))
		playing.Send(objc.RegisterName("release"))
		playing = 0
	}
}

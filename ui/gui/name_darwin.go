// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build darwin && arm64

// This file sets the name the program has in the macOS Dock and app switcher.

package gui

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// nameApp gives the program its name in the Dock and in the switcher. Without
// a bundle macOS takes that of the file, and only has a function of its own
// for another one, which browsers use as well; if that is gone, the name of
// the file stays.
func nameApp(name string) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/LaunchServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	current, err1 := purego.Dlsym(lib, "_LSGetCurrentApplicationASN")
	set, err2 := purego.Dlsym(lib, "_LSSetApplicationInformationItem")
	key, err3 := purego.Dlsym(lib, "_kLSDisplayNameKey")
	if err1 != nil || err2 != nil || err3 != nil {
		return
	}
	var asn func() uintptr
	var setItem func(session int32, asn, key uintptr, value objc.ID, info uintptr) int32
	purego.RegisterFunc(&asn, current)
	purego.RegisterFunc(&setItem, set)
	if self := asn(); self != 0 {
		text := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), name+"\x00")
		const thisSession = -2
		setItem(thisSession, self, **(**uintptr)(unsafe.Pointer(&key)), text, 0)
	}
}

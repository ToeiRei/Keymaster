// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the sounds are short and soft.

package sound

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestSoundsAreShortAndSoft(t *testing.T) {
	for name, s := range map[string]struct {
		file []byte
		most time.Duration
	}{"opening": {Opening(), 4 * time.Second}, "off": {Off(), time.Second}} {
		if string(s.file[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(s.file[40:])) != len(s.file)-44 {
			t.Fatalf("%s is no WAV file", name)
		}
		if long := time.Duration(len(s.file)-44) * time.Second / (2 * rate); long > s.most {
			t.Errorf("%s takes %v", name, long)
		}
		peak := 0
		for i := 44; i < len(s.file); i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(s.file[i:]))) //nolint:gosec // that is how it was written
			peak = max(peak, v, -v)
		}
		if peak < 3000 || peak > 20000 {
			t.Errorf("%s is as loud as %d", name, peak)
		}
	}
}

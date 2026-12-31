// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"testing"
	"testing/synctest"
)

func TestLoginsToOneTargetWaitForASlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const busy, other = "busy.example:22", "other.example:22"
		t.Cleanup(func() { loginSlots.Clear() })
		done := make([]func(), maxLogins)
		for i := range done {
			done[i], _ = loginSlot(t.Context(), busy)
		}
		started := false
		go func() {
			done, _ := loginSlot(t.Context(), busy)
			defer done()
			started = true
		}()

		free, _ := loginSlot(t.Context(), other) // does not wait
		free()
		synctest.Wait()
		if started {
			t.Fatal("a login started although all slots are taken")
		}

		done[0]()
		synctest.Wait()
		if !started {
			t.Error("the waiting login did not start once a slot was free")
		}
		for _, d := range done[1:] {
			d()
		}
	})
}

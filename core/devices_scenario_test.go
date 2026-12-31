// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"testing"

	. "github.com/toeirei/keymaster/v2/client/clienttest"
)

func TestDevicesArePairedUnlockedAndRemoved(t *testing.T) {
	Run(t, func(t *testing.T, km *Keymaster) {
		km.PairDevice("phone")
		km.PairDevice("laptop")
		km.SetServerPassword("correct horse")
		km.RemoveDevice("phone")

		km.DevicesShouldBe("laptop")
		km.RollbackShouldFindNothing("phone")
		km.Audit().ShouldContain(Entry("device.create"))
		km.Audit().ShouldContain(Entry("device.delete"))
	})
}

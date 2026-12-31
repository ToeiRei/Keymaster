// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// PairDevice pairs a device whose key is Key(name).
func (km *Keymaster) PairDevice(name string) {
	km.t.Helper()
	if _, err := km.call().AddDevice(name, Key(name).Line()); err != nil {
		km.fatalf("pair device %s:\n%s", name, describeError(err))
	}
}

// RemoveDevice cuts a device off.
func (km *Keymaster) RemoveDevice(name string) {
	km.t.Helper()
	if err := km.call().RemoveDevice(km.device(name).Id); err != nil {
		km.fatalf("remove device %s:\n%s", name, describeError(err))
	}
}

// SetServerPassword sets the password devices need for critical calls.
func (km *Keymaster) SetServerPassword(password string) {
	km.t.Helper()
	if err := km.call().SetServerPassword(password); err != nil {
		km.fatalf("set the server password:\n%s", describeError(err))
	}
}

// DevicesShouldBe checks the names of the paired devices.
func (km *Keymaster) DevicesShouldBe(names ...string) {
	km.t.Helper()
	var got []string
	for _, d := range km.devices() {
		if !d.Removed {
			got = append(got, d.Name)
		}
	}
	if slices.Sort(got); !slices.Equal(got, names) {
		km.fatalf("devices are %v, want %v", got, names)
	}
}

// RollbackShouldFindNothing checks that a device changed nothing lately.
func (km *Keymaster) RollbackShouldFindNothing(name string) {
	km.t.Helper()
	r, err := km.call().PreviewRollback(km.device(name).Id, time.Now().Add(-time.Hour))
	if err != nil {
		km.fatalf("preview the rollback of %s:\n%s", name, describeError(err))
	}
	if len(r.Undone)+len(r.Kept)+len(r.OnHosts) > 0 {
		km.fatalf("the rollback of %s would do %+v", name, r)
	}
}

func (km *Keymaster) devices() []client.Device {
	km.t.Helper()
	ds, err := km.call().ListDevices()
	if err != nil {
		km.fatalf("list the devices:\n%s", describeError(err))
	}
	return ds
}

func (km *Keymaster) device(name string) client.Device {
	km.t.Helper()
	for _, d := range km.devices() {
		if d.Name == name {
			return d
		}
	}
	km.fatalf("no device %s", name)
	return client.Device{}
}

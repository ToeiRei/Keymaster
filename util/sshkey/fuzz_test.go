// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package sshkey

import "testing"

const fuzzKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGPKSUHSaFmKPvnvSqcTZbPTgs8EVKkhCsHF5pPQW4lG"

// What Parse takes apart means the same put together again.
func FuzzParse(f *testing.F) {
	for _, line := range []string{fuzzKey, fuzzKey + " me@host", `from="a,b",command="x \" y" ` + fuzzKey + " two words", "ssh-rsa AAAA", "\ufeff" + fuzzKey, "# " + fuzzKey, "a\tb " + fuzzKey + "\t\x00"} {
		f.Add(line)
	}
	f.Fuzz(func(t *testing.T, line string) {
		algorithm, data, comment, _, err := Parse(line)
		if err != nil {
			return
		}
		again, sameData, sameComment, _, err := Parse(algorithm + " " + data + " " + comment)
		if err != nil || again != algorithm || sameData != data || sameComment != comment {
			t.Fatalf("%q %q %q became %q %q %q, %v", algorithm, data, comment, again, sameData, sameComment, err)
		}
		Weak(algorithm, data)
	})
}

func FuzzParseSerial(f *testing.F) {
	for _, line := range []string{"# Keymaster Managed Keys (Serial: 12)", "# Keymaster Managed Keys (Serial: 99999999999999999999)", "# Keymaster Managed Keys (Serial: -1)"} {
		f.Add(line)
	}
	f.Fuzz(func(t *testing.T, line string) {
		if serial, err := ParseSerial(line); err == nil && serial < 0 {
			t.Fatalf("serial %d", serial)
		}
	})
}

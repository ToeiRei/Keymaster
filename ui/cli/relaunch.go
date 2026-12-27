// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file sets up the arguments to start the program again with the GUI and
// a chosen database profile.
package cli

import (
	"os"
	"strings"
)

// restartArgs are the arguments to start the program again with once all is
// closed, nil to end.
var restartArgs []string

// restartWith makes the program start again, with the GUI and profile.
func restartWith(profile string) { restartArgs = argsAgain(os.Args[1:], profile) }

// argsAgain is args with the GUI and profile, "" for the one args name. A
// restart after a restart gets the same.
func argsAgain(args []string, profile string) []string {
	again := []string{"--graphical"}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--graphical" || a == "-g":
		case profile != "" && a == "--profile":
			i++
		case profile != "" && strings.HasPrefix(a, "--profile="):
		default:
			again = append(again, a)
		}
	}
	if profile != "" {
		again = append(again, "--profile="+profile)
	}
	return again
}

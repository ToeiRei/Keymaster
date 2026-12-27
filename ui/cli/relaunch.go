// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file sets up the arguments to start the program again with the GUI and
// a chosen database profile.

package cli

import (
	"os"
	"slices"
	"strings"
)

// restartArgs are the arguments to start the program again with once all is
// closed, nil to end.
var restartArgs []string

// restartEnv is the environment for that.
var restartEnv []string

// restartWith makes the program start again, with the GUI and profile.
func restartWith(profile string) {
	restartArgs, restartEnv = argsAgain(os.Args[1:], profile), envAgain(os.Environ(), profile)
}

// databaseArgs say which database it is; they win over the profile, so they
// must not come along to another one.
var databaseArgs = []string{"--profile", "--database.type", "--database.dsn"}

// databaseEnv are the same in the environment.
var databaseEnv = []string{"KEYMASTER_DATABASE_TYPE", "KEYMASTER_DATABASE_DSN"}

// envAgain is env for profile, "" for the one it was before.
func envAgain(env []string, profile string) []string {
	if profile == "" {
		return env
	}
	return slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		// Windows does not tell upper from lower case
		return slices.ContainsFunc(databaseEnv, func(d string) bool { return strings.EqualFold(d, name) })
	})
}

// argsAgain is args with the GUI and profile, "" for the one args name. A
// restart after a restart gets the same.
func argsAgain(args []string, profile string) []string {
	again := []string{"--graphical"}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, joined := strings.Cut(a, "=")
		switch {
		case a == "--graphical" || a == "-g":
		case profile != "" && slices.Contains(databaseArgs, name):
			if !joined {
				i++
			}
		default:
			again = append(again, a)
		}
	}
	if profile != "" {
		again = append(again, "--profile="+profile)
	}
	return again
}

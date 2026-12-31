// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file reads from an sshd_config where the server takes keys from.
package ssh

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Limits on what is read of a host's configuration; the host decides what is
// in there.
const (
	maxConfigFile  = 256 << 10
	maxConfigFiles = 64
	maxConfigDepth = 16 // as in sshd
	maxKeyFiles    = 16
)

// hostFiles reads files on a target.
type hostFiles interface {
	ReadFile(name string, limit int) ([]byte, error)
	ReadDir(name string) ([]string, error)
	RealPath(name string) (string, error)
	// Alive fails if the connection is gone.
	Alive() error
}

// certainty is whether a part of the configuration counts for a login.
type certainty int

const (
	never certainty = iota
	maybe
	always
)

// sshdSetting collects one keyword; sshd takes the first value it sees, one in
// a Match block that applies before the others.
type sshdSetting struct {
	global, matched []string
	// possible are the values in Match blocks that may apply.
	possible [][]string
}

func (s *sshdSetting) set(values []string, inMatch bool, active certainty) {
	switch {
	case active == maybe:
		s.possible = append(s.possible, values)
	case inMatch && s.matched == nil:
		s.matched = values
	case !inMatch && s.global == nil:
		s.global = values
	}
}

// value is what applies if no block that only may apply does.
func (s *sshdSetting) value() []string {
	if s.matched != nil {
		return s.matched
	}
	return s.global
}

// sshdConfig is what the configuration of an sshd says about the keys of user.
type sshdConfig struct {
	files hostFiles
	user  string
	read  int

	keyFiles, command sshdSetting
	// unreadable tells that a part of the configuration could not be read.
	unreadable bool
}

// sshdConfigPaths are where distributions keep the configuration; the first
// one there counts.
var sshdConfigPaths = []string{"/etc/ssh/sshd_config", "/usr/etc/ssh/sshd_config"}

// readSSHDConfig reads the configuration of a host.
func readSSHDConfig(files hostFiles, user string) *sshdConfig {
	c := &sshdConfig{files: files, user: user}
	for _, p := range sshdConfigPaths {
		content, err := files.ReadFile(p, maxConfigFile)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c.read++
		c.parse(string(content), false, always, 0)
		c.unreadable = c.unreadable || err != nil
		return c
	}
	c.unreadable = true
	return c
}

// parse goes through one file. inMatch and active are the state at its Include
// line; a Match block in it ends with it.
func (c *sshdConfig) parse(content string, inMatch bool, active certainty, depth int) {
	outer := active
	for line := range strings.Lines(content) {
		keyword, args, ok := sshdLine(line)
		if !ok {
			continue
		}
		switch keyword {
		case "match":
			inMatch, active = true, min(outer, matches(args, c.user))
		case "include":
			if active != never {
				c.include(args, inMatch, active, depth+1)
			}
		case "authorizedkeysfile":
			if active != never && len(args) > 0 {
				c.keyFiles.set(args, inMatch, active)
			}
		case "authorizedkeyscommand":
			if active != never && len(args) > 0 {
				c.command.set(args, inMatch, active)
			}
		}
	}
}

func (c *sshdConfig) include(patterns []string, inMatch bool, active certainty, depth int) {
	if depth > maxConfigDepth {
		c.unreadable = true
		return
	}
	for _, pattern := range patterns {
		if !path.IsAbs(pattern) {
			pattern = path.Join("/etc/ssh", pattern)
		}
		for _, name := range c.expand(pattern) {
			if c.read++; c.read > maxConfigFiles {
				c.unreadable = true
				return
			}
			content, err := c.files.ReadFile(name, maxConfigFile)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			c.unreadable = c.unreadable || err != nil
			c.parse(string(content), inMatch, active, depth)
		}
	}
}

// expand returns the files pattern stands for, in the order sshd reads them.
func (c *sshdConfig) expand(pattern string) []string {
	const special = `*?[\`
	if !strings.ContainsAny(pattern, special) {
		return []string{pattern}
	}
	dir, base := path.Split(pattern)
	if strings.ContainsAny(dir, special) {
		c.unreadable = true // no distribution does that
		return nil
	}
	base, ok := goPattern(base)
	if !ok {
		c.unreadable = true
		return nil
	}
	names, err := c.files.ReadDir(path.Clean(dir))
	if err != nil {
		c.unreadable = c.unreadable || !errors.Is(err, fs.ErrNotExist)
		return nil
	}
	var found []string
	for _, name := range names {
		if strings.ContainsRune(name, '/') || strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		if ok, err := path.Match(base, name); err != nil {
			c.unreadable = true
			return nil
		} else if ok {
			found = append(found, path.Join(dir, name))
		}
	}
	slices.Sort(found)
	return found
}

// goPattern translates a glob(3) pattern for [path.Match], false if it has
// something only glob knows.
func goPattern(pattern string) (string, bool) {
	if strings.Contains(pattern, "[:") || strings.Contains(pattern, "[.") || strings.Contains(pattern, "[=") {
		return "", false
	}
	b := []byte(pattern)
	inSet := false
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '\\':
			i++
		case inSet:
			inSet = b[i] != ']'
		case b[i] == '[':
			inSet = true
			if i+1 < len(b) && b[i+1] == '!' {
				i++
				b[i] = '^'
			}
		}
	}
	return string(b), true
}

// sshdLine splits a line into its keyword, in lower case, and its arguments;
// ok is false if there is none.
func sshdLine(line string) (keyword string, args []string, ok bool) {
	line = strings.TrimSpace(line)
	end := strings.IndexAny(line, " \t=")
	if line == "" || line[0] == '#' {
		return "", nil, false
	}
	if end < 0 {
		return strings.ToLower(line), nil, true
	}
	keyword, line = strings.ToLower(line[:end]), strings.TrimLeft(line[end:], " \t")
	return strings.Trim(keyword, `"`), sshdArgs(strings.TrimPrefix(line, "=")), true
}

// sshdArgs splits arguments at blanks, minding quotes, up to a comment.
func sshdArgs(line string) []string {
	var args []string
	var arg strings.Builder
	var quote rune
	started, escaped := false, false
	for _, r := range line {
		switch {
		case escaped:
			if !strings.ContainsRune(`"'\ `, r) {
				arg.WriteByte('\\')
			}
			arg.WriteRune(r)
			escaped = false
		case r == '\\':
			started, escaped = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				arg.WriteRune(r)
			}
		case r == '"' || r == '\'':
			started, quote = true, r
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if started {
				args = append(args, arg.String())
				arg.Reset()
				started = false
			}
		case r == '#' && !started:
			return args
		default:
			started = true
			arg.WriteRune(r)
		}
	}
	if started {
		args = append(args, arg.String())
	}
	return args
}

// matches tells whether a Match line applies to user. Only what depends on the
// user name alone is certain.
func matches(args []string, user string) certainty {
	result := always
	for i := 0; i < len(args); i++ {
		criterion, value, hasValue := strings.Cut(args[i], "=")
		switch strings.ToLower(criterion) {
		case "all", "canonical", "final":
			continue
		case "invalid-user":
			return never
		}
		if !hasValue {
			if i++; i >= len(args) {
				return maybe
			}
			value = args[i]
		}
		if strings.ToLower(criterion) != "user" {
			result = min(result, maybe)
		} else if !matchesList(value, user) {
			return never
		}
	}
	return result
}

// matchesList is sshd's match for a list of patterns: a "!" that matches wins.
func matchesList(list, name string) bool {
	found := false
	for pattern := range strings.SplitSeq(list, ",") {
		pattern, negated := strings.CutPrefix(pattern, "!")
		if !matchesPattern(pattern, name) {
			continue
		}
		if negated {
			return false
		}
		found = true
	}
	return found
}

// matchesPattern knows "*" and "?".
func matchesPattern(pattern, name string) bool {
	p, n, star, from := 0, 0, -1, 0
	for n < len(name) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, from = p, n
			p++
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == name[n]):
			p++
			n++
		case star >= 0:
			from++
			p, n = star+1, from
		default:
			return false
		}
	}
	return strings.Trim(pattern[p:], "*") == ""
}

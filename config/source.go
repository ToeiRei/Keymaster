// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// DefaultNames are the config file names tried in each discovery directory.
var DefaultNames = []string{"keymaster.yaml", "keymaster.yml"}

var (
	// ErrExtension is returned for a config file not ending in .yaml or .yml.
	ErrExtension = errors.New("config file must end in .yaml or .yml")
	// ErrAmbiguous is returned when keymaster.yaml and keymaster.yml both
	// exist in the deciding discovery directory.
	ErrAmbiguous = errors.New("both keymaster.yaml and keymaster.yml exist; keep one")
	// ErrSyntax is returned for a file that is not valid YAML.
	ErrSyntax = errors.New("invalid YAML")
	// ErrUnknownKey is returned for keys no setting declares.
	ErrUnknownKey = errors.New("unknown config keys")
	// ErrShape is returned for YAML that is not a mapping of scalars and
	// lists of scalars.
	ErrShape = errors.New("unsupported config value")
)

// Loader reads the config file lazily and at most once, then merges the
// overlay files that exist over it. It reports read and parse errors,
// rejects undeclared keys, keeps scalars as written and reads local files
// only.
type Loader struct {
	path     *string  // set by --config / KEYMASTER_CONFIG; empty means discover
	dirs     []string // discovery directories; the first one with a file decides
	overlays []string // merged over the main file when they exist

	once   sync.Once
	files  []string         // the files actually read, main file first
	values map[string]value // "a.b" -> raw scalar; lists joined with ","
	used   map[string]bool  // keys declared by settings
	err    error
}

// NewLoader returns a loader that reads *path, or discovers keymaster.yaml or
// keymaster.yml in dirs when *path is empty. path is read on first use, so it
// may be the destination of the --config flag. Overlays that exist are
// merged over the main file in order.
func NewLoader(path *string, dirs []string, overlays ...string) *Loader {
	return &Loader{path: path, dirs: dirs, overlays: overlays, used: map[string]bool{}}
}

// value is one raw config value and the file it was read from.
type value struct {
	raw  string
	file string
}

// Declare marks dotted keys as known; Check rejects every other key.
func (l *Loader) Declare(keys ...string) {
	for _, k := range keys {
		l.used[k] = true
	}
}

// Lookup returns the raw value of a dotted key and the file it was read
// from. Load errors are reported by Check; then nothing is found.
func (l *Loader) Lookup(key string) (raw, file string, ok bool) {
	l.once.Do(l.load)
	if l.err != nil {
		return "", "", false
	}
	v, ok := l.values[key]
	return v.raw, v.file, ok
}

// File returns the main file that was read, or "" if there is none.
func (l *Loader) File() string {
	if files := l.Files(); len(files) > 0 && !slices.Contains(l.overlays, files[0]) {
		return files[0]
	}
	return ""
}

// Files returns every file that was read, the main file first.
func (l *Loader) Files() []string {
	l.once.Do(l.load)
	return l.files
}

// Check loads the files if needed and reports read, parse and unknown-key
// errors. It must be called before the configuration is used.
func (l *Loader) Check() error {
	l.once.Do(l.load)
	if l.err != nil {
		return l.err
	}
	var unknown []string
	for k := range l.values {
		if !l.used[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return fmt.Errorf("%s: %w: %s", strings.Join(l.files, ", "), ErrUnknownKey, strings.Join(unknown, ", "))
	}
	return nil
}

func (l *Loader) load() {
	l.values = map[string]value{}
	path := *l.path
	if path == "" {
		path, l.err = discover(l.dirs)
		if l.err != nil {
			return
		}
	} else if _, err := os.Stat(path); err != nil {
		l.err = fmt.Errorf("read config: %w", err)
		return
	}
	if path != "" {
		if l.err = l.read(path); l.err != nil {
			return
		}
	}
	for _, overlay := range l.overlays {
		if overlay == path {
			continue
		}
		if _, err := os.Stat(overlay); err != nil {
			continue
		}
		if l.err = l.read(overlay); l.err != nil {
			return
		}
	}
}

// read merges one file into the values; later files win.
func (l *Loader) read(path string) error {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".yaml" && ext != ".yml" {
		return fmt.Errorf("%s: %w", path, ErrExtension)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	l.files = append(l.files, path)

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w: %w", path, ErrSyntax, err)
	}
	if len(doc.Content) == 0 {
		return nil // empty file
	}
	values := map[string]string{}
	if err := flatten("", doc.Content[0], values); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for k, raw := range values {
		l.values[k] = value{raw, path}
	}
	return nil
}

// discover returns the config file of the first directory that contains one
// of DefaultNames with content; empty files count as absent. Both names in
// that directory is an error, so a wrong file is never loaded by accident;
// later directories are not consulted.
func discover(dirs []string) (string, error) {
	for _, dir := range dirs {
		var found []string
		for _, name := range DefaultNames {
			p := filepath.Join(dir, name)
			if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
				found = append(found, p)
			}
		}
		switch len(found) {
		case 0:
			continue
		case 1:
			return found[0], nil
		default:
			return "", fmt.Errorf("%s: %w", dir, ErrAmbiguous)
		}
	}
	return "", nil
}

// flatten maps nested mappings to dotted keys. Scalars keep their raw text;
// sequences of scalars are joined with "," for slice flags; null means "not
// set".
func flatten(prefix string, n *yaml.Node, out map[string]string) error {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if prefix != "" {
				k = prefix + "." + k
			}
			if err := flatten(k, n.Content[i+1], out); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if prefix == "" {
			return fmt.Errorf("line %d: %w: top level must be a mapping", n.Line, ErrShape)
		}
		if n.Tag != "!!null" {
			out[prefix] = n.Value
		}
	case yaml.SequenceNode:
		items := make([]string, 0, len(n.Content))
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: %w: %s must be a list of scalars", c.Line, ErrShape, prefix)
			}
			items = append(items, c.Value)
		}
		out[prefix] = strings.Join(items, ",")
	default:
		return fmt.Errorf("line %d: %w at %s", n.Line, ErrShape, prefix)
	}
	return nil
}

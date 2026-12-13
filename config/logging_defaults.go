// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package config

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnsureUserLoggingDefaults adds missing logging settings to the active user config.
func EnsureUserLoggingDefaults(activePath string, defaults ConfigLogging) error {
	if activePath == "" {
		return nil
	}
	userPath, err := GetConfigPath(false)
	if err != nil {
		return err
	}
	activePath, err = filepath.Abs(activePath)
	if err != nil {
		return err
	}
	userPath, err = filepath.Abs(userPath)
	if err != nil {
		return err
	}
	samePath := activePath == userPath
	if runtime.GOOS == "windows" {
		samePath = strings.EqualFold(activePath, userPath)
	}
	if !samePath {
		return nil
	}

	info, err := os.Lstat(userPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("user config is not a regular file")
	}
	original, err := os.ReadFile(userPath)
	if err != nil {
		return err
	}
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(original))
	if err := decoder.Decode(&document); err != nil {
		return err
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return fmt.Errorf("cannot safely update a multi-document user config")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("user config must be a mapping")
	}
	root := document.Content[0]
	var section *yaml.Node
	rootMerge := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i].Value
		if key == "<<" {
			rootMerge = true
		}
		if strings.EqualFold(key, "logging") {
			section = root.Content[i+1]
		}
	}
	if section == nil {
		if rootMerge {
			return fmt.Errorf("cannot safely update merged user config")
		}
		section = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "logging"}, section)
	} else if section.Kind == yaml.ScalarNode && section.Tag == "!!null" {
		section.Kind, section.Tag, section.Value = yaml.MappingNode, "!!map", ""
	} else if section.Kind != yaml.MappingNode {
		return fmt.Errorf("cannot safely update logging section")
	}

	existing := make(map[string]bool)
	for i := 0; i+1 < len(section.Content); i += 2 {
		existing[strings.ToLower(section.Content[i].Value)] = true
	}
	settings := []struct {
		key, value, tag string
	}{
		{"path", defaults.Path, "!!str"},
		{"level", defaults.Level, "!!str"},
		{"retention_days", strconv.Itoa(defaults.RetentionDays), "!!int"},
	}
	changed := false
	for _, setting := range settings {
		if existing[setting.key] {
			continue
		}
		if existing["<<"] {
			return fmt.Errorf("cannot safely update merged logging settings")
		}
		section.Content = append(section.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: setting.key},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: setting.tag, Value: setting.value})
		changed = true
	}
	if !changed {
		return nil
	}
	updated, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(userPath), ".keymaster-config-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if err := temp.Chmod(info.Mode().Perm()); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(updated); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	current, err := os.ReadFile(userPath)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, original) {
		return fmt.Errorf("user config changed during update")
	}
	return os.Rename(temp.Name(), userPath)
}

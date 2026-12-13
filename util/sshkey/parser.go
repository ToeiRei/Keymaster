// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package sshkey provides utilities for parsing and validating SSH key data.
// It includes functions to parse authorized_keys lines, extract Keymaster-specific
// metadata, and check for weak cryptographic algorithms.
package sshkey

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Parse splits a raw public key string (like one from an authorized_keys file)
// into its three core components: algorithm, key data, and comment.
// It correctly handles leading options in the line (e.g., from="...",command="...").
// The key itself is decoded, so any type golang.org/x/crypto/ssh knows is accepted.
func Parse(rawKey string) (algorithm, keyData, comment string, err error) {
	line := strings.TrimSpace(rawKey)
	if line == "" {
		err = fmt.Errorf("empty line")
		return
	}
	if strings.ContainsAny(line, "\r\n") {
		err = fmt.Errorf("expected a single key line")
		return
	}

	pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		err = fmt.Errorf("invalid public key: %w", err)
		return
	}

	return pub.Type(), base64.StdEncoding.EncodeToString(pub.Marshal()), comment, nil
}

// ParseSerial extracts the Keymaster serial number from the header comment line
// of a Keymaster-managed authorized_keys file.
func ParseSerial(line string) (int, error) {
	// Expected format: # Keymaster Managed Keys (Serial: 123)
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "# Keymaster Managed Keys") {
		return 0, fmt.Errorf("not a keymaster managed keys header line")
	}

	re := regexp.MustCompile(`Serial: (\d+)`)
	matches := re.FindStringSubmatch(line)
	if len(matches) < 2 {
		return 0, fmt.Errorf("serial number not found in comment")
	}

	serial, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, fmt.Errorf("failed to parse serial number '%s': %w", matches[1], err)
	}
	return serial, nil
}

// CheckHostKeyAlgorithm inspects the public key's algorithm and returns a warning
// message if the algorithm is considered weak or deprecated.
func CheckHostKeyAlgorithm(key ssh.PublicKey) string {
	keyType := key.Type()
	switch keyType {
	case "ssh-dss":
		return "SECURITY WARNING: Host key uses deprecated and insecure ssh-dss (DSA) algorithm."
	case ssh.KeyAlgoRSA:
		return "SECURITY WARNING: Host key uses ssh-rsa, which is disabled by default in modern OpenSSH. Consider upgrading the host's keys."
	default:
		return ""
	}
}

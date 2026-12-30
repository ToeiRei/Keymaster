// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file records what a target said about itself the last time Keymaster
// logged in.
package ssh

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// maxServerVersionLen is the longest identification string RFC 4253 section
// 4.2 allows, including the line ending.
const maxServerVersionLen = 255

// maxKeyTypeLen bounds a stored key type name; the longest one in use,
// "webauthn-sk-ecdsa-sha2-nistp256@openssh.com", has 43 characters.
const maxKeyTypeLen = 64

// now is the clock, a seam for tests.
var now = time.Now

// lastSeen is what a target reported the last time Keymaster logged in to it.
// It is advice: nothing in it is needed to reach the target, so a value that
// does not parse is dropped instead of failing the cache.
type lastSeen struct {
	// At is when the login happened, in UTC.
	At time.Time `json:"at"`
	// Addr is the address that was reached. The cache outlives an edit of the
	// account's host, so a reader must ignore an entry for another address.
	Addr string `json:"addr"`
	// ServerVersion is the identification string of the SSH server, such as
	// "SSH-2.0-OpenSSH_9.6". Empty if the server sent none that can be stored.
	ServerVersion string `json:"server_version,omitempty"`
	// AuthKeyType is the type of the system key that logged in, which the
	// target therefore accepts. Empty if another credential was used.
	AuthKeyType string `json:"auth_key_type,omitempty"`
	// SigAlgs is the server-sig-algs list (RFC 8308), comma separated; kept
	// while the server version stays the same.
	SigAlgs string `json:"sig_algs,omitempty"`
	// Probe is what the last host test found; later logins keep it while the
	// server reports the same version.
	Probe *probeResult `json:"probe,omitempty"`
	// KeySources is where else the server takes keys from.
	KeySources *keySources `json:"key_sources,omitempty"`
}

// probeResult is what a host test found, see [Connector.ProbeHost]. Key types
// are stored by the names the user picks them by, comma separated.
type probeResult struct {
	// At is when the test ran, in UTC.
	At time.Time `json:"at"`
	// Accepted logged in, the system key's type among them; Refused did not;
	// NotListed were left out by the server's server-sig-algs and not tried.
	Accepted  string `json:"accepted,omitempty"`
	Refused   string `json:"refused,omitempty"`
	NotListed string `json:"not_listed,omitempty"`
	// Restriction and SFTPServerPath are the strongest key line that worked;
	// Restriction is empty if none did.
	Restriction    string `json:"restriction,omitempty"`
	SFTPServerPath string `json:"sftp_server_path,omitempty"`
}

// restrictWith records h as the strongest line that works.
func (p *probeResult) restrictWith(h hardening) {
	p.Restriction, p.SFTPServerPath = h.profile(), h.SFTPServerPath
}

// restriction returns the strongest line that worked, false if none did.
func (p *probeResult) restriction() (hardening, bool) {
	if p == nil || p.Restriction == "" {
		return hardening{}, false
	}
	return hardening{p.Restriction, p.SFTPServerPath}, true
}

// sanitized returns the result with what Keymaster does not know dropped, or
// nil if it has no time.
func (p *probeResult) sanitized() *probeResult {
	if p == nil || p.At.IsZero() {
		return nil
	}
	known := func(names string) string {
		return joinNames(slices.DeleteFunc(splitNames(names), func(name string) bool {
			return !slices.ContainsFunc(keyTypes, func(t keyType) bool { return t.name == name })
		}))
	}
	clean := &probeResult{At: p.At.UTC(), Accepted: known(p.Accepted), Refused: known(p.Refused), NotListed: known(p.NotListed)}
	if h, ok := p.restriction(); ok && h.validate() == nil {
		clean.restrictWith(h)
	}
	return clean
}

// maxSigAlgs bounds the stored server-sig-algs list, as the probe bounds what
// it reads; real servers send a dozen or two.
const maxSigAlgs = sigAlgsMaxNames

// UnmarshalJSON never fails: a malformed entry becomes the zero value, which
// [lastSeen.sanitized] drops.
func (s *lastSeen) UnmarshalJSON(raw []byte) error {
	type plain lastSeen
	var parsed plain
	if err := json.Unmarshal(raw, &parsed); err != nil {
		parsed = plain{}
	}
	*s = lastSeen(parsed)
	return nil
}

// sanitized returns the entry with everything removed that must not be shown
// or relied on, or nil if nothing usable is left.
func (s *lastSeen) sanitized() *lastSeen {
	if s == nil || s.At.IsZero() || s.Addr == "" || strings.ContainsFunc(s.Addr, unicode.IsControl) {
		return nil
	}
	return &lastSeen{
		At:            s.At.UTC(),
		Addr:          s.Addr,
		ServerVersion: cleanServerVersion(s.ServerVersion),
		AuthKeyType:   cleanKeyType(s.AuthKeyType),
		SigAlgs:       cleanSigAlgs(strings.Split(s.SigAlgs, ",")),
		Probe:         s.Probe.sanitized(),
		KeySources:    s.KeySources.sanitized(),
	}
}

// seen describes the target behind client as of now. authKeyType is the type
// of the system key that is known to have logged in, or empty.
func seen(addr string, client deployerClient, authKeyType string) *lastSeen {
	return &lastSeen{
		At:            now().UTC().Truncate(time.Second),
		Addr:          addr,
		ServerVersion: cleanServerVersion(client.ServerVersion()),
		AuthKeyType:   cleanKeyType(authKeyType),
	}
}

// listing records algs, the server-sig-algs list the target just sent.
func (s *lastSeen) listing(algs []string) *lastSeen {
	s.SigAlgs = cleanSigAlgs(algs)
	return s
}

// taking records where else the target takes keys from.
func (s *lastSeen) taking(sources *keySources) *lastSeen {
	s.KeySources = sources.sanitized()
	return s
}

// remembering fills in what prev has and s has not, if the server is the same.
func (s *lastSeen) remembering(prev *lastSeen) *lastSeen {
	if prev == nil || prev.Addr != s.Addr || prev.ServerVersion != s.ServerVersion {
		return s
	}
	if s.SigAlgs == "" {
		s.SigAlgs = prev.SigAlgs
	}
	if s.Probe == nil {
		s.Probe = prev.Probe
	}
	if s.KeySources == nil {
		s.KeySources = prev.KeySources
	} else if s.KeySources.broken && prev.KeySources != nil {
		known := *prev.KeySources
		known.Unclear = true
		s.KeySources = &known
	}
	return s
}

// sigAlgs returns the stored server-sig-algs list, nil if there is none.
func (s *lastSeen) sigAlgs() []string {
	if s == nil || s.SigAlgs == "" {
		return nil
	}
	return strings.Split(s.SigAlgs, ",")
}

// cleanSigAlgs joins algs if all are safe and within [maxSigAlgs], else "".
func cleanSigAlgs(algs []string) string {
	if len(algs) > maxSigAlgs {
		return ""
	}
	for _, alg := range algs {
		if alg == "" || cleanKeyType(alg) != alg {
			return ""
		}
	}
	return strings.Join(algs, ",")
}

// *[cache] implements [connector.HostDescriber]
var _ connector.HostDescriber = (*cache)(nil)

// UnusualServer names the server software if the target is known not to run
// OpenSSH.
func (c *cache) UnusualServer() string {
	if c.LastSeen == nil {
		return ""
	}
	software := serverSoftware(c.LastSeen.ServerVersion)
	if isOpenSSH(software) {
		return ""
	}
	return software
}

// Server splits the software of the last login into its name and version.
func (c *cache) Server() (string, string) {
	if c.LastSeen == nil {
		return "", ""
	}
	return splitSoftware(serverSoftware(c.LastSeen.ServerVersion))
}

// SeenAt is when the last login happened.
func (c *cache) SeenAt() time.Time {
	if c.LastSeen == nil {
		return time.Time{}
	}
	return c.LastSeen.At
}

// Findings flags weak key lines, logins without the system key and servers
// the connector supports only on a best effort basis.
func (c *cache) Findings(s connector.Secret) []connector.Finding {
	var found []connector.Finding
	add := func(code, detail string) { found = append(found, connector.Finding{code, detail}) }
	if account, ok := s.(*secret); ok && account != nil {
		if p := account.Hardening.profile(); p == profileRestricted || p == profilePlain {
			add(connector.FindingWeakKeyLine, p)
		}
	}
	last := c.LastSeen
	if last == nil {
		return found
	}
	if last.AuthKeyType == "" {
		add(connector.FindingForeignLogin, "")
	}
	if software := c.UnusualServer(); software != "" {
		add(connector.FindingUnusualServer, software)
		if last.Probe == nil {
			add(connector.FindingUntested, software)
		}
	}
	if _, ok := last.Probe.restriction(); last.Probe != nil && !ok {
		add(connector.FindingNothingWorks, "")
	}
	return append(found, last.KeySources.findings()...)
}

// softwareNames spells known server software, keyed by lower-case-dashed name.
var softwareNames = map[string]string{
	"openssh":  "OpenSSH",
	"pkix-ssh": "PKIX-SSH",
	"pkix":     "PKIX-SSH",
	"dropbear": "Dropbear",
	"tinyssh":  "TinySSH",
	"wolfssh":  "wolfSSH",
}

// splitSoftware splits "OpenSSH_10.0p2", "wolfSSHv1.4.12" or "PKIX_SSH[20.1]"
// into name and version.
func splitSoftware(software string) (string, string) {
	name, version := software, ""
	if i := strings.IndexByte(software, '['); i > 0 && strings.HasSuffix(software, "]") {
		name, version = software[:i], software[i+1:len(software)-1]
	} else if i := strings.IndexAny(software, "0123456789"); i > 0 {
		name, version = software[:i], software[i:]
		if n := len(name); n > 1 && name[n-1] == 'v' && name[n-2] != '_' && name[n-2] != '-' {
			name = name[:n-1]
		}
	}
	name = strings.TrimSpace(strings.ReplaceAll(strings.TrimRight(name, "_-"), "_", " "))
	if known, ok := softwareNames[strings.ToLower(strings.ReplaceAll(name, " ", "-"))]; ok {
		name = known
	}
	if name == "" {
		return "", ""
	}
	return name, version
}

// HostInfo lists the last login's facts and a key line suggestion if any.
func (c *cache) HostInfo(s connector.Secret) []connector.HostInfo {
	last := c.LastSeen
	if last == nil {
		return nil
	}
	info := func(key string, value fmt.Stringer) connector.HostInfo {
		return connector.HostInfo{i18n.Text("connector.ssh.info." + key), value}
	}
	infos := []connector.HostInfo{info("last_login", i18n.Text("connector.ssh.info.last_login_value", last.At.Format("2006-01-02 15:04 UTC"), last.Addr))}
	if last.ServerVersion != "" {
		infos = append(infos, info("server", i18n.RawText(last.ServerVersion)))
	}
	if last.AuthKeyType != "" {
		infos = append(infos, info("key_type", i18n.RawText(last.AuthKeyType)))
	}
	if algs := last.sigAlgs(); algs != nil {
		infos = append(infos, info("sig_algs", i18n.RawText(strings.Join(algs, ", "))))
	}
	if p := last.Probe; p != nil {
		infos = append(infos, info("tested", i18n.RawText(p.At.Format("2006-01-02 15:04 UTC"))))
		for _, names := range []struct{ key, names string }{{"tested_accepted", p.Accepted}, {"tested_refused", p.Refused}, {"tested_not_listed", p.NotListed}} {
			if names.names != "" {
				infos = append(infos, info(names.key, i18n.RawText(strings.Join(splitNames(names.names), ", "))))
			}
		}
		if h, ok := p.restriction(); ok {
			infos = append(infos, info("tested_restriction", i18n.RawText(h.describe())))
		} else {
			infos = append(infos, info("tested_restriction", i18n.Text("connector.ssh.info.tested_none")))
		}
	}
	infos = append(infos, last.KeySources.hostInfo()...)
	if account, ok := s.(*secret); ok && account != nil {
		if hint := hardeningHint(last, account.Hardening); hint != nil {
			infos = append(infos, info("hint", hint))
		}
	}
	return infos
}

// hardeningHint suggests a better line from the test or the family, nil if none.
func hardeningHint(last *lastSeen, current hardening) fmt.Stringer {
	same := func(h hardening) bool {
		return h.profile() == current.profile() && h.SFTPServerPath == current.SFTPServerPath
	}
	if tested, ok := last.Probe.restriction(); ok {
		if same(tested) {
			return nil
		}
		return i18n.Text("connector.ssh.info.hint_tested", tested.describe())
	}
	if last.ServerVersion == "" {
		return nil
	}
	suggested, known := hardeningFor(last.ServerVersion)
	switch {
	case !known:
		return i18n.Text("connector.ssh.info.hint_unknown")
	case !same(suggested):
		return i18n.Text("connector.ssh.info.hint_profile", serverSoftware(last.ServerVersion), suggested.describe())
	}
	return nil
}

// isOpenSSH tells whether software is OpenSSH or PKIX-SSH; unknown counts.
func isOpenSSH(software string) bool {
	if software == "" {
		return true
	}
	name, _ := splitSoftware(software)
	return strings.HasPrefix(name, "OpenSSH") || name == "PKIX-SSH"
}

// cleanServerVersion returns the identification string a server sent if it is
// safe to store and to show, and an empty string otherwise. The string comes
// from the remote host: only printable ASCII in the form RFC 4253 section 4.2
// prescribes is kept, so it cannot carry terminal control sequences.
func cleanServerVersion(version string) string {
	if len(version) > maxServerVersionLen || !strings.HasPrefix(version, "SSH-") {
		return ""
	}
	for i := 0; i < len(version); i++ {
		if version[i] < 0x20 || version[i] > 0x7e {
			return ""
		}
	}
	return version
}

// cleanKeyType returns name if it looks like a public key algorithm name, and
// an empty string otherwise.
func cleanKeyType(name string) string {
	if len(name) > maxKeyTypeLen {
		return ""
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '@', r == '_':
		default:
			return ""
		}
	}
	return name
}

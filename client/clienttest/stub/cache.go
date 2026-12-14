// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// cache is the fingerprint of what a target was last seen to hold.
type cache struct {
	Target string `json:"target"`
	Hash   string `json:"hash"`
}

// *[cache] implements [connector.Cache]
var _ connector.Cache = (*cache)(nil)

// rotating is the hash a rotation leaves behind: no deploy data matches it,
// so the account stays dirty until the next deploy.
const rotating = "rotating"

func (c *cache) Serialize() (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", i18n.WrapError(err, "errors.connector.serialize_cache")
	}
	return string(raw), nil
}

func (c *Connector) ParseCache(raw string) (connector.Cache, error) {
	parsed := &cache{}
	if strings.TrimSpace(raw) == "" {
		return parsed, nil
	}
	if err := json.Unmarshal([]byte(raw), parsed); err != nil {
		return nil, i18n.WrapError(err, "errors.connector.parse_cache")
	}
	return parsed, nil
}

func cacheOf(data connector.DeployData) (*cache, error) {
	if data.Cache == nil {
		return &cache{}, nil
	}
	parsed, ok := data.Cache.(*cache)
	if !ok {
		return nil, i18n.NewError("errors.connector.cache_type", fmt.Sprintf("%T", data.Cache))
	}
	return parsed, nil
}

func (c *Connector) VerifyOffline(ctx context.Context, data connector.DeployData) (bool, error) {
	cached, err := cacheOf(data)
	if err != nil {
		return false, err
	}
	s, err := secretOf(data)
	if err != nil {
		return false, err
	}
	return cached.Hash != "" && cached.Target == s.Target && cached.Hash == fingerprint(data.Records, data.SystemKeySerial, s.Gen), nil
}

// fingerprint identifies a target's content regardless of record order, which
// the client does not promise.
func fingerprint(records []connector.DeployRecord, serial, gen int) string {
	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = recordLine(r)
	}
	slices.Sort(lines)
	sum := sha256.Sum256(fmt.Appendf(nil, "serial:%d\ngen:%d\n%s", serial, gen, strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

func recordLine(r connector.DeployRecord) string {
	expires := "never"
	if !r.ExpiresAt.IsZero() {
		expires = r.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%s %s %q global=%t expires=%s", r.Algorithm, r.Data, r.Comment, r.IsGlobal, expires)
}

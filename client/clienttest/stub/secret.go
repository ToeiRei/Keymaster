// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// WorldPrefix begins the name of every world a scenario runs in.
const WorldPrefix = "clienttest-world-"

// secret names the world and target it logs in to, and the generation of the
// system key it holds.
type secret struct {
	World  string `json:"world"`
	Target string `json:"target"`
	Gen    int    `json:"gen"`
}

// *[secret] implements [connector.Secret]
var _ connector.Secret = (*secret)(nil)

func (s *secret) Serialize() (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", i18n.WrapError(err, "errors.connector.serialize_secret")
	}
	return string(raw), nil
}

// Fields has the world as the credential: WorldPrefix shows where it leaks.
func (s *secret) Fields() []connector.SecretField {
	return []connector.SecretField{
		{Key: "world", Label: i18n.RawText("world"), Value: s.World, Sensitive: true},
		{Key: "target", Label: i18n.RawText("target"), Value: s.Target},
		{Key: "gen", Label: i18n.RawText("gen"), Value: strconv.Itoa(s.Gen)},
	}
}

// *[secret] implements [connector.KeyCompared]
var _ connector.KeyCompared = (*secret)(nil)

// SameKey implements [connector.KeyCompared].
func (s *secret) SameKey(other connector.Secret) bool {
	o, ok := other.(*secret)
	return ok && s.Gen == o.Gen
}

func (s *secret) String() string { return "[SECRET]" }

// SecretValues are the values CreateAccount takes for an account of the stub
// on target in world, holding the system key of generation gen.
func SecretValues(world, target string, gen int) map[string]string {
	return map[string]string{"world": world, "target": target, "gen": strconv.Itoa(gen)}
}

func (c *Connector) SecretFields() []connector.SecretField {
	return (&secret{}).Fields()
}

func (c *Connector) ParseSecret(raw string) (connector.Secret, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, i18n.WrapError(errors.New("stub: empty secret"), "errors.connector.parse_secret")
	}
	parsed := &secret{}
	if err := json.Unmarshal([]byte(raw), parsed); err != nil {
		return nil, i18n.WrapError(err, "errors.connector.parse_secret")
	}
	return parsed, nil
}

func (c *Connector) ParseSecretFromValues(values map[string]string) (connector.Secret, error) {
	gen := 0
	if raw := strings.TrimSpace(values["gen"]); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return nil, i18n.WrapError(err, "errors.connector.parse_secret")
		}
		gen = parsed
	}
	return &secret{strings.TrimSpace(values["world"]), strings.TrimSpace(values["target"]), gen}, nil
}

func secretOf(data connector.DeployData) (*secret, error) {
	parsed, ok := data.Secret.(*secret)
	if !ok {
		return nil, i18n.NewError("errors.connector.secret_type", fmt.Sprintf("%T", data.Secret))
	}
	return parsed, nil
}

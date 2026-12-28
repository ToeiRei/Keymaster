package browserview

import (
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

type Operation struct {
	Action    string
	Key       client.NewPublicKey
	KeyID     client.PublicKeyId
	KeyIDs    []client.PublicKeyId
	Rule      client.Rule
	RuleID    client.RuleId
	RuleIDs   []client.RuleId
	ExpiresAt time.Time
	AccountID client.AccountId
}

type Result struct {
	Key  client.PublicKey
	Rule client.Rule
}

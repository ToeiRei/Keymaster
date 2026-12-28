// Package browserview defines the data exposed by the read-only backup preview.
package browserview

import "github.com/toeirei/keymaster/v2/client"

type Account struct {
	ID            client.AccountId `json:"id"`
	Username      string           `json:"username"`
	Host          string           `json:"host"`
	Port          int              `json:"port"`
	Description   string           `json:"description"`
	Connector     string           `json:"connector"`
	Active        bool             `json:"active"`
	Tags          []string         `json:"tags"`
	UnusualServer string           `json:"unusual_server,omitempty"`
}

func AccountView(a client.Account) Account {
	return Account{
		ID: a.Id, Username: a.Username, Host: a.Host, Port: a.Port,
		Description: a.Description, Connector: a.Connector, Active: a.IsActive,
		Tags: a.Tags, UnusualServer: a.UnusualServer,
	}
}

func (a Account) ClientAccount() client.Account {
	return client.Account{
		Id: a.ID, Username: a.Username, Host: a.Host, Port: a.Port,
		Description: a.Description, Connector: a.Connector, IsActive: a.Active,
		Tags: a.Tags, UnusualServer: a.UnusualServer,
	}
}

type Snapshot struct {
	Source   string                 `json:"source"`
	Accounts []Account              `json:"accounts"`
	Dirty    []client.AccountId     `json:"dirty_account_ids"`
	Keys     []client.PublicKey     `json:"public_keys"`
	Rules    []client.Rule          `json:"rules"`
	Tags     []client.Tag           `json:"tags"`
	Servers  []client.Server        `json:"servers"`
	Health   []client.AccountHealth `json:"account_health"`
	Audit    []client.AuditLog      `json:"recent_audit"`
}

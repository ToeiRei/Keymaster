package database

import (
	"context"
	"fmt"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

type WebStatus struct {
	client  client.Client
	loading bool
	status  string
	err     error
}

func NewWebStatus(c client.Client) *WebStatus { return &WebStatus{client: c} }

func (p *WebStatus) Refresh(w *gg.Window) {
	p.loading = true
	kit.Load(w, func(ctx context.Context) (string, error) {
		accounts, err := p.client.ListAccounts(ctx)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Connected to production SQLite · %d accounts", len(accounts)), nil
	}, func(_ *gg.Window, status string, err error) {
		p.loading, p.status, p.err = false, status, err
	})
}

func (p *WebStatus) View(w *gg.Window) gg.View {
	if p.status == "" && !p.loading && p.err == nil {
		p.Refresh(w)
	}
	status := p.status
	if p.loading {
		status = "Checking the database connection…"
	}
	if p.err != nil {
		status = p.err.Error()
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, MaxWidth: 640, Padding: gg.NoPadding, Spacing: gg.SpacingMedium,
		Content: []gg.View{
			kit.Card("Production database", kit.Wrapped(status),
				kit.Wrapped("Encrypted backups run through the scheduled Keymaster backup service. Use the server recovery runbook for backup restore and database migration.")),
			kit.Button("web_database_refresh", "Refresh", p.Refresh),
		},
	})
}

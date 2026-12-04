package database

import (
	"context"
	"encoding/json"
	"time"
)

type AgentInventory struct {
	CollectedAt time.Time       `json:"collected_at"`
	ReceivedAt  time.Time       `json:"received_at"`
	Report      json.RawMessage `json:"report"`
}

func (db *Database) GetAgentInventory(ctx context.Context, agentID, tenantID string, viewerID *string) (AgentInventory, error) {
	query := `
		SELECT i.collected_at, i.received_at, i.report
		FROM agent_inventory i JOIN agents a
		  ON a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
		WHERE i.agent_id = (` + visibleAgentQuery + `)
	`
	var inventory AgentInventory
	err := db.Pool.QueryRow(ctx, query, agentID, tenantID, viewerID).Scan(
		&inventory.CollectedAt, &inventory.ReceivedAt, &inventory.Report,
	)
	return inventory, err
}

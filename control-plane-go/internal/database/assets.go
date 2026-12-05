package database

import (
	"context"
	"encoding/json"
)

type AgentAssetGraph struct {
	AgentID       string          `json:"agent_id"`
	Assets        json.RawMessage `json:"assets"`
	Relationships json.RawMessage `json:"relationships"`
}

const scopedAgentInventoryQuery = `
	SELECT i.agent_id, i.tenant_id, i.organization_id
	FROM agent_inventory i JOIN agents a
	  ON a.id = i.agent_id AND a.tenant_id = i.tenant_id AND a.organization_id = i.organization_id
	WHERE i.agent_id = (` + visibleAgentQuery + `)
`

func (db *Database) GetAgentAssets(ctx context.Context, agentID, tenantID string, viewerID *string) (AgentAssetGraph, error) {
	query := `
		WITH scoped AS (` + scopedAgentInventoryQuery + `
		), active AS (
			SELECT a.id, a.provider, a.kind, a.external_id, a.name, a.attributes, a.observed_at, a.received_at
			FROM inventory_assets a JOIN scoped s USING (agent_id, tenant_id, organization_id)
			WHERE a.retired_at IS NULL
		), edges AS (
			SELECT r.source_id, r.target_id, r.kind
			FROM inventory_relationships r JOIN scoped s USING (agent_id, tenant_id, organization_id)
			JOIN active source ON source.id = r.source_id
			JOIN active target ON target.id = r.target_id
		)
		SELECT agent_id,
			COALESCE((SELECT jsonb_agg(to_jsonb(a) ORDER BY kind, name, external_id) FROM active a), '[]'),
			COALESCE((SELECT jsonb_agg(to_jsonb(e) ORDER BY kind, source_id, target_id) FROM edges e), '[]')
		FROM scoped
	`
	var graph AgentAssetGraph
	err := db.Pool.QueryRow(ctx, query, agentID, tenantID, viewerID).Scan(
		&graph.AgentID, &graph.Assets, &graph.Relationships,
	)
	return graph, err
}

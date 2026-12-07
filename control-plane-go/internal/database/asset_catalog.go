package database

import (
	"context"
	"time"
)

type AssetCatalogPosition struct {
	ObservedAt time.Time
	ID         string
}

type AssetCatalogFilter struct {
	OrganizationID *string
	AgentID        *string
	Kind           string
	Search         string
	Observation    string
	Before         *AssetCatalogPosition
	Limit          int
}

type AssetCatalogItem struct {
	ID                       string    `json:"id"`
	Name                     string    `json:"name"`
	Kind                     string    `json:"kind"`
	Provider                 string    `json:"provider"`
	AgentID                  string    `json:"agent_id"`
	AgentHostname            string    `json:"agent_hostname"`
	OrganizationID           string    `json:"organization_id"`
	OrganizationName         string    `json:"organization_name"`
	ObservedAt               time.Time `json:"observed_at"`
	ReceivedAt               time.Time `json:"received_at"`
	ObservedInLatestSnapshot bool      `json:"observed_in_latest_snapshot"`
}

func (db *Database) ListAssetCatalog(ctx context.Context, tenantID string, viewerID *string, filter AssetCatalogFilter) ([]AssetCatalogItem, error) {
	var beforeTime *time.Time
	var beforeID *string
	if filter.Before != nil {
		beforeTime = &filter.Before.ObservedAt
		beforeID = &filter.Before.ID
	}
	query := `
		SELECT v.id, v.name, v.kind, v.provider, a.id, a.hostname, o.id, o.name, v.observed_at, v.received_at,
		       v.observed_at = i.collected_at
		FROM inventory_assets v
		` + activeAssetScopeJoins + `
		WHERE v.retired_at IS NULL AND v.tenant_id = $2
		  AND ($1::uuid IS NULL OR v.organization_id = $1)
		  AND ($4::uuid IS NULL OR v.agent_id = $4)
		  AND ($5::text = '' OR v.kind = $5)
		  AND ($6::text = '' OR strpos(lower(v.name), lower($6)) > 0 OR strpos(lower(a.hostname), lower($6)) > 0)
		  AND ($7::timestamptz IS NULL OR (v.observed_at, v.id) < ($7, $8::uuid))
		  AND ($10::text = '' OR ($10 = 'latest' AND v.observed_at = i.collected_at)
		       OR ($10 = 'earlier' AND v.observed_at <> i.collected_at))
		  AND ` + visibleAgentScope + `
		ORDER BY v.observed_at DESC, v.id DESC
		LIMIT $9
	`
	rows, err := db.Pool.Query(ctx, query, filter.OrganizationID, tenantID, viewerID, filter.AgentID,
		filter.Kind, filter.Search, beforeTime, beforeID, filter.Limit, filter.Observation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assets := make([]AssetCatalogItem, 0)
	for rows.Next() {
		var asset AssetCatalogItem
		if err := rows.Scan(&asset.ID, &asset.Name, &asset.Kind, &asset.Provider, &asset.AgentID,
			&asset.AgentHostname, &asset.OrganizationID, &asset.OrganizationName, &asset.ObservedAt, &asset.ReceivedAt,
			&asset.ObservedInLatestSnapshot); err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	return assets, rows.Err()
}

const activeAssetScopeJoins = `
		JOIN agents a ON a.id = v.agent_id AND a.tenant_id = v.tenant_id AND a.organization_id = v.organization_id
		JOIN agent_inventory i ON i.agent_id = v.agent_id
		  AND i.tenant_id = v.tenant_id AND i.organization_id = v.organization_id
		JOIN organizations o ON o.id = v.organization_id AND o.tenant_id = v.tenant_id
`

package database

import (
	"context"
	"encoding/json"
	"time"
)

const AssetRelationshipPageSize = 50

type AssetDetail struct {
	AssetCatalogItem
	ExternalID               json.RawMessage     `json:"external_id"`
	Attributes               json.RawMessage     `json:"attributes"`
	LatestSnapshotAt         time.Time           `json:"latest_snapshot_at"`
	ObservedInLatestSnapshot bool                `json:"observed_in_latest_snapshot"`
	HasTrivySBOM             bool                `json:"has_trivy_sbom"`
	HasTrivyReport           bool                `json:"has_trivy_report"`
	HasTrivyHostReport       bool                `json:"has_trivy_host_report"`
	Relationships            []AssetRelationship `json:"relationships"`
	RelationshipTotal        int64               `json:"relationship_total"`
	RelationshipPage         int64               `json:"relationship_page"`
	RelationshipPageSize     int                 `json:"relationship_page_size"`
}

type AssetRelationship struct {
	Kind      string `json:"kind"`
	Direction string `json:"direction"`
	PeerID    string `json:"peer_id"`
	PeerName  string `json:"peer_name"`
	PeerKind  string `json:"peer_kind"`
}

func (db *Database) GetAssetDetail(ctx context.Context, id, tenantID string, viewerID *string, page int64) (AssetDetail, error) {
	query := `
		WITH selected AS (
			SELECT v.id, v.name, v.kind, v.provider, a.id AS agent_id, a.hostname,
			       o.id AS organization_id, o.name AS organization_name, v.observed_at, v.received_at,
			       v.external_id, v.attributes, i.collected_at AS latest_snapshot_at
			FROM inventory_assets v
			` + activeAssetScopeJoins + `
			WHERE v.id = $1 AND v.retired_at IS NULL AND ` + visibleAgentScope + `
		), related AS MATERIALIZED (
			SELECT link.kind, link.direction, peer.id AS peer_id, peer.name AS peer_name, peer.kind AS peer_kind
			FROM selected asset
			CROSS JOIN LATERAL (
				SELECT r.kind, 'outgoing' AS direction, r.target_id AS peer_id
				FROM inventory_relationships r WHERE r.source_id = asset.id
				UNION ALL
				SELECT r.kind, 'incoming' AS direction, r.source_id AS peer_id
				FROM inventory_relationships r WHERE r.target_id = asset.id
			) link
			JOIN inventory_assets peer ON peer.id = link.peer_id
			  AND peer.agent_id = asset.agent_id AND peer.organization_id = asset.organization_id
			  AND peer.tenant_id = $2 AND peer.retired_at IS NULL
		), page AS (
			SELECT * FROM related ORDER BY kind, direction, peer_name, peer_id
			LIMIT $4 OFFSET $5
		)
		SELECT id, name, kind, provider, agent_id, hostname, organization_id, organization_name, observed_at, received_at,
		       external_id, attributes, latest_snapshot_at, observed_at = latest_snapshot_at,
		       EXISTS (SELECT 1 FROM trivy_image_scans s WHERE s.asset_id = selected.id),
		       EXISTS (SELECT 1 FROM trivy_image_sboms s WHERE s.asset_id = selected.id),
		       EXISTS (SELECT 1 FROM trivy_host_scans s WHERE s.asset_id = selected.id),
		       COALESCE((SELECT jsonb_agg(to_jsonb(p) ORDER BY kind, direction, peer_name, peer_id) FROM page p), '[]'),
		       (SELECT count(*) FROM related)
		FROM selected
	`
	asset := AssetDetail{RelationshipPage: page, RelationshipPageSize: AssetRelationshipPageSize}
	err := db.Pool.QueryRow(ctx, query, id, tenantID, viewerID, AssetRelationshipPageSize, (page-1)*AssetRelationshipPageSize).Scan(
		&asset.ID, &asset.Name, &asset.Kind, &asset.Provider, &asset.AgentID, &asset.AgentHostname,
		&asset.OrganizationID, &asset.OrganizationName, &asset.ObservedAt, &asset.ReceivedAt,
		&asset.ExternalID, &asset.Attributes, &asset.LatestSnapshotAt, &asset.ObservedInLatestSnapshot,
		&asset.HasTrivyReport, &asset.HasTrivySBOM, &asset.HasTrivyHostReport, &asset.Relationships, &asset.RelationshipTotal,
	)
	return asset, err
}

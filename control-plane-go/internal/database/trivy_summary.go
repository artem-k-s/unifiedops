package database

import (
	"context"
	"time"
)

type TrivySummary struct {
	ImageAssets   int64                  `json:"image_assets"`
	ScannedImages int64                  `json:"scanned_images"`
	Severity      TrivySeverityCounts    `json:"severity_counts"`
	Findings      []TrivyPriorityFinding `json:"priority_findings"`
}

type TrivySeverityCounts struct {
	Critical int64 `json:"critical"`
	High     int64 `json:"high"`
	Medium   int64 `json:"medium"`
	Low      int64 `json:"low"`
	Unknown  int64 `json:"unknown"`
}

type TrivyPriorityFinding struct {
	AssetID          string    `json:"asset_id"`
	AgentID          string    `json:"agent_id"`
	ImageName        string    `json:"image_name"`
	ImageDigest      string    `json:"image_digest"`
	ImportedAt       time.Time `json:"imported_at"`
	VulnerabilityID  string    `json:"vulnerability_id"`
	Package          string    `json:"package"`
	InstalledVersion string    `json:"installed_version"`
	FixedVersion     *string   `json:"fixed_version"`
	Severity         string    `json:"severity"`
	Ecosystem        *string   `json:"ecosystem"`
}

func (db *Database) GetTrivySummary(ctx context.Context, tenantID string, orgID, viewerID *string) (TrivySummary, error) {
	query := `
		WITH visible_images AS (
			SELECT v.id, v.agent_id, v.name
			FROM inventory_assets v
			JOIN agents a ON a.id = v.agent_id AND a.tenant_id = v.tenant_id AND a.organization_id = v.organization_id
			JOIN agent_inventory i ON i.agent_id = v.agent_id
			  AND i.tenant_id = v.tenant_id AND i.organization_id = v.organization_id
			WHERE v.provider = 'docker' AND v.kind = 'docker_image' AND v.retired_at IS NULL
			  AND ($1::uuid IS NULL OR a.organization_id = $1) AND ` + visibleAgentScope + `
		), scans AS (
			SELECT v.id AS asset_id, v.agent_id, v.name AS image_name, s.image_digest, s.imported_at, s.findings
			FROM visible_images v JOIN trivy_image_scans s ON s.asset_id = v.id
		), findings AS (
			SELECT s.asset_id, s.agent_id, s.image_name, s.image_digest, s.imported_at,
			       f.vulnerability_id, f.package, f.installed_version, f.fixed_version, f.severity, f.ecosystem,
			       CASE f.severity WHEN 'CRITICAL' THEN 0 WHEN 'HIGH' THEN 1
			           WHEN 'MEDIUM' THEN 2 WHEN 'LOW' THEN 3 ELSE 4 END AS rank
			FROM scans s
			CROSS JOIN LATERAL jsonb_to_recordset(s.findings) AS f(
				vulnerability_id TEXT, package TEXT, installed_version TEXT, fixed_version TEXT,
				severity TEXT, ecosystem TEXT
			)
		), priority AS (
			SELECT * FROM findings ORDER BY rank, fixed_version IS NULL, imported_at DESC,
				asset_id, vulnerability_id, package, installed_version, fixed_version, ecosystem
			LIMIT 50
		)
		SELECT
			(SELECT count(*) FROM visible_images),
			(SELECT count(*) FROM scans),
			(SELECT jsonb_build_object(
				'critical', count(*) FILTER (WHERE rank = 0),
				'high', count(*) FILTER (WHERE rank = 1),
				'medium', count(*) FILTER (WHERE rank = 2),
				'low', count(*) FILTER (WHERE rank = 3),
				'unknown', count(*) FILTER (WHERE rank = 4)
			) FROM findings),
			COALESCE((SELECT jsonb_agg(to_jsonb(p) - 'rank' ORDER BY rank, fixed_version IS NULL,
				imported_at DESC, asset_id, vulnerability_id, package, installed_version, fixed_version, ecosystem)
				FROM priority p), '[]')
	`
	var summary TrivySummary
	err := db.Pool.QueryRow(ctx, query, orgID, tenantID, viewerID).Scan(
		&summary.ImageAssets, &summary.ScannedImages, &summary.Severity, &summary.Findings,
	)
	return summary, err
}

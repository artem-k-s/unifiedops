package database

import (
	"context"
	"time"
)

type TrivySummary struct {
	ImageAssets      int64                  `json:"image_assets"`
	ScannedImages    int64                  `json:"scanned_images"`
	ExceptedFindings int64                  `json:"excepted_findings"`
	Severity         TrivySeverityCounts    `json:"severity_counts"`
	Findings         []TrivyPriorityFinding `json:"priority_findings"`
}

type TrivySeverityCounts struct {
	Critical int64 `json:"critical"`
	High     int64 `json:"high"`
	Medium   int64 `json:"medium"`
	Low      int64 `json:"low"`
	Unknown  int64 `json:"unknown"`
}

type TrivyPriorityFinding struct {
	AssetID          string     `json:"asset_id"`
	AgentID          string     `json:"agent_id"`
	ImageName        string     `json:"image_name"`
	ImageDigest      string     `json:"image_digest"`
	ImportedAt       time.Time  `json:"imported_at"`
	FindingID        string     `json:"finding_id"`
	VulnerabilityID  string     `json:"vulnerability_id"`
	Package          string     `json:"package"`
	InstalledVersion string     `json:"installed_version"`
	FixedVersion     *string    `json:"fixed_version"`
	Severity         string     `json:"severity"`
	Class            *string    `json:"class"`
	Ecosystem        *string    `json:"ecosystem"`
	ExceptionID      *string    `json:"exception_id"`
	ExceptionExpires *time.Time `json:"exception_expires_at"`
}

const trivyFindingView = `
	SELECT s.asset_id, s.agent_id, s.image_name, s.image_digest, s.imported_at,
	       encode(` + trivyFindingFingerprint + `, 'hex') AS finding_id,
	       f.vulnerability_id, f.package, f.installed_version, f.fixed_version, f.severity, f.class, f.ecosystem,
	       e.id AS exception_id, e.expires_at AS exception_expires_at,
	       CASE f.severity WHEN 'CRITICAL' THEN 0 WHEN 'HIGH' THEN 1
	           WHEN 'MEDIUM' THEN 2 WHEN 'LOW' THEN 3 ELSE 4 END AS rank
	FROM scans s
	CROSS JOIN LATERAL jsonb_to_recordset(s.findings) AS f(` + trivyFindingColumns + `)
	LEFT JOIN LATERAL (` + activeTrivyExceptionLookup + `) e ON true
`

const trivyFindingOrder = `exception_id IS NOT NULL, rank, fixed_version IS NULL, imported_at DESC,
	asset_id, vulnerability_id, package, installed_version, fixed_version, class, ecosystem`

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
		), findings AS (` + trivyFindingView + `), priority AS (
			SELECT * FROM findings ORDER BY ` + trivyFindingOrder + ` LIMIT 50
		)
		SELECT
			(SELECT count(*) FROM visible_images),
			(SELECT count(*) FROM scans),
			(SELECT count(*) FROM findings WHERE exception_id IS NOT NULL),
			(SELECT jsonb_build_object(
				'critical', count(*) FILTER (WHERE rank = 0),
				'high', count(*) FILTER (WHERE rank = 1),
				'medium', count(*) FILTER (WHERE rank = 2),
				'low', count(*) FILTER (WHERE rank = 3),
				'unknown', count(*) FILTER (WHERE rank = 4)
			) FROM findings),
			COALESCE((SELECT jsonb_agg(to_jsonb(p) - 'rank' ORDER BY ` + trivyFindingOrder + `) FROM priority p), '[]')
	`
	var summary TrivySummary
	err := db.Pool.QueryRow(ctx, query, orgID, tenantID, viewerID).Scan(
		&summary.ImageAssets, &summary.ScannedImages, &summary.ExceptedFindings, &summary.Severity, &summary.Findings,
	)
	return summary, err
}

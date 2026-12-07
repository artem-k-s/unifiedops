package database

import (
	"context"
	"time"

	"github.com/ai-devops/control-plane/internal/security"
)

const ImageSoftwarePageSize = 25

type ImageSoftwarePage struct {
	AssetID      string                   `json:"asset_id"`
	AgentID      string                   `json:"agent_id"`
	Name         string                   `json:"name"`
	ImageDigest  string                   `json:"image_digest"`
	SpecVersion  string                   `json:"spec_version"`
	GeneratedAt  *time.Time               `json:"generated_at,omitempty"`
	ImportedAt   time.Time                `json:"imported_at"`
	ScanImported *time.Time               `json:"scan_imported_at,omitempty"`
	Total        int64                    `json:"component_count"`
	Filtered     int64                    `json:"filtered_count"`
	Page         int64                    `json:"page"`
	PageSize     int                      `json:"page_size"`
	Components   []ImageSoftwareComponent `json:"components"`
}

type ImageSoftwareComponent struct {
	security.SBOMComponent
	MatchingFindings int64 `json:"matching_findings"`
}

func (db *Database) GetImageSoftware(ctx context.Context, id, tenantID string, viewerID *string, search string, page int64) (ImageSoftwarePage, error) {
	query := `
		WITH reports AS MATERIALIZED (
			SELECT v.id, v.agent_id, v.name, sbom.image_digest, sbom.spec_version, sbom.generated_at,
			       sbom.imported_at, sbom.components, scan.imported_at AS scan_imported_at, scan.findings
			FROM inventory_assets v
			` + activeAssetScopeJoins + `
			JOIN trivy_image_sboms sbom ON sbom.asset_id = v.id
			LEFT JOIN trivy_image_scans scan ON scan.asset_id = v.id
			WHERE v.id = $1 AND v.provider = 'docker' AND v.kind = 'docker_image' AND v.retired_at IS NULL
			  AND ` + visibleAgentScope + `
		), filtered AS MATERIALIZED (
			SELECT c.*, n AS ordinal
			FROM reports
			CROSS JOIN LATERAL jsonb_array_elements(reports.components) WITH ORDINALITY AS item(component, n)
			CROSS JOIN LATERAL jsonb_to_record(item.component) AS c(
				type TEXT, name TEXT, version TEXT, "group" TEXT, purl TEXT, ecosystem TEXT, licenses JSONB
			)
			WHERE $4::text = '' OR strpos(lower(c.name), lower($4)) > 0
			  OR strpos(lower(c.version), lower($4)) > 0 OR strpos(lower(c.purl), lower($4)) > 0
		), findings AS (
			SELECT f.package, f.installed_version, f.ecosystem, count(DISTINCT f.vulnerability_id) AS matching_findings
			FROM reports CROSS JOIN LATERAL jsonb_to_recordset(reports.findings) AS f(
				package TEXT, installed_version TEXT, ecosystem TEXT, vulnerability_id TEXT
			)
			WHERE f.ecosystem <> ''
			GROUP BY f.package, f.installed_version, f.ecosystem
		), page AS (
			SELECT filtered.*, COALESCE(f.matching_findings, 0) AS matching_findings
			FROM filtered LEFT JOIN findings f ON f.package = filtered.name
			  AND f.installed_version = filtered.version AND f.ecosystem = filtered.ecosystem
			ORDER BY ordinal LIMIT $5 OFFSET $6
		)
		SELECT id, agent_id, name, image_digest, spec_version, generated_at, imported_at, scan_imported_at,
		       jsonb_array_length(reports.components), (SELECT count(*) FROM filtered),
		       COALESCE((SELECT jsonb_agg(to_jsonb(p) - 'ordinal' ORDER BY ordinal) FROM page p), '[]')
		FROM reports
	`
	result := ImageSoftwarePage{Page: page, PageSize: ImageSoftwarePageSize}
	err := db.Pool.QueryRow(ctx, query, id, tenantID, viewerID, search, ImageSoftwarePageSize,
		(page-1)*ImageSoftwarePageSize).Scan(&result.AssetID, &result.AgentID, &result.Name, &result.ImageDigest,
		&result.SpecVersion, &result.GeneratedAt, &result.ImportedAt, &result.ScanImported,
		&result.Total, &result.Filtered, &result.Components)
	return result, err
}

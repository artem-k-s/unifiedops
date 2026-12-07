package database

import "context"

const TrivyFixPageSize = 25

type TrivyFixCandidate struct {
	AssetID          string `json:"asset_id"`
	AssetName        string `json:"asset_name"`
	AssetKind        string `json:"asset_kind"`
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	Package          string `json:"package"`
	InstalledVersion string `json:"installed_version"`
	FixedVersion     string `json:"fixed_version"`
	Ecosystem        string `json:"ecosystem"`
	HighestSeverity  string `json:"highest_severity"`
	FindingCount     int64  `json:"finding_count"`
}

type TrivyFixPage struct {
	Page       int64               `json:"page"`
	PageSize   int                 `json:"page_size"`
	Total      int64               `json:"total"`
	Candidates []TrivyFixCandidate `json:"candidates"`
}

func (db *Database) ListTrivyFixCandidates(ctx context.Context, tenantID string, viewerID, orgID *string,
	kind, search string, page int64) (TrivyFixPage, error) {
	query := `
		WITH visible AS MATERIALIZED (
			SELECT v.id AS asset_id, v.name AS asset_name, v.kind AS asset_kind, v.agent_id, v.tenant_id,
			       o.id AS organization_id, o.name AS organization_name,
			       COALESCE(jsonb_typeof(i.report -> 'package_inventory') = 'object', false) AS has_package_inventory
			FROM inventory_assets v
			` + activeAssetScopeJoins + `
			WHERE v.retired_at IS NULL AND v.tenant_id = $2
			  AND ((v.provider = 'docker' AND v.kind = 'docker_image') OR (v.provider = 'agent' AND v.kind = 'host'))
			  AND ($1::uuid IS NULL OR v.organization_id = $1) AND ($4::text = '' OR v.kind = $4)
			  AND ` + visibleAgentScope + `
		), scans AS (
			SELECT v.asset_id, v.agent_id, v.asset_name AS image_name, scan.image_digest, scan.imported_at, scan.findings
			FROM visible v JOIN trivy_image_scans scan ON scan.asset_id = v.asset_id
			WHERE v.asset_kind = 'docker_image'
		), image_findings AS (
			` + trivyFindingView + `
			WHERE f.fixed_version IS NOT NULL AND btrim(f.fixed_version) <> '' AND e.id IS NULL
		), host_reports AS (
			SELECT v.*, scan.package_source, scan.package_fingerprint, scan.findings
			FROM visible v JOIN trivy_host_scans scan ON scan.asset_id = v.asset_id
			WHERE v.asset_kind = 'host' AND v.has_package_inventory
		), verified_hosts AS MATERIALIZED (
			SELECT t.asset_id, t.findings
			FROM host_reports t CROSS JOIN LATERAL (` + observedTrivyHostPackages + `) p
			WHERE sha256(convert_to(p.package_ids::text, 'UTF8')) = t.package_fingerprint
		), fixable AS (
			SELECT asset_id, vulnerability_id, package, installed_version, fixed_version, ecosystem, rank
			FROM image_findings
			UNION ALL
			SELECT h.asset_id, f.vulnerability_id, f.package, f.installed_version, f.fixed_version, f.ecosystem,
			       CASE f.severity WHEN 'CRITICAL' THEN 0 WHEN 'HIGH' THEN 1
			           WHEN 'MEDIUM' THEN 2 WHEN 'LOW' THEN 3 ELSE 4 END AS rank
			FROM verified_hosts h
			CROSS JOIN LATERAL jsonb_to_recordset(h.findings) AS f(` + trivyFindingColumns + `)
			WHERE f.fixed_version IS NOT NULL AND btrim(f.fixed_version) <> ''
		), grouped AS MATERIALIZED (
			SELECT v.asset_id, v.asset_name, v.asset_kind, v.organization_id, v.organization_name,
			       f.package, f.installed_version, btrim(f.fixed_version) AS fixed_version,
			       COALESCE(f.ecosystem, '') AS ecosystem,
			       count(DISTINCT f.vulnerability_id) AS finding_count, min(f.rank) AS highest_rank
			FROM visible v JOIN fixable f USING (asset_id)
			WHERE $5::text = '' OR strpos(lower(f.package), lower($5)) > 0 OR strpos(lower(v.asset_name), lower($5)) > 0
			GROUP BY v.asset_id, v.asset_name, v.asset_kind, v.organization_id, v.organization_name,
			         f.package, f.installed_version, btrim(f.fixed_version), COALESCE(f.ecosystem, '')
		), page AS (
			SELECT grouped.*, CASE highest_rank WHEN 0 THEN 'CRITICAL' WHEN 1 THEN 'HIGH'
			       WHEN 2 THEN 'MEDIUM' WHEN 3 THEN 'LOW' ELSE 'UNKNOWN' END AS highest_severity
			FROM grouped
			ORDER BY highest_rank, finding_count DESC, asset_id, package, installed_version, ecosystem, fixed_version
			LIMIT $6 OFFSET $7
		)
		SELECT (SELECT count(*) FROM grouped),
		       COALESCE((SELECT jsonb_agg(to_jsonb(p) - 'highest_rank' ORDER BY highest_rank, finding_count DESC,
		           asset_id, package, installed_version, ecosystem, fixed_version) FROM page p), '[]')
	`
	result := TrivyFixPage{Page: page, PageSize: TrivyFixPageSize}
	err := db.Pool.QueryRow(ctx, query, orgID, tenantID, viewerID, kind, search, TrivyFixPageSize,
		(page-1)*TrivyFixPageSize).Scan(&result.Total, &result.Candidates)
	return result, err
}

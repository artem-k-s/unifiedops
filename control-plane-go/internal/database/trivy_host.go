package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ai-devops/control-plane/internal/security"
	"github.com/jackc/pgx/v5"
)

const TrivyHostPageSize = 25

var ErrTrivyHostPackageMismatch = errors.New("Trivy report does not match the host package inventory")

type TrivyHostScanRecord struct {
	AssetID             string     `json:"asset_id"`
	AgentID             string     `json:"agent_id"`
	Hostname            string     `json:"hostname"`
	OSFamily            string     `json:"os_family"`
	OSVersion           string     `json:"os_version"`
	PackageSource       string     `json:"package_source"`
	PackageCount        int64      `json:"package_count"`
	FindingCount        int64      `json:"finding_count"`
	InventoryObservedAt time.Time  `json:"inventory_observed_at"`
	ScannedAt           *time.Time `json:"scanned_at,omitempty"`
	ImportedAt          time.Time  `json:"imported_at"`
	CurrentInventory    bool       `json:"matches_current_inventory"`
}

type TrivyHostFindingsPage struct {
	TrivyHostScanRecord
	Filtered int64              `json:"filtered_count"`
	Page     int64              `json:"page"`
	PageSize int                `json:"page_size"`
	Findings []security.Finding `json:"findings"`
}

const visibleTrivyHost = `
	SELECT v.id, a.id AS agent_id, a.tenant_id, a.organization_id, a.hostname, i.collected_at,
	       COALESCE(jsonb_typeof(i.report -> 'package_inventory') = 'object', false) AS has_package_inventory
	FROM inventory_assets v
	` + activeAssetScopeJoins + `
	WHERE v.id = $1 AND ($4::uuid IS NULL OR v.agent_id = $4)
	  AND v.provider = 'agent' AND v.kind = 'host' AND v.retired_at IS NULL
	  AND ` + visibleAgentScope

const observedTrivyHostPackages = `
	SELECT COALESCE(jsonb_agg(entry ORDER BY entry), '[]') AS package_ids
	FROM inventory_assets p
	CROSS JOIN LATERAL (
		VALUES (jsonb_build_array(p.external_id ->> 1, p.external_id ->> 3, COALESCE(p.external_id ->> 2, '')))
	) item(entry)
	WHERE p.agent_id = t.agent_id AND p.tenant_id = t.tenant_id AND p.organization_id = t.organization_id
	  AND p.provider = 'agent' AND p.kind = 'installed_package' AND p.retired_at IS NULL
	  AND p.external_id ->> 0 = t.package_source
`

func (db *Database) SaveTrivyHostScan(ctx context.Context, agentID, assetID string, actor *User,
	viewerID *string, scan security.TrivyHostScan) (TrivyHostScanRecord, error) {
	var record TrivyHostScanRecord
	packages, err := json.Marshal(scan.PackageIDs)
	if err != nil {
		return record, err
	}
	findings, err := json.Marshal(scan.Findings)
	if err != nil {
		return record, err
	}
	query := `
		WITH host AS (` + visibleTrivyHost + ` AND ` + trivyWriteScope + ` FOR SHARE OF v), target AS (
			SELECT host.*, $5::text AS package_source FROM host
		), evidence AS (
			SELECT jsonb_agg(pkg ORDER BY pkg) AS ids FROM jsonb_array_elements($6::jsonb) AS items(pkg)
		), verified AS (
			SELECT t.*, jsonb_array_length(p.package_ids) AS package_count,
			       sha256(convert_to(p.package_ids::text, 'UTF8')) AS package_fingerprint
			FROM target t CROSS JOIN LATERAL (` + observedTrivyHostPackages + `) p CROSS JOIN evidence
			WHERE t.has_package_inventory AND p.package_ids = evidence.ids
		), saved AS (
			INSERT INTO trivy_host_scans (
				asset_id, os_family, os_version, package_source, package_count, package_fingerprint,
				inventory_observed_at, scanned_at, imported_by, findings
			)
			SELECT id, $7, $8, package_source, package_count, package_fingerprint,
			       collected_at, $9, $10, $11 FROM verified
			ON CONFLICT (asset_id) DO UPDATE SET
				os_family = EXCLUDED.os_family, os_version = EXCLUDED.os_version,
				package_source = EXCLUDED.package_source, package_count = EXCLUDED.package_count,
				package_fingerprint = EXCLUDED.package_fingerprint, inventory_observed_at = EXCLUDED.inventory_observed_at,
				scanned_at = EXCLUDED.scanned_at, imported_at = NOW(), imported_by = EXCLUDED.imported_by,
				findings = EXCLUDED.findings
			RETURNING asset_id, os_family, os_version, package_source, package_count, inventory_observed_at,
				scanned_at, imported_at, jsonb_array_length(findings) AS finding_count
		), audited AS (
			INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
			                       resource_type, resource_id, action, status, message, metadata)
			SELECT 'system_event', $12, $10, t.agent_id, t.tenant_id, 'host', s.asset_id::text,
			       'import_trivy_host', 'success', 'Trivy host report matched the reported package set',
			       jsonb_build_object('package_source', s.package_source, 'package_count', s.package_count,
			                          'inventory_observed_at', s.inventory_observed_at)
			FROM saved s JOIN target t ON t.id = s.asset_id
		)
		SELECT EXISTS (SELECT 1 FROM target), COALESCE((SELECT to_jsonb(s) FROM (
			SELECT saved.*, t.agent_id, t.hostname, true AS matches_current_inventory
			FROM saved JOIN target t ON t.id = saved.asset_id
		) s), 'null')
	`
	var found bool
	var payload json.RawMessage
	err = db.Pool.QueryRow(ctx, query, assetID, actor.TenantID, viewerID, agentID, scan.PackageSource, packages,
		scan.OSFamily, scan.OSVersion, scan.ScannedAt, actor.ID, findings, actor.Username).Scan(&found, &payload)
	if err != nil {
		return record, err
	}
	if !found {
		return record, pgx.ErrNoRows
	}
	if string(payload) == "null" {
		return record, ErrTrivyHostPackageMismatch
	}
	err = json.Unmarshal(payload, &record)
	return record, err
}

func (db *Database) GetTrivyHostScan(ctx context.Context, assetID, tenantID string, viewerID, agentID *string,
	search string, page int64) (TrivyHostFindingsPage, error) {
	query := `
		WITH host AS (` + visibleTrivyHost + `), target AS (
			SELECT host.*, scan.os_family, scan.os_version, scan.package_source, scan.package_count, scan.package_fingerprint,
			       scan.inventory_observed_at, scan.scanned_at, scan.imported_at, scan.findings
			FROM host JOIN trivy_host_scans scan ON scan.asset_id = host.id
		), filtered AS MATERIALIZED (
			SELECT f.*, CASE f.severity WHEN 'CRITICAL' THEN 0 WHEN 'HIGH' THEN 1
			           WHEN 'MEDIUM' THEN 2 WHEN 'LOW' THEN 3 ELSE 4 END AS rank
			FROM target CROSS JOIN LATERAL jsonb_to_recordset(target.findings) AS f(` + trivyFindingColumns + `)
			WHERE $5::text = '' OR strpos(lower(f.vulnerability_id), lower($5)) > 0 OR strpos(lower(f.package), lower($5)) > 0
		), page AS (
			SELECT * FROM filtered ORDER BY rank, fixed_version IS NULL, vulnerability_id, package, installed_version, fixed_version
			LIMIT $6 OFFSET $7
		)
		SELECT t.id, t.agent_id, t.hostname, t.os_family, t.os_version, t.package_source, t.package_count,
		       jsonb_array_length(t.findings), t.inventory_observed_at, t.scanned_at, t.imported_at,
		       t.has_package_inventory AND sha256(convert_to(p.package_ids::text, 'UTF8')) = t.package_fingerprint,
		       (SELECT count(*) FROM filtered),
		       COALESCE((SELECT jsonb_agg(to_jsonb(entry) - 'rank' ORDER BY rank, fixed_version IS NULL,
		           vulnerability_id, package, installed_version, fixed_version) FROM page entry), '[]')
		FROM target t CROSS JOIN LATERAL (` + observedTrivyHostPackages + `) p
	`
	result := TrivyHostFindingsPage{Page: page, PageSize: TrivyHostPageSize}
	err := db.Pool.QueryRow(ctx, query, assetID, tenantID, viewerID, agentID, search, TrivyHostPageSize,
		(page-1)*TrivyHostPageSize).Scan(&result.AssetID, &result.AgentID, &result.Hostname, &result.OSFamily, &result.OSVersion,
		&result.PackageSource, &result.PackageCount, &result.FindingCount, &result.InventoryObservedAt,
		&result.ScannedAt, &result.ImportedAt, &result.CurrentInventory, &result.Filtered, &result.Findings)
	return result, err
}

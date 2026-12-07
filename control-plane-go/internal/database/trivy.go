package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ai-devops/control-plane/internal/security"
	"github.com/jackc/pgx/v5"
)

var ErrTrivyImageMismatch = errors.New("Trivy image does not match the inventoried image")

type TrivyScanRecord struct {
	AssetID     string          `json:"asset_id"`
	ImageDigest string          `json:"image_digest"`
	ScannedAt   *time.Time      `json:"scanned_at,omitempty"`
	ImportedAt  time.Time       `json:"imported_at"`
	Findings    json.RawMessage `json:"findings"`
}

const scopedDockerImageQuery = `
	SELECT a.id, a.agent_id, a.tenant_id, a.external_id, a.attributes
	FROM inventory_assets a
	JOIN scoped s USING (agent_id, tenant_id, organization_id)
	WHERE a.id = $4 AND a.provider = 'docker' AND a.kind = 'docker_image' AND a.retired_at IS NULL
`

// Trivy report writes require tenant-wide administration or a write role
// in the target agent's organization.
const trivyWriteScope = `($3::uuid IS NULL OR EXISTS (
	SELECT 1 FROM user_organizations uo
	WHERE uo.organization_id = a.organization_id AND uo.user_id = $3
	  AND uo.status = 'active' AND uo.role IN ('org_admin', 'org_user')
))`

const verifiedTrivyTarget = `
		WITH scoped AS (` + scopedAgentInventoryQuery + `), target AS (
			` + scopedDockerImageQuery + ` AND ` + trivyWriteScope + `
			FOR SHARE OF a
		), verified AS (
			SELECT t.id, t.agent_id, t.tenant_id,
				CASE WHEN $5 <> '' THEN
					CASE WHEN t.external_id ->> 0 = $5 THEN $5 END
				ELSE (
					SELECT split_part(ref, '@', 2)
					FROM jsonb_array_elements_text(CASE jsonb_typeof(t.attributes -> 'repo_digests')
						WHEN 'array' THEN t.attributes -> 'repo_digests' ELSE '[]' END) AS entries(ref)
					WHERE split_part(ref, '@', 2) = ANY($6::text[])
					ORDER BY 1 LIMIT 1
				) END AS image_digest
			FROM target t
		)
	`

func (db *Database) SaveTrivyScan(ctx context.Context, agentID, assetID string, actor *User,
	viewerID *string, scan security.TrivyImageScan) (TrivyScanRecord, error) {
	findings, err := json.Marshal(scan.Findings)
	if err != nil {
		return TrivyScanRecord{}, err
	}
	query := verifiedTrivyTarget + `
		, saved AS (
			INSERT INTO trivy_image_scans (asset_id, image_digest, scanned_at, imported_by, findings)
			SELECT id, image_digest, $7, $8, $9 FROM verified WHERE image_digest IS NOT NULL
			ON CONFLICT (asset_id) DO UPDATE SET
				image_digest = EXCLUDED.image_digest, scanned_at = EXCLUDED.scanned_at,
				imported_at = NOW(), imported_by = EXCLUDED.imported_by, findings = EXCLUDED.findings
			RETURNING asset_id, image_digest, scanned_at, imported_at, findings
		), audited AS (
			INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
			                       resource_type, resource_id, action, status, message)
			SELECT 'system_event', $10, $8, v.agent_id, v.tenant_id,
			       'docker_image', s.asset_id::text, 'import_trivy', 'success', 'Trivy image report imported'
			FROM saved s JOIN verified v ON v.id = s.asset_id
		)
		SELECT EXISTS (SELECT 1 FROM target), COALESCE((SELECT to_jsonb(s) FROM saved s), 'null')
	`
	var found bool
	var payload json.RawMessage
	err = db.Pool.QueryRow(ctx, query, agentID, actor.TenantID, viewerID, assetID,
		scan.ImageID, scan.ManifestDigests, scan.ScannedAt, actor.ID, findings, actor.Username).Scan(&found, &payload)
	if err != nil {
		return TrivyScanRecord{}, err
	}
	if !found {
		return TrivyScanRecord{}, pgx.ErrNoRows
	}
	if string(payload) == "null" {
		return TrivyScanRecord{}, ErrTrivyImageMismatch
	}
	var record TrivyScanRecord
	err = json.Unmarshal(payload, &record)
	return record, err
}

func (db *Database) GetTrivyScan(ctx context.Context, agentID, tenantID, assetID string,
	viewerID *string) (TrivyScanRecord, error) {
	query := `
		WITH scoped AS (` + scopedAgentInventoryQuery + `), target AS (` + scopedDockerImageQuery + `)
		SELECT r.asset_id, r.image_digest, r.scanned_at, r.imported_at, r.findings
		FROM trivy_image_scans r JOIN target t ON t.id = r.asset_id
	`
	var record TrivyScanRecord
	err := db.Pool.QueryRow(ctx, query, agentID, tenantID, viewerID, assetID).Scan(
		&record.AssetID, &record.ImageDigest, &record.ScannedAt, &record.ImportedAt, &record.Findings,
	)
	return record, err
}

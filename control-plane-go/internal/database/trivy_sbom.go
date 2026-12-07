package database

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ai-devops/control-plane/internal/security"
	"github.com/jackc/pgx/v5"
)

type TrivySBOMRecord struct {
	AssetID        string          `json:"asset_id"`
	ImageDigest    string          `json:"image_digest"`
	SpecVersion    string          `json:"spec_version"`
	GeneratedAt    *time.Time      `json:"generated_at,omitempty"`
	ImportedAt     time.Time       `json:"imported_at"`
	ComponentCount int             `json:"component_count"`
	Components     json.RawMessage `json:"components"`
}

func (db *Database) SaveTrivySBOM(ctx context.Context, agentID, assetID string, actor *User,
	viewerID *string, sbom security.TrivyImageSBOM) (TrivySBOMRecord, error) {
	components, err := json.Marshal(sbom.Components)
	if err != nil {
		return TrivySBOMRecord{}, err
	}
	query := verifiedTrivyTarget + `
		, saved AS (
			INSERT INTO trivy_image_sboms (asset_id, image_digest, spec_version, generated_at, imported_by, components)
			SELECT id, image_digest, $7, $8, $9, $10 FROM verified WHERE image_digest IS NOT NULL
			ON CONFLICT (asset_id) DO UPDATE SET
				image_digest = EXCLUDED.image_digest, spec_version = EXCLUDED.spec_version,
				generated_at = EXCLUDED.generated_at, imported_at = NOW(),
				imported_by = EXCLUDED.imported_by, components = EXCLUDED.components
			RETURNING asset_id, image_digest, spec_version, generated_at, imported_at, components,
				jsonb_array_length(components) AS component_count
		), audited AS (
			INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
			                       resource_type, resource_id, action, status, message)
			SELECT 'system_event', $11, $9, v.agent_id, v.tenant_id,
			       'docker_image', s.asset_id::text, 'import_trivy_sbom', 'success', 'Trivy image SBOM imported'
			FROM saved s JOIN verified v ON v.id = s.asset_id
		)
		SELECT EXISTS (SELECT 1 FROM target), COALESCE((SELECT to_jsonb(s) FROM saved s), 'null')
	`
	var found bool
	var payload json.RawMessage
	err = db.Pool.QueryRow(ctx, query, agentID, actor.TenantID, viewerID, assetID,
		sbom.ImageID, sbom.ManifestDigests, sbom.SpecVersion, sbom.GeneratedAt, actor.ID, components, actor.Username).Scan(&found, &payload)
	if err != nil {
		return TrivySBOMRecord{}, err
	}
	if !found {
		return TrivySBOMRecord{}, pgx.ErrNoRows
	}
	if string(payload) == "null" {
		return TrivySBOMRecord{}, ErrTrivyImageMismatch
	}
	var record TrivySBOMRecord
	err = json.Unmarshal(payload, &record)
	return record, err
}

func (db *Database) GetTrivySBOM(ctx context.Context, agentID, tenantID, assetID string,
	viewerID *string) (TrivySBOMRecord, error) {
	query := `
		WITH scoped AS (` + scopedAgentInventoryQuery + `), target AS (` + scopedDockerImageQuery + `)
		SELECT r.asset_id, r.image_digest, r.spec_version, r.generated_at, r.imported_at, r.components,
		       jsonb_array_length(r.components)
		FROM trivy_image_sboms r JOIN target t ON t.id = r.asset_id
	`
	var record TrivySBOMRecord
	err := db.Pool.QueryRow(ctx, query, agentID, tenantID, viewerID, assetID).Scan(
		&record.AssetID, &record.ImageDigest, &record.SpecVersion, &record.GeneratedAt, &record.ImportedAt,
		&record.Components, &record.ComponentCount,
	)
	return record, err
}

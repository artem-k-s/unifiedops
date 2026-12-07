package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const TrivyExceptionPageSize = 25

var ErrTrivyExceptionExists = errors.New("an active exception already exists")
var ErrTrivyExceptionExpiry = errors.New("exception must expire in the future")

const trivyFindingColumns = `
	vulnerability_id TEXT, package TEXT, installed_version TEXT, fixed_version TEXT,
	severity TEXT, class TEXT, ecosystem TEXT
`

const trivyFindingFingerprint = `sha256(convert_to(jsonb_build_array(
	f.vulnerability_id, f.package, f.installed_version, COALESCE(f.class, ''), COALESCE(f.ecosystem, '')
)::text, 'UTF8'))`

const activeTrivyExceptionLookup = `
	SELECT e.id, e.expires_at
	FROM trivy_image_exceptions e
	WHERE e.asset_id = s.asset_id AND e.finding_key = ` + trivyFindingFingerprint + `
	  AND e.revoked_at IS NULL AND e.expires_at > statement_timestamp()
	ORDER BY e.expires_at DESC, e.id DESC LIMIT 1
`

const visibleTrivyImage = `
	SELECT v.id, v.agent_id, v.tenant_id, v.name
	FROM inventory_assets v
	` + activeAssetScopeJoins + `
	WHERE v.id = $1 AND v.provider = 'docker' AND v.kind = 'docker_image' AND v.retired_at IS NULL
	  AND ` + visibleAgentScope

type TrivyFindingException struct {
	ID                  string     `json:"id"`
	AssetID             string     `json:"asset_id"`
	FindingID           string     `json:"finding_id"`
	VulnerabilityID     string     `json:"vulnerability_id"`
	Package             string     `json:"package"`
	InstalledVersion    string     `json:"installed_version"`
	Class               string     `json:"class"`
	Ecosystem           *string    `json:"ecosystem"`
	Reason              string     `json:"reason"`
	ExpiresAt           time.Time  `json:"expires_at"`
	CreatedAt           time.Time  `json:"created_at"`
	CreatedBy           *string    `json:"created_by"`
	RevokedAt           *time.Time `json:"revoked_at"`
	RevokedBy           *string    `json:"revoked_by"`
	State               string     `json:"state"`
	MatchesLatestReport bool       `json:"matches_latest_report"`
}

type TrivyExceptionsPage struct {
	AssetID   string                  `json:"asset_id"`
	ImageName string                  `json:"image_name"`
	Page      int64                   `json:"page"`
	PageSize  int                     `json:"page_size"`
	Total     int64                   `json:"total"`
	Entries   []TrivyFindingException `json:"exceptions"`
}

const trivyExceptionFields = `
	e.id, e.asset_id, encode(e.finding_key, 'hex') AS finding_id, e.vulnerability_id,
	e.package, e.installed_version, e.class, e.ecosystem, e.reason, e.expires_at, e.created_at, e.created_by,
	e.revoked_at, e.revoked_by, CASE WHEN e.revoked_at IS NOT NULL THEN 'revoked'
	    WHEN e.expires_at <= statement_timestamp() THEN 'expired' ELSE 'active' END AS state
`

func (db *Database) ListTrivyExceptions(ctx context.Context, assetID, tenantID string, viewerID *string, page int64) (TrivyExceptionsPage, error) {
	query := `
		WITH image AS (` + visibleTrivyImage + `), page AS (
			SELECT ` + trivyExceptionFields + `, EXISTS (
				SELECT 1 FROM trivy_image_scans sc
				CROSS JOIN LATERAL jsonb_to_recordset(sc.findings) AS f(` + trivyFindingColumns + `)
				WHERE sc.asset_id = e.asset_id AND ` + trivyFindingFingerprint + ` = e.finding_key
			) AS matches_latest_report
			FROM trivy_image_exceptions e JOIN image ON image.id = e.asset_id
			ORDER BY e.created_at DESC, e.id DESC LIMIT $4 OFFSET $5
		)
		SELECT image.id, image.name, (SELECT count(*) FROM trivy_image_exceptions e WHERE e.asset_id = image.id),
		       COALESCE((SELECT jsonb_agg(to_jsonb(p) ORDER BY created_at DESC, id DESC) FROM page p), '[]')
		FROM image
	`
	result := TrivyExceptionsPage{Page: page, PageSize: TrivyExceptionPageSize}
	err := db.Pool.QueryRow(ctx, query, assetID, tenantID, viewerID, TrivyExceptionPageSize,
		(page-1)*TrivyExceptionPageSize).Scan(&result.AssetID, &result.ImageName, &result.Total, &result.Entries)
	return result, err
}

func (db *Database) CreateTrivyException(ctx context.Context, assetID string, key []byte, actor *User, reason string, expiry time.Time) (TrivyFindingException, error) {
	var created TrivyFindingException
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return created, err
	}
	defer tx.Rollback(ctx)
	scope, err := lockTrivyExceptionImage(ctx, tx, assetID, actor)
	if err != nil {
		return created, err
	}
	// Check in a new statement after acquiring the lock. A concurrent writer
	// can commit while a PostgreSQL statement is waiting for its row lock.
	var validExpiry, alreadyActive bool
	err = tx.QueryRow(ctx, `
		SELECT $3::timestamptz > statement_timestamp(), EXISTS (
			SELECT 1 FROM trivy_image_exceptions
			WHERE asset_id = $1 AND finding_key = $2 AND revoked_at IS NULL AND expires_at > statement_timestamp()
		)
	`, assetID, key, expiry).Scan(&validExpiry, &alreadyActive)
	if err != nil {
		return created, err
	}
	if !validExpiry {
		return created, ErrTrivyExceptionExpiry
	}
	if alreadyActive {
		return created, ErrTrivyExceptionExists
	}
	query := `
		WITH finding AS (
			SELECT f.vulnerability_id, f.package, f.installed_version, COALESCE(f.class, '') AS class, f.ecosystem
			FROM trivy_image_scans sc
			CROSS JOIN LATERAL jsonb_to_recordset(sc.findings) AS f(` + trivyFindingColumns + `)
			WHERE sc.asset_id = $1 AND ` + trivyFindingFingerprint + ` = $2
			LIMIT 1
		), saved AS (
			INSERT INTO trivy_image_exceptions (
				asset_id, finding_key, vulnerability_id, package, installed_version, class, ecosystem,
				reason, expires_at, created_at, created_by
			)
			SELECT $1, $2, vulnerability_id, package, installed_version, class, ecosystem, $3, $4, statement_timestamp(), $5
			FROM finding WHERE $4::timestamptz > statement_timestamp()
			RETURNING *
		), audited AS (
			INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
			                       resource_type, resource_id, action, status, message, metadata)
			SELECT 'system_event', $6, $5, $7, $8, 'docker_image', asset_id::text,
			       'create_trivy_exception', 'success', 'Temporary Trivy exception created',
			       jsonb_build_object('exception_id', id, 'finding_id', encode(finding_key, 'hex'), 'expires_at', expires_at)
			FROM saved
		)
		SELECT to_jsonb(entry) FROM (
			SELECT ` + trivyExceptionFields + `, true AS matches_latest_report FROM saved e
		) entry
	`
	var payload json.RawMessage
	err = tx.QueryRow(ctx, query, assetID, key, reason, expiry, actor.ID, actor.Username, scope.agentID, scope.tenantID).Scan(&payload)
	if err != nil {
		return created, err
	}
	if err := json.Unmarshal(payload, &created); err != nil {
		return created, err
	}
	return created, tx.Commit(ctx)
}

func (db *Database) RevokeTrivyException(ctx context.Context, assetID, exceptionID string, actor *User) error {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	scope, err := lockTrivyExceptionImage(ctx, tx, assetID, actor)
	if err != nil {
		return err
	}
	var found bool
	query := `
		WITH revoked AS (
			UPDATE trivy_image_exceptions SET revoked_at = statement_timestamp(), revoked_by = $3
			WHERE asset_id = $1 AND id = $2 AND revoked_at IS NULL
			RETURNING id, asset_id, finding_key
		), audited AS (
			INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
			                       resource_type, resource_id, action, status, message, metadata)
			SELECT 'system_event', $4, $3, $5, $6, 'docker_image', asset_id::text,
			       'revoke_trivy_exception', 'success', 'Temporary Trivy exception revoked',
			       jsonb_build_object('exception_id', id, 'finding_id', encode(finding_key, 'hex'))
			FROM revoked
		)
		SELECT EXISTS (SELECT 1 FROM trivy_image_exceptions WHERE asset_id = $1 AND id = $2)
	`
	if err := tx.QueryRow(ctx, query, assetID, exceptionID, actor.ID, actor.Username, scope.agentID, scope.tenantID).Scan(&found); err != nil {
		return err
	}
	if !found {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

type trivyImageScope struct{ agentID, tenantID string }

func lockTrivyExceptionImage(ctx context.Context, tx pgx.Tx, assetID string, actor *User) (trivyImageScope, error) {
	var scope trivyImageScope
	if actor.Role != "admin" {
		return scope, pgx.ErrNoRows
	}
	query := `SELECT image.agent_id, image.tenant_id FROM (` + visibleTrivyImage + ` FOR UPDATE OF v) image`
	err := tx.QueryRow(ctx, query, assetID, actor.TenantID, nil).Scan(&scope.agentID, &scope.tenantID)
	return scope, err
}

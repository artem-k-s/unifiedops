package database

import (
	"context"
	"time"
)

type ServiceRestartRequest struct {
	ID               string     `json:"id"`
	AgentID          string     `json:"agent_id"`
	OrganizationID   string     `json:"organization_id"`
	Unit             string     `json:"unit"`
	RequestedBy      string     `json:"requested_by"`
	RequestedAt      time.Time  `json:"requested_at"`
	RequestExpiresAt time.Time  `json:"request_expires_at"`
	ApprovedBy       *string    `json:"approved_by,omitempty"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
}

const serviceRestartTargetJoins = `
	FROM agents a
	JOIN organizations o ON o.id = a.organization_id AND o.tenant_id = a.tenant_id
	JOIN agent_inventory i ON i.agent_id = a.id AND i.tenant_id = a.tenant_id
		AND i.organization_id = a.organization_id
	JOIN users actor ON actor.id = $2 AND actor.tenant_id = a.tenant_id
`

const serviceRestartTargetConditions = `
	WHERE a.tenant_id = $1 AND actor.role = 'admin' AND actor.status = 'active'
		AND o.status = 'active' AND a.status = 'active' AND lower(a.platform) = 'linux'
		AND a.enrollment_public_key_sha256 ~ '^[0-9a-f]{64}$'
		AND i.collected_at > statement_timestamp() - interval '15 minutes'
`

const serviceRestartObservedUnit = `
		AND EXISTS (
			SELECT 1 FROM jsonb_array_elements(CASE jsonb_typeof(i.report #> '{service_inventory,services}')
				WHEN 'array' THEN i.report #> '{service_inventory,services}' ELSE '[]' END) AS entries(service)
			WHERE service->>'type' = 'systemd' AND service->>'name' = `

const serviceRestartTarget = serviceRestartTargetJoins + serviceRestartTargetConditions + serviceRestartObservedUnit + `$4)`

const serviceRestartTargetForApproval = serviceRestartTargetJoins + `
	JOIN request ON request.agent_id = a.id AND request.organization_id = a.organization_id
		AND request.tenant_id = a.tenant_id AND request.agent_key_sha256 = a.enrollment_public_key_sha256
	JOIN users requester ON requester.id = request.requested_by AND requester.tenant_id = a.tenant_id
` + serviceRestartTargetConditions + serviceRestartObservedUnit + `request.unit)
	AND requester.status = 'active' AND requester.role = 'admin'
	FOR SHARE OF a, o, i, actor, requester
`

const serviceRestartResult = `
	SELECT id, agent_id, organization_id, unit, requested_by, requested_at, request_expires_at,
		approved_by, approved_at, expires_at
	FROM changed CROSS JOIN audited
`

func (db *Database) RequestServiceRestart(ctx context.Context, tenant, actor, agent, unit string) (ServiceRestartRequest, error) {
	return db.writeServiceRestart(ctx, `
		WITH target AS (
			SELECT a.id, a.tenant_id, a.organization_id, a.enrollment_public_key_sha256, actor.username
			`+serviceRestartTarget+`
			AND a.id = $3
			FOR SHARE OF a, o, i, actor
		), changed AS (
			INSERT INTO service_restart_requests (tenant_id, organization_id, agent_id, agent_key_sha256,
				unit, requested_by, requested_at, request_expires_at)
			SELECT tenant_id, organization_id, id, enrollment_public_key_sha256, $4, $2,
				statement_timestamp(), statement_timestamp() + interval '15 minutes'
			FROM target
			RETURNING *
		), audited AS (
			INSERT INTO audit_log (event_type, actor, resource_type, resource_id, resource_name, action,
				status, agent_id, tenant_id, user_id, request_id)
			SELECT 'service_control', target.username, 'service_restart_request', changed.id::text, changed.unit,
				'request_restart', 'success', changed.agent_id, changed.tenant_id, $2, changed.id::text
			FROM changed CROSS JOIN target
			RETURNING 1
		)
		`+serviceRestartResult, tenant, actor, agent, unit)
}

func (db *Database) ApproveServiceRestart(ctx context.Context, tenant, actor, requestID string) (ServiceRestartRequest, error) {
	return db.writeServiceRestart(ctx, `
		WITH request AS (
			SELECT * FROM service_restart_requests
			WHERE tenant_id = $1 AND id = $3 AND requested_by <> $2
				AND approved_by IS NULL AND request_expires_at > statement_timestamp()
			FOR UPDATE
		), target AS (
			SELECT request.id, actor.username
			`+serviceRestartTargetForApproval+`
		), changed AS (
			UPDATE service_restart_requests r
			SET approved_by = $2, approved_at = statement_timestamp(),
				expires_at = statement_timestamp() + interval '5 minutes'
			FROM target WHERE r.id = target.id
			RETURNING r.*
		), audited AS (
			INSERT INTO audit_log (event_type, actor, resource_type, resource_id, resource_name, action,
				status, agent_id, tenant_id, user_id, request_id)
			SELECT 'service_control', target.username, 'service_restart_request', changed.id::text, changed.unit,
				'approve_restart', 'success', changed.agent_id, changed.tenant_id, $2, changed.id::text
			FROM changed CROSS JOIN target
			RETURNING 1
		)
		`+serviceRestartResult, tenant, actor, requestID)
}

func (db *Database) writeServiceRestart(ctx context.Context, query string, args ...any) (ServiceRestartRequest, error) {
	var request ServiceRestartRequest
	err := db.Pool.QueryRow(ctx, query, args...).Scan(&request.ID, &request.AgentID, &request.OrganizationID,
		&request.Unit, &request.RequestedBy, &request.RequestedAt, &request.RequestExpiresAt,
		&request.ApprovedBy, &request.ApprovedAt, &request.ExpiresAt)
	return request, err
}

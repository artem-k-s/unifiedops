package database

import "context"

func (db *Database) ApproveAgent(ctx context.Context, agentID string, actor *User, viewerID *string) error {
	query := `
		WITH approved AS (
			UPDATE agents a SET status = 'active', approved_by = $4, approved_at = NOW()
			WHERE a.id = $1 AND ` + visibleAgentScope + `
			RETURNING id, tenant_id
		)
		INSERT INTO audit_log (event_type, actor, user_id, agent_id, tenant_id,
		                       resource_type, resource_id, action, status, message)
		SELECT 'agent_approve', $5, $4, id, tenant_id, 'agent', id::text,
		       'approve', 'success', 'Agent approved'
		FROM approved
		RETURNING id
	`
	var auditID string
	return db.Pool.QueryRow(ctx, query, agentID, actor.TenantID, viewerID, actor.ID, actor.Username).Scan(&auditID)
}

func (db *Database) DeleteAgent(ctx context.Context, agentID string, actor *User, viewerID *string) error {
	query := `
		WITH deleted AS (
			DELETE FROM agents a WHERE a.id = $1 AND ` + visibleAgentScope + `
			RETURNING id, tenant_id
		)
		INSERT INTO audit_log (event_type, actor, user_id, tenant_id,
		                       resource_type, resource_id, action, status, message)
		SELECT 'agent_delete', $5, $4, tenant_id, 'agent', id::text,
		       'delete', 'success', 'Agent deleted'
		FROM deleted
		RETURNING id
	`
	var auditID string
	return db.Pool.QueryRow(ctx, query, agentID, actor.TenantID, viewerID, actor.ID, actor.Username).Scan(&auditID)
}

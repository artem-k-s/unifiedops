package database

import (
	"context"
	"encoding/json"
	"time"
)

type Agent struct {
	ID               string     `json:"id"`
	OrganizationID   string     `json:"organization_id"`
	OrganizationName string     `json:"organization_name"`
	Hostname         string     `json:"hostname"`
	Platform         string     `json:"platform"`
	Architecture     string     `json:"architecture"`
	OSName           string     `json:"os_name"`
	OSVersion        string     `json:"os_version"`
	AgentVersion     string     `json:"agent_version"`
	IPAddress        string     `json:"ip_address"`
	Status           string     `json:"status"`
	CPUCount         int        `json:"cpu_count"`
	MemoryTotal      int64      `json:"memory_total"`
	CreatedAt        time.Time  `json:"created_at"`
	LastHeartbeat    *time.Time `json:"last_heartbeat"`
}

type Stats struct {
	TotalAgents    int `json:"total_agents"`
	ActiveAgents   int `json:"active_agents"`
	PendingAgents  int `json:"pending_agents"`
	InactiveAgents int `json:"inactive_agents"`
}

// AuditLog - Universal audit log for ALL system events
type AuditLog struct {
	ID           string                 `json:"id"`
	EventType    string                 `json:"event_type"`     // auth_login, service_control, command_execute, etc.
	Timestamp    time.Time              `json:"timestamp"`
	Actor        string                 `json:"actor"`          // who did it (username, "system", agent_id)
	IPAddress    *string                `json:"ip_address,omitempty"`
	UserAgent    *string                `json:"user_agent,omitempty"`
	ResourceType *string                `json:"resource_type,omitempty"` // agent, service, config, command, user
	ResourceID   *string                `json:"resource_id,omitempty"`
	ResourceName *string                `json:"resource_name,omitempty"`
	Action       string                 `json:"action"`         // start, stop, restart, create, update, delete, view, execute
	Status       string                 `json:"status"`         // success, failed, pending
	Message      string                 `json:"message"`
	ErrorDetails *string                `json:"error_details,omitempty"`
	AgentID      *string                `json:"agent_id,omitempty"` // which agent was involved
	TenantID     *string                `json:"tenant_id,omitempty"`
	RequestID    *string                `json:"request_id,omitempty"`
	DurationMs   *int                   `json:"duration_ms,omitempty"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
}

type ActivityLogEntry struct {
	ID           string                 `json:"id"`
	AgentID      string                 `json:"agent_id"`
	EventType    string                 `json:"event_type"`
	EventMessage string                 `json:"event_message"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
}

type AgentCommand struct {
	ID             string     `json:"id"`
	AgentID        string     `json:"agent_id"`
	Command        string     `json:"command"`
	Status         string     `json:"status"`
	ExitCode       *int       `json:"exit_code,omitempty"`
	Stdout         string     `json:"stdout,omitempty"`
	Stderr         string     `json:"stderr,omitempty"`
	Error          string     `json:"error,omitempty"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CreatedBy      string     `json:"created_by"`
}

// ListAgentsByOrganization returns agents for specific organization  
func (db *Database) ListAgentsByOrganization(ctx context.Context, tenantID, orgID string) ([]Agent, error) {
	query := `
		SELECT id, organization_id, hostname, platform, COALESCE(architecture, ''), COALESCE(os_name, ''), 
		       COALESCE(os_version, ''), COALESCE(agent_version, ''), COALESCE(ip_address::text, ''), 
		       CASE WHEN last_heartbeat IS NULL THEN 'pending'
		            WHEN last_heartbeat < NOW() - INTERVAL '2 minutes' THEN 'inactive'
		            ELSE status END as status,
		       COALESCE(cpu_count, 0), COALESCE(memory_total, 0), created_at, last_heartbeat
		FROM agents WHERE tenant_id = $1 AND organization_id = $2 ORDER BY created_at DESC`
	
	rows, err := db.Pool.Query(ctx, query, tenantID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []Agent
	for rows.Next() {
		var a Agent
		err := rows.Scan(&a.ID, &a.OrganizationID, &a.Hostname, &a.Platform, &a.Architecture,
			&a.OSName, &a.OSVersion, &a.AgentVersion, &a.IPAddress, &a.Status, 
			&a.CPUCount, &a.MemoryTotal, &a.CreatedAt, &a.LastHeartbeat)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

// ListUsersByTenant returns users filtered by tenant_id (for multi-tenancy isolation)
func (db *Database) ListUsersByTenant(ctx context.Context, tenantID string) ([]User, error) {
	query := `
		SELECT id, tenant_id, username, email, first_name, last_name, organization_id, role, status, created_at 
		FROM users 
		WHERE tenant_id = $1
		ORDER BY created_at DESC`
	
	rows, err := db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User // Using 'u' for the scan variable to simplify structure consistency
		err := rows.Scan(&u.ID, &u.TenantID, &u.Username, &u.Email, &u.FirstName, &u.LastName, &u.OrganizationID, &u.Role, &u.Status, &u.CreatedAt)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// GetVisibleUser limits lookup to the tenant and, for a non-admin viewer, shared active memberships.
func (db *Database) GetVisibleUser(ctx context.Context, userID, tenantID string, viewerID *string) (*User, error) {
	query := `
		SELECT u.id, u.tenant_id, u.username, u.email, u.first_name, u.last_name,
		       u.organization_id, u.role, u.status, u.created_at
		FROM users u
		WHERE u.id = $1 AND u.tenant_id = $2
		  AND ($3::uuid IS NULL OR u.id = $3 OR EXISTS (
		      SELECT 1 FROM user_organizations subject
		      JOIN user_organizations viewer ON viewer.organization_id = subject.organization_id
		      JOIN organizations o ON o.id = subject.organization_id AND o.tenant_id = u.tenant_id
		      WHERE subject.user_id = u.id AND subject.status = 'active'
		        AND viewer.user_id = $3 AND viewer.status = 'active'
		  ))`
	var user User
	err := db.Pool.QueryRow(ctx, query, userID, tenantID, viewerID).Scan(&user.ID, &user.TenantID, &user.Username, &user.Email, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Role, &user.Status, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (db *Database) ListAgents(ctx context.Context) ([]Agent, error) {
	query := `
		SELECT a.id, COALESCE(a.organization_id::text, ''), COALESCE(o.name, 'Unknown') as organization_name,
		       a.hostname, a.platform, COALESCE(a.architecture, ''), COALESCE(a.os_name, ''), 
		       COALESCE(a.os_version, ''), COALESCE(a.agent_version, ''), COALESCE(a.ip_address::text, ''), 
		       CASE WHEN a.last_heartbeat IS NULL THEN 'pending'
		            WHEN a.last_heartbeat < NOW() - INTERVAL '2 minutes' THEN 'inactive'
		            ELSE a.status END as status,
		       COALESCE(a.cpu_count, 0), COALESCE(a.memory_total, 0), a.created_at, a.last_heartbeat
		FROM agents a
		LEFT JOIN organizations o ON a.organization_id = o.id
		ORDER BY a.created_at DESC`
	
	rows, err := db.Pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []Agent
	for rows.Next() {
		var a Agent
		err := rows.Scan(&a.ID, &a.OrganizationID, &a.OrganizationName, &a.Hostname, &a.Platform, &a.Architecture,
			&a.OSName, &a.OSVersion, &a.AgentVersion, &a.IPAddress, &a.Status,
			&a.CPUCount, &a.MemoryTotal, &a.CreatedAt, &a.LastHeartbeat)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

// ListAgentsByTenant returns agents filtered by tenant_id (for multi-tenancy isolation)
func (db *Database) ListAgentsByTenant(ctx context.Context, tenantID string) ([]Agent, error) {
	query := `
		SELECT a.id, COALESCE(a.organization_id::text, ''), COALESCE(o.name, 'Unknown') as organization_name,
		       a.hostname, a.platform, COALESCE(a.architecture, ''), COALESCE(a.os_name, ''), 
		       COALESCE(a.os_version, ''), COALESCE(a.agent_version, ''), COALESCE(a.ip_address::text, ''), 
		       CASE WHEN a.last_heartbeat IS NULL THEN 'pending'
		            WHEN a.last_heartbeat < NOW() - INTERVAL '2 minutes' THEN 'inactive'
		            ELSE a.status END as status,
		       COALESCE(a.cpu_count, 0), COALESCE(a.memory_total, 0), a.created_at, a.last_heartbeat
		FROM agents a
		LEFT JOIN organizations o ON a.organization_id = o.id
		WHERE a.tenant_id = $1
		ORDER BY a.created_at DESC`
	
	rows, err := db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []Agent
	for rows.Next() {
		var a Agent
		err := rows.Scan(&a.ID, &a.OrganizationID, &a.OrganizationName, &a.Hostname, &a.Platform, &a.Architecture,
			&a.OSName, &a.OSVersion, &a.AgentVersion, &a.IPAddress, &a.Status,
			&a.CPUCount, &a.MemoryTotal, &a.CreatedAt, &a.LastHeartbeat)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

// ListAgentsByOrganizations lists agents filtered by multiple organization IDs
func (db *Database) ListAgentsByOrganizations(ctx context.Context, tenantID string, orgIDs []string) ([]Agent, error) {
	if len(orgIDs) == 0 {
		return []Agent{}, nil
	}

	query := `
		SELECT a.id, a.organization_id, COALESCE(o.name, 'Unknown') as organization_name,
		       a.hostname, a.platform, COALESCE(a.architecture, ''), COALESCE(a.os_name, ''), 
		       COALESCE(a.os_version, ''), COALESCE(a.agent_version, ''), COALESCE(a.ip_address::text, ''), 
		       CASE WHEN a.last_heartbeat IS NULL THEN 'pending'
		            WHEN a.last_heartbeat < NOW() - INTERVAL '2 minutes' THEN 'inactive'
		            ELSE a.status END as status,
		       COALESCE(a.cpu_count, 0), COALESCE(a.memory_total, 0), a.created_at, a.last_heartbeat
		FROM agents a
		LEFT JOIN organizations o ON a.organization_id = o.id
		WHERE a.tenant_id = $1 AND a.organization_id = ANY($2)
		ORDER BY a.created_at DESC`
	
	rows, err := db.Pool.Query(ctx, query, tenantID, orgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var agents []Agent
	for rows.Next() {
		var a Agent
		err := rows.Scan(&a.ID, &a.OrganizationID, &a.OrganizationName, &a.Hostname, &a.Platform, &a.Architecture,
			&a.OSName, &a.OSVersion, &a.AgentVersion, &a.IPAddress, &a.Status,
			&a.CPUCount, &a.MemoryTotal, &a.CreatedAt, &a.LastHeartbeat)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

func (db *Database) GetAgent(ctx context.Context, id string) (*Agent, error) {
	query := `
		SELECT id, COALESCE(organization_id::text, ''), hostname, platform, COALESCE(architecture, ''), COALESCE(os_name, ''),
		       COALESCE(os_version, ''), COALESCE(agent_version, ''), COALESCE(ip_address::text, ''),
		       CASE WHEN last_heartbeat IS NULL THEN 'pending'
		            WHEN last_heartbeat < NOW() - INTERVAL '2 minutes' THEN 'inactive'
		            ELSE status END as status,
		       COALESCE(cpu_count, 0), COALESCE(memory_total, 0), created_at, last_heartbeat
		FROM agents WHERE id = $1`
	
	var a Agent
	err := db.Pool.QueryRow(ctx, query, id).Scan(&a.ID, &a.OrganizationID, &a.Hostname, &a.Platform, &a.Architecture,
		&a.OSName, &a.OSVersion, &a.AgentVersion, &a.IPAddress, &a.Status,
		&a.CPUCount, &a.MemoryTotal, &a.CreatedAt, &a.LastHeartbeat)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (db *Database) AgentVisible(ctx context.Context, agentID, tenantID string, viewerID *string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM agents a
		WHERE a.id = $1 AND a.tenant_id = $2
		  AND ($3::uuid IS NULL OR EXISTS (
		      SELECT 1 FROM user_organizations uo
		      JOIN organizations o ON o.id = uo.organization_id AND o.tenant_id = a.tenant_id
		      WHERE uo.organization_id = a.organization_id AND uo.user_id = $3 AND uo.status = 'active'
		  ))
	)`
	var visible bool
	err := db.Pool.QueryRow(ctx, query, agentID, tenantID, viewerID).Scan(&visible)
	return visible, err
}

func (db *Database) GetStatsByTenant(ctx context.Context, tenantID string) (*Stats, error) {
	query := `
		SELECT COUNT(*) as total,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat IS NOT NULL AND last_heartbeat >= NOW() - INTERVAL '2 minutes') as active,
			COUNT(*) FILTER (WHERE status = 'pending' OR last_heartbeat IS NULL) as pending,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat < NOW() - INTERVAL '2 minutes') as inactive
		FROM agents WHERE tenant_id = $1`
	
	var stats Stats
	err := db.Pool.QueryRow(ctx, query, tenantID).Scan(&stats.TotalAgents, &stats.ActiveAgents, &stats.PendingAgents, &stats.InactiveAgents)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

// GetStatsByOrganization returns stats for specific organization
func (db *Database) GetStatsByOrganization(ctx context.Context, tenantID, orgID string) (*Stats, error) {
	query := `
		SELECT COUNT(*) as total,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat IS NOT NULL AND last_heartbeat >= NOW() - INTERVAL '2 minutes') as active,
			COUNT(*) FILTER (WHERE status = 'pending' OR last_heartbeat IS NULL) as pending,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat < NOW() - INTERVAL '2 minutes') as inactive
		FROM agents
		WHERE tenant_id = $1 AND organization_id = $2`
	
	var stats Stats
	err := db.Pool.QueryRow(ctx, query, tenantID, orgID).Scan(&stats.TotalAgents, &stats.ActiveAgents, &stats.PendingAgents, &stats.InactiveAgents)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

// GetStatsByOrganizations returns combined stats for multiple organizations
func (db *Database) GetStatsByOrganizations(ctx context.Context, tenantID string, orgIDs []string) (*Stats, error) {
	if len(orgIDs) == 0 {
		return &Stats{}, nil
	}

	query := `
		SELECT COUNT(*) as total,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat IS NOT NULL AND last_heartbeat >= NOW() - INTERVAL '2 minutes') as active,
			COUNT(*) FILTER (WHERE status = 'pending' OR last_heartbeat IS NULL) as pending,
			COUNT(*) FILTER (WHERE status = 'active' AND last_heartbeat < NOW() - INTERVAL '2 minutes') as inactive
		FROM agents
		WHERE tenant_id = $1 AND organization_id = ANY($2)`
	
	var stats Stats
	err := db.Pool.QueryRow(ctx, query, tenantID, orgIDs).Scan(&stats.TotalAgents, &stats.ActiveAgents, &stats.PendingAgents, &stats.InactiveAgents)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (db *Database) LogAgentActivity(ctx context.Context, agentID, eventType, message string, metadata map[string]interface{}) error {
	// Map old event types to new audit log format
	var auditEventType string
	var action string
	
	switch eventType {
	case "registered":
		auditEventType = "system_event"
		action = "register"
	case "approved":
		auditEventType = "agent_approve"
		action = "approve"
	case "reconnected":
		auditEventType = "system_event"
		action = "reconnect"
	default:
		auditEventType = "system_event"
		action = eventType
	}
	
	auditLog := &AuditLog{
		EventType:    auditEventType,
		Actor:        "system",
		AgentID:      &agentID,
		ResourceType: strPtr("agent"),
		ResourceID:   &agentID,
		Action:       action,
		Status:       "success",
		Message:      message,
		Metadata:     metadata,
	}
	
	return db.CreateActivityLog(ctx, auditLog)
}

func strPtr(s string) *string {
	return &s
}

func (db *Database) GetAgentActivityLog(ctx context.Context, agentID string, limit int) ([]ActivityLogEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, agent_id, event_type, COALESCE(event_message, ''), COALESCE(metadata::text, '{}')::jsonb, created_at
		FROM agent_activity_log WHERE agent_id = $1 ORDER BY created_at DESC LIMIT $2`
	
	rows, err := db.Pool.Query(ctx, query, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var entries []ActivityLogEntry
	for rows.Next() {
		var entry ActivityLogEntry
		var metadataJSON []byte
		err := rows.Scan(&entry.ID, &entry.AgentID, &entry.EventType, &entry.EventMessage, &metadataJSON, &entry.CreatedAt)
		if err != nil {
			return nil, err
		}
		if len(metadataJSON) > 0 {
			json.Unmarshal(metadataJSON, &entry.Metadata)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (db *Database) ApproveAgent(ctx context.Context, id string) error {
	query := `UPDATE agents SET status = 'active' WHERE id = $1`
	_, err := db.Pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	_ = db.LogAgentActivity(ctx, id, "approved", "Agent approved and set to active", nil)
	return nil
}

// CreateCommand creates a new command for agent
func (db *Database) CreateCommand(ctx context.Context, agentID, command string, timeoutSeconds int, createdBy string) (*AgentCommand, error) {
	query := `
		INSERT INTO agent_commands (agent_id, command, timeout_seconds, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, agent_id, command, status, 
		          COALESCE(exit_code, 0), COALESCE(stdout, ''), COALESCE(stderr, ''), COALESCE(error, ''), 
		          timeout_seconds, created_at, started_at, completed_at, created_by`
	
	var cmd AgentCommand
	var exitCode int
	err := db.Pool.QueryRow(ctx, query, agentID, command, timeoutSeconds, createdBy).Scan(
		&cmd.ID, &cmd.AgentID, &cmd.Command, &cmd.Status, &exitCode, &cmd.Stdout,
		&cmd.Stderr, &cmd.Error, &cmd.TimeoutSeconds, &cmd.CreatedAt, &cmd.StartedAt,
		&cmd.CompletedAt, &cmd.CreatedBy,
	)
	if exitCode != 0 {
		cmd.ExitCode = &exitCode
	}
	return &cmd, err
}

// GetCommand returns command by ID
func (db *Database) GetCommand(ctx context.Context, id string) (*AgentCommand, error) {
	query := `
		SELECT id, agent_id, command, status, 
		       COALESCE(exit_code, 0), COALESCE(stdout, ''), COALESCE(stderr, ''), COALESCE(error, ''),
		       timeout_seconds, created_at, started_at, completed_at, created_by
		FROM agent_commands WHERE id = $1`
	
	var cmd AgentCommand
	var exitCode int
	err := db.Pool.QueryRow(ctx, query, id).Scan(
		&cmd.ID, &cmd.AgentID, &cmd.Command, &cmd.Status, &exitCode, &cmd.Stdout,
		&cmd.Stderr, &cmd.Error, &cmd.TimeoutSeconds, &cmd.CreatedAt, &cmd.StartedAt,
		&cmd.CompletedAt, &cmd.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	if exitCode != 0 {
		cmd.ExitCode = &exitCode
	}
	return &cmd, nil
}

// Service represents a discovered service on an agent
type Service struct {
	ID           string     `json:"id"`
	AgentID      string     `json:"agent_id"`
	Name         string     `json:"name"`
	DisplayName  string     `json:"display_name"`
	Status       string     `json:"status"`
	Enabled      bool       `json:"enabled"`
	Description  string     `json:"description,omitempty"`
	ServiceType  string     `json:"service_type"`
	DiscoveredAt time.Time  `json:"discovered_at"`
	LastSeenAt   time.Time  `json:"last_seen_at"`
}

// UpsertService creates or updates a service
func (db *Database) UpsertService(ctx context.Context, service *Service) error {
	query := `
		INSERT INTO services (agent_id, name, display_name, status, enabled, description, service_type, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
		ON CONFLICT (agent_id, name) 
		DO UPDATE SET 
			display_name = EXCLUDED.display_name,
			status = EXCLUDED.status,
			enabled = EXCLUDED.enabled,
			description = EXCLUDED.description,
			service_type = EXCLUDED.service_type,
			last_seen_at = NOW()`
	
	_, err := db.Pool.Exec(ctx, query, 
		service.AgentID, service.Name, service.DisplayName, 
		service.Status, service.Enabled, service.Description, service.ServiceType)
	return err
}

// GetServicesByAgent returns all services for a specific agent
func (db *Database) GetServicesByAgent(ctx context.Context, agentID string) ([]Service, error) {
	query := `
		SELECT id, agent_id, name, COALESCE(display_name, name), status, enabled, 
		       COALESCE(description, ''), COALESCE(service_type, 'unknown'), 
		       discovered_at, last_seen_at
		FROM services 
		WHERE agent_id = $1 
		ORDER BY name ASC`
	
	rows, err := db.Pool.Query(ctx, query, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var services []Service
	for rows.Next() {
		var s Service
		err := rows.Scan(
			&s.ID, &s.AgentID, &s.Name, &s.DisplayName, &s.Status, &s.Enabled,
			&s.Description, &s.ServiceType, &s.DiscoveredAt, &s.LastSeenAt,
		)
		if err != nil {
			return nil, err
		}
		services = append(services, s)
	}
	return services, nil
}

// GetService returns a specific service by ID
func (db *Database) GetService(ctx context.Context, id string) (*Service, error) {
	query := `
		SELECT id, agent_id, name, COALESCE(display_name, name), status, enabled,
		       COALESCE(description, ''), COALESCE(service_type, 'unknown'),
		       discovered_at, last_seen_at
		FROM services WHERE id = $1`
	
	var s Service
	err := db.Pool.QueryRow(ctx, query, id).Scan(
		&s.ID, &s.AgentID, &s.Name, &s.DisplayName, &s.Status, &s.Enabled,
		&s.Description, &s.ServiceType, &s.DiscoveredAt, &s.LastSeenAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// UpdateServiceStatus updates service status
func (db *Database) UpdateServiceStatus(ctx context.Context, id string, status string) error {
	query := `UPDATE services SET status = $1, last_seen_at = NOW() WHERE id = $2`
	_, err := db.Pool.Exec(ctx, query, status, id)
	return err
}

// DeleteStaleServices removes services not seen in last 24 hours
func (db *Database) DeleteStaleServices(ctx context.Context) error {
	query := `DELETE FROM services WHERE last_seen_at < NOW() - INTERVAL '24 hours'`
	_, err := db.Pool.Exec(ctx, query)
	return err
}

// CreateActivityLog creates a new activity log entry
func (db *Database) CreateActivityLog(ctx context.Context, log *AuditLog) error {
	var metadataJSON []byte
	var err error
	if log.Metadata != nil {
		metadataJSON, err = json.Marshal(log.Metadata)
		if err != nil {
			return err
		}
	}
	
	query := `
		INSERT INTO audit_log (
			event_type, actor, ip_address, user_agent,
			resource_type, resource_id, resource_name,
			action, status, message, error_details,
			agent_id, tenant_id, request_id, duration_ms, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING id, timestamp, created_at
	`
	err = db.Pool.QueryRow(ctx, query,
		log.EventType, log.Actor, log.IPAddress, log.UserAgent,
		log.ResourceType, log.ResourceID, log.ResourceName,
		log.Action, log.Status, log.Message, log.ErrorDetails,
		log.AgentID, log.TenantID, log.RequestID, log.DurationMs, metadataJSON,
	).Scan(&log.ID, &log.Timestamp, &log.CreatedAt)
	return err
}

// GetActivityLogsByAgent returns activity logs for a specific agent (last 100)
func (db *Database) GetActivityLogsByAgent(ctx context.Context, agentID string, limit int) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	
	query := `
		SELECT id, event_type, timestamp, actor,
		       ip_address, user_agent,
		       resource_type, resource_id, resource_name,
		       action, status, COALESCE(message, ''), error_details,
		       agent_id, tenant_id, request_id, duration_ms,
		       COALESCE(metadata::text, '{}'), created_at
		FROM audit_log
		WHERE agent_id = $1
		ORDER BY timestamp DESC
		LIMIT $2
	`
	
	rows, err := db.Pool.Query(ctx, query, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var logs []AuditLog
	for rows.Next() {
		var log AuditLog
		var metadataJSON string
		
		err := rows.Scan(
			&log.ID, &log.EventType, &log.Timestamp, &log.Actor,
			&log.IPAddress, &log.UserAgent,
			&log.ResourceType, &log.ResourceID, &log.ResourceName,
			&log.Action, &log.Status, &log.Message, &log.ErrorDetails,
			&log.AgentID, &log.TenantID, &log.RequestID, &log.DurationMs,
			&metadataJSON, &log.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		
		// Parse metadata JSON
		if metadataJSON != "" && metadataJSON != "{}" {
			if err := json.Unmarshal([]byte(metadataJSON), &log.Metadata); err != nil {
				log.Metadata = nil
			}
		}
		
		logs = append(logs, log)
	}
	
	return logs, rows.Err()
}

// GetPendingCommands returns pending commands for agent
func (db *Database) GetPendingCommands(ctx context.Context, agentID string) ([]AgentCommand, error) {
	query := `
		SELECT id, agent_id, command, status, 
		       COALESCE(exit_code, 0), COALESCE(stdout, ''), COALESCE(stderr, ''), COALESCE(error, ''),
		       timeout_seconds, created_at, started_at, completed_at, created_by
		FROM agent_commands 
		WHERE agent_id = $1 AND status = 'pending'
		ORDER BY created_at ASC
		LIMIT 10`
	
	rows, err := db.Pool.Query(ctx, query, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var commands []AgentCommand
	for rows.Next() {
		var cmd AgentCommand
		var exitCode int
		err := rows.Scan(
			&cmd.ID, &cmd.AgentID, &cmd.Command, &cmd.Status, &exitCode, &cmd.Stdout,
			&cmd.Stderr, &cmd.Error, &cmd.TimeoutSeconds, &cmd.CreatedAt, &cmd.StartedAt,
			&cmd.CompletedAt, &cmd.CreatedBy,
		)
		if err != nil {
			return nil, err
		}
		if exitCode != 0 {
			cmd.ExitCode = &exitCode
		}
		commands = append(commands, cmd)
	}
	return commands, nil
}

// UpdateCommandStatus updates command status to running
func (db *Database) UpdateCommandStatus(ctx context.Context, id, status string) error {
	query := `UPDATE agent_commands SET status = $1, started_at = NOW() WHERE id = $2`
	_, err := db.Pool.Exec(ctx, query, status, id)
	return err
}

// UpdateCommandResult updates command with execution result
func (db *Database) UpdateCommandResult(ctx context.Context, id string, exitCode int, stdout, stderr, errorMsg string) error {
	query := `
		UPDATE agent_commands 
		SET status = CASE WHEN $2 = 0 THEN 'completed' ELSE 'failed' END,
		    exit_code = $2, stdout = $3, stderr = $4, error = $5, completed_at = NOW()
		WHERE id = $1`
	_, err := db.Pool.Exec(ctx, query, id, exitCode, stdout, stderr, errorMsg)
	return err
}

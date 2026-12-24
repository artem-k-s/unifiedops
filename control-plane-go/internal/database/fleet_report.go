package database

import (
	"context"
	"fmt"
	"time"
)

// FleetHeartbeatWindow is the availability window used by the manager report. It
// matches the existing agent status rule so the report never invents a second
// definition of "online".
const FleetHeartbeatWindow = 2 * time.Minute

// FleetFreshWindow bounds "inventory is current" for the manager report.
const FleetFreshWindow = 24 * time.Hour

// FleetTrendDays is fixed: the manager MVP shows one week and accepts no range
// parameter, so a single request can never scan an unbounded period.
const FleetTrendDays = 7

// FleetReport is a read-only manager summary over existing fleet, inventory and
// Trivy data. Every counter is derived from stored rows; a zero value with
// Available=false means "no data", never "healthy".
type FleetReport struct {
	GeneratedAt     time.Time            `json:"generated_at"`
	Days            int                  `json:"days"`
	Scope           FleetScope           `json:"scope"`
	Devices         FleetDevices         `json:"devices"`
	Inventory       FleetInventory       `json:"inventory"`
	Vulnerabilities FleetVulnerabilities `json:"vulnerabilities"`
	Trend           FleetTrend           `json:"trend"`
}

type FleetScope struct {
	OrganizationID   *string `json:"organization_id"`
	OrganizationName string  `json:"organization_name,omitempty"`
	AllOrganizations bool    `json:"all_organizations"`
	HeartbeatSeconds int     `json:"heartbeat_window_seconds"`
	FreshnessHours   int     `json:"freshness_window_hours"`
}

type FleetDevices struct {
	Total        int  `json:"total"`
	Online       int  `json:"online"`
	Offline      int  `json:"offline"`
	Pending      int  `json:"pending"`
	Other        int  `json:"other"`
	Servers      int  `json:"servers"`
	Workstations int  `json:"workstations"`
	Undetermined int  `json:"undetermined"`
	Available    bool `json:"available"`
}

type FleetInventory struct {
	Fresh        int        `json:"fresh"`
	Stale        int        `json:"stale"`
	Missing      int        `json:"missing"`
	NewestAt     *time.Time `json:"newest_at,omitempty"`
	FreshPercent int        `json:"fresh_percent"`
	Available    bool       `json:"available"`
}

type FleetVulnerabilities struct {
	HostScans       int  `json:"host_scans"`
	ImageScans      int  `json:"image_scans"`
	HostsSeen       int  `json:"hosts_seen"`
	HostsUnscanned  int  `json:"hosts_unscanned"`
	Critical        int  `json:"critical"`
	High            int  `json:"high"`
	Medium          int  `json:"medium"`
	Low             int  `json:"low"`
	Unknown         int  `json:"unknown"`
	Excepted        int  `json:"excepted"`
	Available       bool `json:"available"`
	ScanDataPresent bool `json:"scan_data_present"`
}

// FleetTrendPoint is one real calendar day. Enrolled counts agent enrolments and
// Scans counts imported Trivy scans; nothing else is extrapolated.
type FleetTrendPoint struct {
	Day      string `json:"day"`
	Enrolled int    `json:"enrolled"`
	Scans    int    `json:"scans"`
}

type FleetTrend struct {
	Days      []FleetTrendPoint `json:"days"`
	Available bool              `json:"available"`
	Reason    string            `json:"reason,omitempty"`
}

const fleetDeviceQuery = `
	WITH scoped AS (
		SELECT a.id, a.status, a.last_heartbeat,
		       coalesce(nullif(a.os_name, ''), i.report #>> '{operating_system,name}') AS os_name,
		       coalesce(nullif(a.platform, ''), '') AS platform,
		       i.collected_at
		FROM agents a
		LEFT JOIN agent_inventory i
		  ON i.agent_id = a.id AND i.tenant_id = a.tenant_id AND i.organization_id = a.organization_id
		WHERE ($1::uuid IS NULL OR a.organization_id = $1) AND ` + visibleAgentScope + `
	)
	SELECT
		count(*),
		count(*) FILTER (WHERE status = 'active'
			AND last_heartbeat >= statement_timestamp() - interval '2 minutes'),
		count(*) FILTER (WHERE status = 'active'
			AND (last_heartbeat IS NULL OR last_heartbeat < statement_timestamp() - interval '2 minutes')),
		count(*) FILTER (WHERE status = 'pending'),
		count(*) FILTER (WHERE status NOT IN ('active', 'pending')),
		count(*) FILTER (WHERE lower(coalesce(os_name, '')) LIKE '%server%'
			OR lower(coalesce(platform, '')) = 'linux'),
		count(*) FILTER (WHERE lower(coalesce(platform, '')) = 'windows'
			AND lower(coalesce(os_name, '')) NOT LIKE '%server%'),
		count(*) FILTER (WHERE collected_at IS NOT NULL
			AND collected_at >= statement_timestamp() - interval '24 hours'),
		count(*) FILTER (WHERE collected_at IS NOT NULL
			AND collected_at < statement_timestamp() - interval '24 hours'),
		count(*) FILTER (WHERE collected_at IS NULL),
		max(collected_at)
	FROM scoped
`

const fleetVulnerabilityQuery = `
	WITH scoped_agents AS (
		SELECT a.id FROM agents a
		WHERE ($1::uuid IS NULL OR a.organization_id = $1) AND ` + visibleAgentScope + `
	), hosts AS (
		SELECT v.id FROM inventory_assets v
		JOIN scoped_agents sa ON sa.id = v.agent_id
		WHERE v.kind = 'host' AND v.retired_at IS NULL
	), host_scans AS (
		SELECT s.asset_id, s.findings FROM trivy_host_scans s JOIN hosts h ON h.id = s.asset_id
	), image_scans AS (
		SELECT s.asset_id, s.findings FROM trivy_image_scans s
		JOIN inventory_assets v ON v.id = s.asset_id AND v.provider = 'docker'
		  AND v.kind = 'docker_image' AND v.retired_at IS NULL
		JOIN scoped_agents sa ON sa.id = v.agent_id
	), host_findings AS (
		SELECT f.severity, false AS excepted
		FROM host_scans s CROSS JOIN LATERAL jsonb_to_recordset(s.findings) AS f(severity text)
	), image_findings AS (
		SELECT f.severity, EXISTS(` + activeTrivyExceptionLookup + `) AS excepted
		FROM image_scans s
		CROSS JOIN LATERAL jsonb_to_recordset(s.findings) AS f(` + trivyFindingColumns + `)
	), findings AS (
		SELECT severity, excepted FROM host_findings
		UNION ALL
		SELECT severity, excepted FROM image_findings
	)
	SELECT
		(SELECT count(*) FROM host_scans),
		(SELECT count(*) FROM image_scans),
		(SELECT count(*) FROM hosts),
		(SELECT count(*) FROM hosts h
			WHERE NOT EXISTS (SELECT 1 FROM trivy_host_scans s WHERE s.asset_id = h.id)),
		(SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'CRITICAL'),
		(SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'HIGH'),
		(SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'MEDIUM'),
		(SELECT count(*) FROM findings WHERE NOT excepted AND severity = 'LOW'),
		(SELECT count(*) FROM findings WHERE NOT excepted
			AND severity NOT IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
		(SELECT count(*) FROM findings WHERE excepted)
`

const fleetTrendQuery = `
	WITH scoped_agents AS (
		SELECT a.id, a.registered_at FROM agents a
		WHERE ($1::uuid IS NULL OR a.organization_id = $1) AND ` + visibleAgentScope + `
	), days AS (
		SELECT generate_series(
			date_trunc('day', statement_timestamp()) - interval '6 days',
			date_trunc('day', statement_timestamp()), interval '1 day')::date AS day
	), enrolled AS (
		SELECT registered_at::date AS day, count(*) AS total FROM scoped_agents GROUP BY 1
	), scanned AS (
		SELECT day, sum(total) AS total FROM (
			SELECT s.imported_at::date AS day, count(*) AS total
			FROM trivy_host_scans s
			JOIN inventory_assets v ON v.id = s.asset_id
			JOIN scoped_agents sa ON sa.id = v.agent_id
			GROUP BY 1
			UNION ALL
			SELECT s.imported_at::date AS day, count(*) AS total
			FROM trivy_image_scans s
			JOIN inventory_assets v ON v.id = s.asset_id
			JOIN scoped_agents sa ON sa.id = v.agent_id
			GROUP BY 1
		) unions GROUP BY day
	)
	SELECT to_char(d.day, 'YYYY-MM-DD'), coalesce(e.total, 0), coalesce(s.total, 0)
	FROM days d
	LEFT JOIN enrolled e ON e.day = d.day
	LEFT JOIN scanned s ON s.day = d.day
	ORDER BY d.day
`

// GetFleetReport builds the manager summary for one tenant. organizationID
// narrows the scope and must already be authorized by the caller. viewerID
// restricts a non-admin user to their active organizations, exactly like every
// other read path, and the restriction happens inside SQL.
func (db *Database) GetFleetReport(ctx context.Context, tenantID string, organizationID, viewerID *string) (FleetReport, error) {
	report := FleetReport{
		GeneratedAt: time.Now().UTC(),
		Days:        FleetTrendDays,
		Scope: FleetScope{
			OrganizationID:   organizationID,
			AllOrganizations: organizationID == nil,
			HeartbeatSeconds: int(FleetHeartbeatWindow.Seconds()),
			FreshnessHours:   int(FleetFreshWindow.Hours()),
		},
	}
	var servers, workstations int
	if err := db.Pool.QueryRow(ctx, fleetDeviceQuery, organizationID, tenantID, viewerID).Scan(
		&report.Devices.Total, &report.Devices.Online, &report.Devices.Offline, &report.Devices.Pending,
		&report.Devices.Other, &servers, &workstations,
		&report.Inventory.Fresh, &report.Inventory.Stale, &report.Inventory.Missing,
		&report.Inventory.NewestAt,
	); err != nil {
		return FleetReport{}, err
	}
	// Every device must land in exactly one state bucket; a silent remainder would
	// make the manager summary add up to less than the total.
	if sum := report.Devices.Online + report.Devices.Offline + report.Devices.Pending + report.Devices.Other; sum != report.Devices.Total {
		return FleetReport{}, fmt.Errorf("fleet report: device states sum to %d, total is %d", sum, report.Devices.Total)
	}
	report.Devices.Servers = servers
	report.Devices.Workstations = workstations
	report.Devices.Undetermined = report.Devices.Total - servers - workstations
	report.Devices.Available = report.Devices.Total > 0

	if report.Inventory.Fresh+report.Inventory.Stale > 0 {
		total := report.Inventory.Fresh + report.Inventory.Stale + report.Inventory.Missing
		report.Inventory.FreshPercent = report.Inventory.Fresh * 100 / total
	}
	report.Inventory.Available = report.Inventory.Fresh+report.Inventory.Stale+report.Inventory.Missing > 0

	vuln := &report.Vulnerabilities
	if err := db.Pool.QueryRow(ctx, fleetVulnerabilityQuery, organizationID, tenantID, viewerID).Scan(
		&vuln.HostScans, &vuln.ImageScans, &vuln.HostsSeen, &vuln.HostsUnscanned,
		&vuln.Critical, &vuln.High, &vuln.Medium, &vuln.Low, &vuln.Unknown, &vuln.Excepted,
	); err != nil {
		return FleetReport{}, err
	}
	vuln.ScanDataPresent = vuln.HostScans > 0 || vuln.ImageScans > 0
	vuln.Available = vuln.HostsSeen > 0 || vuln.ScanDataPresent

	rows, err := db.Pool.Query(ctx, fleetTrendQuery, organizationID, tenantID, viewerID)
	if err != nil {
		return FleetReport{}, err
	}
	defer rows.Close()
	var observed int
	for rows.Next() {
		var point FleetTrendPoint
		if err := rows.Scan(&point.Day, &point.Enrolled, &point.Scans); err != nil {
			return FleetReport{}, err
		}
		observed += point.Enrolled + point.Scans
		report.Trend.Days = append(report.Trend.Days, point)
	}
	if err := rows.Err(); err != nil {
		return FleetReport{}, err
	}
	// A trend is shown only when real history exists in the window. An empty
	// week stays empty instead of being filled with zeros that look like a drop.
	if observed > 0 {
		report.Trend.Available = true
	} else {
		report.Trend.Days = nil
		report.Trend.Reason = "no_history"
	}
	return report, nil
}

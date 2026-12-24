package audit

import (
	"encoding/json"
	"errors"
	"time"
)

var errRow = errors.New("audit: event cannot be mapped to audit_events")

// Row is the column projection of a validated Event for audit_events in schema
// 027. It is a pure value: this package still performs no persistence, delivery,
// authorization or transport work, and Row must be bound by an approved writer.
// Nullable columns use pointers so an absent identity becomes SQL NULL instead of
// an empty string that the audit_identity CHECK would reject.
type Row struct {
	SchemaVersion  int             `json:"schema_version"`
	EventID        string          `json:"event_id"`
	OccurredAt     time.Time       `json:"occurred_at"`
	CorrelationID  string          `json:"correlation_id"`
	OperationID    string          `json:"operation_id"`
	ActorType      string          `json:"actor_type"`
	ActorID        *string         `json:"actor_id"`
	TenantID       *string         `json:"tenant_id"`
	OrganizationID *string         `json:"organization_id"`
	TargetType     string          `json:"target_type"`
	TargetID       *string         `json:"target_id"`
	Action         string          `json:"action"`
	Result         string          `json:"result"`
	ReasonCode     *string         `json:"reason_code"`
	Source         string          `json:"source"`
	Metadata       json.RawMessage `json:"metadata"`
}

// EventRow maps a validated event onto audit_events columns. persisted_at keeps
// its database default and request_id stays NULL until an approved writer sets it.
func (e Event) EventRow() (Row, error) {
	if !e.data.valid() {
		return Row{}, errRow
	}
	// Reuse the event serializer so the stored metadata is the validated object.
	raw, err := e.MarshalJSON()
	if err != nil {
		return Row{}, errRow
	}
	var decoded struct {
		SchemaVersion  int             `json:"schema_version"`
		EventID        string          `json:"event_id"`
		OccurredAt     time.Time       `json:"occurred_at"`
		CorrelationID  string          `json:"correlation_id"`
		OperationID    string          `json:"operation_id"`
		ActorType      string          `json:"actor_type"`
		ActorID        string          `json:"actor_id"`
		TenantID       string          `json:"tenant_id"`
		OrganizationID string          `json:"organization_id"`
		TargetType     string          `json:"target_type"`
		TargetID       string          `json:"target_id"`
		Action         string          `json:"action"`
		Result         string          `json:"result"`
		ReasonCode     string          `json:"reason_code"`
		Source         string          `json:"source"`
		Metadata       json.RawMessage `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Row{}, errRow
	}
	if len(decoded.Metadata) == 0 || decoded.Metadata[0] != '{' {
		return Row{}, errRow
	}
	row := Row{
		SchemaVersion:  decoded.SchemaVersion,
		EventID:        decoded.EventID,
		OccurredAt:     decoded.OccurredAt,
		CorrelationID:  decoded.CorrelationID,
		OperationID:    decoded.OperationID,
		ActorType:      decoded.ActorType,
		ActorID:        nullable(decoded.ActorID),
		TenantID:       nullable(decoded.TenantID),
		OrganizationID: nullable(decoded.OrganizationID),
		TargetType:     decoded.TargetType,
		TargetID:       nullable(decoded.TargetID),
		Action:         decoded.Action,
		Result:         decoded.Result,
		ReasonCode:     nullable(decoded.ReasonCode),
		Source:         decoded.Source,
		Metadata:       decoded.Metadata,
	}
	// A user action always carries the full identity; only unknown login keeps NULLs.
	if row.ActorType != "unknown" &&
		(row.ActorID == nil || row.TenantID == nil || row.TargetID == nil) {
		return Row{}, errRow
	}
	if row.ActorType == "unknown" &&
		(row.ActorID != nil || row.TenantID != nil || row.OrganizationID != nil || row.TargetID != nil) {
		return Row{}, errRow
	}
	// attempt and success never carry a reason; other results always do.
	if (row.Result == string(Attempt) || row.Result == string(Success)) != (row.ReasonCode == nil) {
		return Row{}, errRow
	}
	if row.SchemaVersion != 1 || !generatedID(row.EventID) || !generatedID(row.CorrelationID) ||
		!generatedID(row.OperationID) || row.OccurredAt.Location() != time.UTC {
		return Row{}, errRow
	}
	return row, nil
}

func nullable(value string) *string {
	if value == "" {
		return nil
	}
	field := value
	return &field
}

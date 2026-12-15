// Package audit constructs validated, outbound-only audit events. Callers must
// resolve actor, tenant and target IDs from trusted server state. Format checks
// and typed allowlists cannot prove provenance or exclude secrets disguised as
// valid identifiers. Never log raw Input. This package performs no authorization,
// persistence, delivery or transport integration.
package audit

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"
)

// Action selects the target, identity and metadata rules for schema version 1.
type Action string

const (
	Login        Action = "auth.login"
	ChangeRole   Action = "user.role_change"
	ApproveAgent Action = "agent.approve"
)

// Result describes a single observation, including uncertain completion.
type Result string

const (
	Attempt Result = "attempt"
	Success Result = "success"
	Denied  Result = "denied"
	Failed  Result = "failed"
	Unknown Result = "unknown"
)

// Input describes a human action from web or REST. Use unknown with empty
// identity fields only before login establishes identity. TargetID is a resource
// UUID, never a session token. OrganizationID is optional for tenant-wide actions.
type Input struct {
	ActorType      string   `json:"actor_type"`
	ActorID        string   `json:"actor_id"`
	TenantID       string   `json:"tenant_id"`
	OrganizationID string   `json:"organization_id"`
	TargetType     string   `json:"target_type"`
	TargetID       string   `json:"target_id"`
	Action         Action   `json:"action"`
	Result         Result   `json:"result"`
	ReasonCode     string   `json:"reason_code"`
	Source         string   `json:"source"`
	Metadata       Metadata `json:"metadata"`
}

// MarshalJSON prevents unvalidated input from being used as an audit event.
func (Input) MarshalJSON() ([]byte, error) { return nil, errEvent }

// UnmarshalJSON prevents binding request bodies directly to trusted identity fields.
func (*Input) UnmarshalJSON([]byte) error { return errEvent }

type wireInput Input

type record struct {
	SchemaVersion int       `json:"schema_version"`
	EventID       string    `json:"event_id"`
	OccurredAt    time.Time `json:"occurred_at"`
	CorrelationID string    `json:"correlation_id"`
	OperationID   string    `json:"operation_id"`
	wireInput
}

// Event is immutable after construction. Its JSON representation is versioned.
type Event struct{ data record }

var errEvent = errors.New("audit: invalid event")

func (r record) valid() bool {
	if r.SchemaVersion != 1 || r.OccurredAt.IsZero() || r.OccurredAt.Location() != time.UTC ||
		!generatedID(r.EventID) || !generatedID(r.CorrelationID) || !generatedID(r.OperationID) ||
		r.EventID == r.CorrelationID || r.EventID == r.OperationID || r.OperationID == r.CorrelationID {
		return false
	}
	if r.Source != "web" && r.Source != "rest" || !r.Metadata.validFor(r.Action) {
		return false
	}
	switch r.Result {
	case Attempt, Success:
		if r.ReasonCode != "" {
			return false
		}
	case Denied:
		if r.ReasonCode != "forbidden" && !(r.Action == Login && r.ReasonCode == "invalid_credentials") {
			return false
		}
	case Failed, Unknown:
		if r.ReasonCode != "internal_error" {
			return false
		}
	default:
		return false
	}
	if r.ActorType == "unknown" {
		return r.Action == Login && r.Result != Success && r.ActorID == "" && r.TenantID == "" && r.OrganizationID == "" && r.TargetType == "session" && r.TargetID == ""
	}
	if r.ActorType != "user" || !validID(r.ActorID) || !validID(r.TenantID) || !validID(r.TargetID) ||
		(r.OrganizationID != "" && !validID(r.OrganizationID)) {
		return false
	}
	switch r.Action {
	case Login:
		return r.TargetType == "session"
	case ChangeRole:
		return r.TargetType == "user"
	case ApproveAgent:
		return r.TargetType == "agent"
	}
	return false
}

// NewEvent captures a UTC timestamp and a fresh event ID. Reuse the resulting
// value for retries. Each observation within an operation gets its own event.
func NewEvent(ctx context.Context, op Operation, in Input) (Event, error) {
	return newEvent(ctx, op, in, time.Now())
}

func newEvent(ctx context.Context, op Operation, in Input, now time.Time) (Event, error) {
	correlation, ok := CorrelationID(ctx)
	if !ok {
		return Event{}, errEvent
	}
	id, err := generateID(rand.Reader)
	if err != nil {
		return Event{}, err
	}
	e := Event{record{SchemaVersion: 1, EventID: id, OccurredAt: now.UTC(), CorrelationID: correlation, OperationID: op.id, wireInput: wireInput(in)}}
	if !e.data.valid() {
		return Event{}, errEvent
	}
	return e, nil
}

// MarshalJSON revalidates the whole event, including zero values.
func (e Event) MarshalJSON() ([]byte, error) {
	if !e.data.valid() {
		return nil, errEvent
	}
	return json.Marshal(e.data)
}

// UnmarshalJSON rejects externally supplied event identities.
func (*Event) UnmarshalJSON([]byte) error { return errEvent }

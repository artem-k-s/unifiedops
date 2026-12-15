package audit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const userID = "00000000-0000-4000-8000-000000000001"
const tenantID = "00000000-0000-4000-8000-000000000002"

func loginInput() Input {
	return Input{ActorType: "user", ActorID: userID, TenantID: tenantID, TargetType: "session", TargetID: userID, Action: Login, Result: Success, Source: "web", Metadata: Metadata{Method: "password"}}
}

func TestEvent(t *testing.T) {
	ctx, err := NewCorrelation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	op, err := NewOperation()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 30, 0, 0, time.FixedZone("local", 3600))
	e, err := newEvent(ctx, op, loginInput(), now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		SchemaVersion int       `json:"schema_version"`
		EventID       string    `json:"event_id"`
		OccurredAt    time.Time `json:"occurred_at"`
		OperationID   string    `json:"operation_id"`
		CorrelationID string    `json:"correlation_id"`
	}
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	id, _ := CorrelationID(ctx)
	if data.SchemaVersion != 1 || data.CorrelationID != id || data.OperationID == id || !data.OccurredAt.Equal(now) || data.OccurredAt.Location() != time.UTC || !validID(data.EventID) {
		t.Fatal("invalid contract")
	}
	again, _ := json.Marshal(e)
	if string(again) != string(b) {
		t.Fatal("unstable event")
	}
	other, err := NewEvent(ctx, op, loginInput())
	if err != nil || other.data.EventID == data.EventID || other.data.OperationID != data.OperationID {
		t.Fatal("operation continuity")
	}
	if json.Unmarshal(b, &e) == nil {
		t.Fatal("external event accepted")
	}
}

func TestInvalidEvent(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	if _, err := NewEvent(context.Background(), op, loginInput()); err == nil {
		t.Fatal("missing correlation")
	}
	if _, err := NewEvent(ctx, Operation{}, loginInput()); err == nil {
		t.Fatal("empty operation")
	}
	for _, change := range []func(*record){
		func(r *record) { r.SchemaVersion++ }, func(r *record) { r.EventID = "" }, func(r *record) { r.OperationID = r.CorrelationID },
		func(r *record) { r.OccurredAt = time.Time{} }, func(r *record) { r.TargetID = "bad" }, func(r *record) { r.OrganizationID = "bad" },
		func(r *record) { r.Action = "canary" }, func(r *record) { r.Source = "canary" }, func(r *record) { r.Result = "canary" },
		func(r *record) { r.ReasonCode = "canary" }, func(r *record) { r.ActorID = "" }, func(r *record) { r.TenantID = "" },
		func(r *record) { r.ActorType = "unknown" }, func(r *record) { r.TargetType = "agent" }, func(r *record) { r.Metadata = Metadata{Role: "admin"} },
	} {
		e, err := NewEvent(ctx, op, loginInput())
		if err != nil {
			t.Fatal(err)
		}
		change(&e.data)
		if b, err := json.Marshal(e); err == nil || len(b) > 0 || strings.Contains(err.Error(), "canary") {
			t.Fatal("invalid serialization")
		}
	}
}

func TestIdentityAndResults(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	in := loginInput()
	in.ActorType = "unknown"
	in.ActorID = ""
	in.TenantID = ""
	in.TargetID = ""
	for _, result := range []Result{Attempt, Denied, Failed, Unknown, Success} {
		in.Result = result
		in.ReasonCode = ""
		if result == Denied {
			in.ReasonCode = "invalid_credentials"
		}
		if result == Failed || result == Unknown {
			in.ReasonCode = "internal_error"
		}
		_, err := NewEvent(ctx, op, in)
		if (err == nil) == (result == Success) {
			t.Fatalf("unexpected result %s", result)
		}
	}
	in = loginInput()
	in.Action = ChangeRole
	in.TargetType = "user"
	in.Metadata = Metadata{Role: "operator"}
	if _, err := NewEvent(ctx, op, in); err != nil {
		t.Fatal(err)
	}
	in.Action = ApproveAgent
	in.TargetType = "agent"
	in.Metadata = Metadata{}
	if _, err := NewEvent(ctx, op, in); err != nil {
		t.Fatal(err)
	}
	in.ActorType = "unknown"
	in.TenantID = ""
	in.ActorID = ""
	in.Result = Denied
	in.ReasonCode = "forbidden"
	if _, err := NewEvent(ctx, op, in); err == nil {
		t.Fatal("unidentified privilege change")
	}
}

func TestUntrustedInput(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	in := loginInput()
	in.ActorID = "canary"
	if _, err := NewEvent(ctx, op, in); err == nil || strings.Contains(err.Error(), "canary") {
		t.Fatal("constructor accepted unsafe input")
	}
	if b, err := json.Marshal(in); err == nil || len(b) != 0 || strings.Contains(err.Error(), "canary") {
		t.Fatal("input bypass")
	}
	if json.Unmarshal([]byte("{}"), &in) == nil {
		t.Fatal("request binding")
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", strings.Repeat("x", 36), "00000000-0000-4000-8000-00000000000A"} {
		if validID(id) {
			t.Fatal("invalid UUID")
		}
	}
}

package audit

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// QA-03: the serialized event keeps exactly the sixteen documented fields. A new
// field, a renamed field or a dropped field must fail this test, not reach a
// schema that cannot store it.
func TestEventJSONContract(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	e, err := NewEvent(ctx, op, loginInput())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	expected := []string{
		"action", "actor_id", "actor_type", "correlation_id", "event_id", "metadata",
		"occurred_at", "operation_id", "organization_id", "reason_code", "result",
		"schema_version", "source", "target_id", "target_type", "tenant_id",
	}
	got := make([]string, 0, len(fields))
	for name := range fields {
		got = append(got, name)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("event contract changed: %v", got)
	}
	// Absent identity must serialize as an empty string, never as a fabricated ID.
	var identity struct {
		OrganizationID string `json:"organization_id"`
		ReasonCode     string `json:"reason_code"`
	}
	if err := json.Unmarshal(raw, &identity); err != nil {
		t.Fatal(err)
	}
	if identity.OrganizationID != "" || identity.ReasonCode != "" {
		t.Fatal("successful login invented an organization or a reason code")
	}
}

// QA-02: every result/reason_code pairing outside the approved set is rejected
// permanently, including the cross-action case that only auth.login may deny with
// invalid_credentials.
func TestReasonCodeNegativeMatrix(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	cases := []struct {
		name    string
		action  Action
		result  Result
		reason  string
		target  string
		allowed bool
	}{
		{"attempt without reason", Login, Attempt, "", "session", true},
		{"success without reason", Login, Success, "", "session", true},
		{"denied forbidden", Login, Denied, "forbidden", "session", true},
		{"denied invalid credentials", Login, Denied, "invalid_credentials", "session", true},
		{"denied without reason", Login, Denied, "", "session", false},
		{"denied internal error", Login, Denied, "internal_error", "session", false},
		{"success with reason", Login, Success, "forbidden", "session", false},
		{"attempt with reason", Login, Attempt, "forbidden", "session", false},
		{"failed without reason", Login, Failed, "", "session", false},
		{"failed forbidden", Login, Failed, "forbidden", "session", false},
		{"failed internal error", Login, Failed, "internal_error", "session", true},
		{"unknown without reason", Login, Unknown, "", "session", false},
		{"unknown internal error", Login, Unknown, "internal_error", "session", true},
		{"unknown invalid credentials", Login, Unknown, "invalid_credentials", "session", false},
		{"role change invalid credentials", ChangeRole, Denied, "invalid_credentials", "user", false},
		{"role change forbidden", ChangeRole, Denied, "forbidden", "user", true},
		{"role change success", ChangeRole, Success, "", "user", true},
		{"agent approve success", ApproveAgent, Success, "", "agent", true},
		{"agent approve denied", ApproveAgent, Denied, "forbidden", "agent", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{
				ActorType: "user", ActorID: userID, TenantID: tenantID,
				TargetType: tc.target, TargetID: userID,
				Action: tc.action, Result: tc.result, ReasonCode: tc.reason,
				Source: "web",
			}
			switch tc.action {
			case ChangeRole:
				in.Metadata = Metadata{Role: "operator"}
			case Login:
				in.Metadata = Metadata{Method: "password"}
			}
			_, err := NewEvent(ctx, op, in)
			if allowed := err == nil; allowed != tc.allowed {
				t.Fatalf("result=%s reason=%q allowed=%t, want %t (%v)", tc.result, tc.reason, allowed, tc.allowed, err)
			}
		})
	}
}

// QA-01: mapping to audit_events must turn an absent identity and an absent
// reason_code into SQL NULL, and must keep every populated value unchanged.
func TestEventRowMapping(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	e, err := NewEvent(ctx, op, loginInput())
	if err != nil {
		t.Fatal(err)
	}
	row, err := e.EventRow()
	if err != nil {
		t.Fatal(err)
	}
	if row.ActorID == nil || row.TenantID == nil || row.TargetID == nil {
		t.Fatal("user identity was not preserved")
	}
	if *row.ActorID != userID || *row.TenantID != tenantID {
		t.Fatal("mapped identity differs")
	}
	if row.OrganizationID != nil {
		t.Fatal("tenant-wide action produced an organization")
	}
	if row.ReasonCode != nil {
		t.Fatal("success produced a reason_code")
	}
	if string(row.Metadata) != `{"method":"password"}` {
		t.Fatalf("metadata not preserved: %s", row.Metadata)
	}
	if row.OccurredAt.Location() != time.UTC || row.SchemaVersion != 1 {
		t.Fatal("mapped event header differs")
	}

	// Unknown identity before login must stay fully NULL.
	in := Input{ActorType: "unknown", TargetType: "session", Action: Login,
		Result: Denied, ReasonCode: "invalid_credentials", Source: "web", Metadata: Metadata{Method: "password"}}
	anonymous, err := NewEvent(ctx, op, in)
	if err != nil {
		t.Fatal(err)
	}
	anonymousRow, err := anonymous.EventRow()
	if err != nil {
		t.Fatal(err)
	}
	for name, column := range map[string]*string{
		"actor_id": anonymousRow.ActorID, "tenant_id": anonymousRow.TenantID,
		"organization_id": anonymousRow.OrganizationID, "target_id": anonymousRow.TargetID,
	} {
		if column != nil {
			t.Fatalf("unknown identity mapped %s as a value", name)
		}
	}
	if anonymousRow.ActorType != "unknown" || *anonymousRow.ReasonCode != "invalid_credentials" {
		t.Fatal("unknown identity mapping lost required values")
	}

	// failed and unknown results keep a mandatory reason_code.
	failedInput := loginInput()
	failedInput.Result = Failed
	failedInput.ReasonCode = "internal_error"
	failed, err := NewEvent(ctx, op, failedInput)
	if err != nil {
		t.Fatal(err)
	}
	failedRow, err := failed.EventRow()
	if err != nil || failedRow.ReasonCode == nil || *failedRow.ReasonCode != "internal_error" {
		t.Fatalf("failed reason_code was dropped: %v", err)
	}
}

// QA-01: the mapped projection must match the real audit_events columns. This
// reads the immutable migration so any future schema change fails here first.
func TestEventRowSchemaParity(t *testing.T) {
	const path = "../../../go-deployment/configs/migrations/027_audit_persistence.sql"
	sql, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read audit schema: %v", err)
	}
	body := string(sql)
	start := strings.Index(body, "CREATE TABLE public.audit_events (")
	end := strings.Index(body[start:], "\n);")
	if start < 0 || end < 0 {
		t.Fatal("audit_events definition not found")
	}
	definition := body[start : start+end]
	column := regexp.MustCompile(`(?m)^    ([a-z_]+) (uuid|smallint|timestamptz|varchar|jsonb)`)
	columns := map[string]bool{}
	for _, match := range column.FindAllStringSubmatch(definition, -1) {
		columns[match[1]] = true
	}
	if len(columns) == 0 {
		t.Fatal("no audit_events columns parsed")
	}

	// Every mapped field must exist in the table under the same name.
	mapped := map[string]bool{}
	rowType := reflect.TypeOf(Row{})
	for i := 0; i < rowType.NumField(); i++ {
		tag := rowType.Field(i).Tag.Get("json")
		if tag == "" {
			t.Fatalf("Row field %s has no column tag", rowType.Field(i).Name)
		}
		mapped[tag] = true
		if !columns[tag] {
			t.Fatalf("mapped column %q is absent from audit_events", tag)
		}
	}
	// The table may only add columns the writer stage owns explicitly.
	for column := range columns {
		if mapped[column] || column == "request_id" || column == "persisted_at" {
			continue
		}
		t.Fatalf("audit_events column %q has no mapping or documented owner", column)
	}
	if mapped["request_id"] || mapped["persisted_at"] {
		t.Fatal("writer-owned columns must not be mapped by this package")
	}
	// Nullable identity columns must be the ones audit_identity can NULL out.
	for _, column := range []string{"actor_id", "tenant_id", "organization_id", "target_id"} {
		if !columns[column] {
			t.Fatalf("nullable column %q missing from schema", column)
		}
	}
}

// QA-01: a stored row must round-trip back to the original event contract.
func TestEventRowRoundTrip(t *testing.T) {
	ctx, _ := NewCorrelation(context.Background())
	op, _ := NewOperation()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("west", -7*3600))
	e, err := newEvent(ctx, op, loginInput(), now)
	if err != nil {
		t.Fatal(err)
	}
	row, err := e.EventRow()
	if err != nil {
		t.Fatal(err)
	}
	_, err = json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	// Rebuild the wire event from the row as a writer would.
	restored := struct {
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
	}{}
	encoded, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	original, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]json.RawMessage
	if err := json.Unmarshal(original, &want); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"schema_version", "event_id", "correlation_id", "operation_id", "actor_type", "target_type", "action", "result", "source"} {
		var stored any
		switch field {
		case "schema_version":
			stored = restored.SchemaVersion
		case "event_id":
			stored = restored.EventID
		case "correlation_id":
			stored = restored.CorrelationID
		case "operation_id":
			stored = restored.OperationID
		case "actor_type":
			stored = restored.ActorType
		case "target_type":
			stored = restored.TargetType
		case "action":
			stored = restored.Action
		case "result":
			stored = restored.Result
		case "source":
			stored = restored.Source
		}
		storedJSON, err := json.Marshal(stored)
		if err != nil {
			t.Fatal(err)
		}
		if string(storedJSON) != string(want[field]) {
			t.Fatalf("round trip changed %s: %s != %s", field, storedJSON, want[field])
		}
	}
	if !restored.OccurredAt.Equal(now) || restored.OccurredAt.Location() != time.UTC {
		t.Fatal("round trip changed occurred_at")
	}
	if string(restored.Metadata) != string(want["metadata"]) {
		t.Fatal("round trip changed metadata")
	}
}

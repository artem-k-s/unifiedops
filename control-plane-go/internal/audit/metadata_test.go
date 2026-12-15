package audit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMetadata(t *testing.T) {
	for _, tc := range []struct {
		action Action
		raw    string
	}{
		{Login, `{"method":"password"}`}, {ChangeRole, `{"role":"admin"}`}, {ApproveAgent, "{}"},
	} {
		m, err := DecodeMetadata(tc.action, []byte(tc.raw))
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(m)
		if err != nil || string(b) != tc.raw {
			t.Fatal("unexpected encoding")
		}
	}
}

func TestRejectMetadata(t *testing.T) {
	for _, raw := range []string{
		`{"method":"password","extra":"canary"}`, `{"Method":"password"}`, `{"role":"admin"}`,
		`{"method":42}`, `{"method":null}`, `{"method":true}`, `{"method":[]}`, `{"method":{"nested":"canary"}}`,
		`{"method":"password","method":"password"}`, `{"method":"password"} {}`, `{"method":"password"`,
		"null", "[]", "{}", strings.Repeat(" ", maxMetadataBytes) + `{"method":"password"}`,
		`{"method":"` + strings.Repeat("x", maxFieldBytes+1) + `"}`,
	} {
		if _, err := DecodeMetadata(Login, []byte(raw)); err == nil || strings.Contains(err.Error(), "canary") {
			t.Fatal("unsafe decode")
		}
	}
	for _, secret := range []string{"password-canary", "hash-canary", "api-key-canary", "enrollment-canary", "session-canary", "Cookie: canary", "Bearer canary", "private-key-canary", "postgres://canary", "output-canary"} {
		m := Metadata{Method: secret}
		if b, err := json.Marshal(m); err == nil || len(b) != 0 || strings.Contains(err.Error(), "canary") {
			t.Fatal("unsafe marshal")
		}
	}
}

func TestDirectDecode(t *testing.T) {
	var m Metadata
	if json.Unmarshal([]byte(`{"role":"admin"}`), &m) == nil {
		t.Fatal("missing action")
	}
	if _, err := DecodeMetadata(Login, []byte(`{"unknown":"canary"}`)); err == nil || strings.Contains(err.Error(), "canary") {
		t.Fatal("unknown field")
	}
}

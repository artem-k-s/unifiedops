package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ai-devops/control-plane/internal/database"
)

func testTrivyExceptions(t *testing.T, env *TestEnvironment, tenant, org, assetID string, reader, operator *TestUser) {
	t.Helper()
	admin := env.CreateTestUser(t, tenant, "exception-admin", "exception-admin@example.test", "admin")
	otherTenant := env.CreateTestTenant(t, "Foreign Exceptions Tenant")
	outsider := env.CreateTestUser(t, otherTenant, "exception-outsider", "exception-outsider@example.test", "admin")
	env.LoginUser(t, admin)
	env.LoginUser(t, outsider)

	prefix := "/api/v1/assets/" + assetID
	path := prefix + "/finding-exceptions"
	readFindings := func(user *TestUser, query string, status int) database.TrivyImageFindingsPage {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, prefix+"/findings"+query, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, status)
		var findings database.TrivyImageFindingsPage
		if status == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&findings); err != nil {
				t.Fatal(err)
			}
			if findings.Findings == nil {
				t.Fatal("expected an array for findings")
			}
		}
		return findings
	}
	readHistory := func(user *TestUser, query string, status int) database.TrivyExceptionsPage {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, path+query, user)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, status)
		var history database.TrivyExceptionsPage
		if status == http.StatusOK {
			if err := json.NewDecoder(response.Body).Decode(&history); err != nil {
				t.Fatal(err)
			}
			if history.Entries == nil {
				t.Fatal("expected an array for history")
			}
		}
		return history
	}
	readSummary := func() database.TrivySummary {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/security/trivy/summary?organization_id="+org, reader)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, http.StatusOK)
		var summary database.TrivySummary
		if err := json.NewDecoder(response.Body).Decode(&summary); err != nil {
			t.Fatal(err)
		}
		return summary
	}

	readImageFixes := func() database.TrivyFixPage {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet,
			"/api/v1/security/trivy/fixes?kind=docker_image&organization_id="+org, reader)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, http.StatusOK)
		var fixes database.TrivyFixPage
		if err := json.NewDecoder(response.Body).Decode(&fixes); err != nil {
			t.Fatal(err)
		}
		return fixes
	}

	type requestResult struct {
		status int
		data   []byte
		err    error
	}
	httpClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(user *TestUser, method, suffix string, payload []byte) requestResult {
		req, err := http.NewRequestWithContext(t.Context(), method, env.Server.URL+path+suffix, bytes.NewReader(payload))
		if err != nil {
			return requestResult{err: err}
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_token", Value: user.SessionToken})
		response, err := httpClient.Do(req)
		if err != nil {
			return requestResult{err: err}
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		return requestResult{status: response.StatusCode, data: data, err: err}
	}
	require := func(result requestResult, status int) []byte {
		t.Helper()
		if result.err != nil || result.status != status {
			t.Fatalf("exception request returned %d, want %d: %s (%v)", result.status, status, result.data, result.err)
		}
		return result.data
	}
	loadDecision := func(raw []byte) database.TrivyFindingException {
		t.Helper()
		var result database.TrivyFindingException
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	requestBody := func(key, reason string, expiry time.Time) []byte {
		t.Helper()
		result, err := json.Marshal(map[string]any{"finding_id": key, "reason": reason, "expires_at": expiry})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	readFindings(outsider, "", http.StatusNotFound)
	readHistory(outsider, "", http.StatusNotFound)
	readFindings(reader, "?state=invalid", http.StatusBadRequest)
	if empty := readHistory(reader, "", http.StatusOK); empty.Total != 0 {
		t.Fatalf("expected no prior decisions: %+v", empty)
	}
	first := readFindings(reader, "?q=cve-has-fix", http.StatusOK)
	if first.Total != 3 || first.Filtered != 1 || len(first.Findings) != 1 || len(first.Findings[0].FindingID) != 64 {
		t.Fatalf("unexpected finding lookup: %+v", first)
	}
	key := first.Findings[0].FindingID
	before := readImageFixes()
	if before.Total != 2 || len(before.Candidates) != 2 || before.Candidates[0].AssetID != assetID ||
		before.Candidates[0].HighestSeverity != "CRITICAL" || before.Candidates[0].Package != "test-b" ||
		before.Candidates[0].FindingCount != 1 || before.Candidates[0].FixedVersion != "2" {
		t.Fatalf("unexpected image fix order: %+v", before)
	}
	expires := time.Now().UTC().Truncate(time.Microsecond).Add(time.Hour)
	payload := requestBody(key, "Awaiting a maintenance window", expires)
	require(send(operator, http.MethodPost, "", payload), http.StatusForbidden)
	require(send(reader, http.MethodPost, "", payload), http.StatusForbidden)
	require(send(outsider, http.MethodPost, "", payload), http.StatusNotFound)
	require(send(admin, http.MethodPost, "", requestBody(key, " ", expires)), http.StatusBadRequest)
	require(send(admin, http.MethodPost, "", requestBody(key, "Past", expires.Add(-2*time.Hour))), http.StatusBadRequest)
	require(send(admin, http.MethodPost, "", requestBody(strings.Repeat("g", 64), "Invalid", expires)), http.StatusBadRequest)
	require(send(admin, http.MethodPost, "", requestBody(strings.Repeat("a", 64), "Missing", expires)), http.StatusNotFound)

	results := make(chan requestResult, 2)
	for range 2 {
		go func() { results <- send(admin, http.MethodPost, "", payload) }()
	}
	var saved database.TrivyFindingException
	createdCount, conflictCount := 0, 0
	for range 2 {
		result := <-results
		if result.status == http.StatusConflict {
			require(result, http.StatusConflict)
			conflictCount++
		} else {
			saved = loadDecision(require(result, http.StatusCreated))
			createdCount++
		}
	}
	if createdCount != 1 || conflictCount != 1 || saved.AssetID != assetID || saved.FindingID != key ||
		saved.Reason != "Awaiting a maintenance window" || saved.State != "active" || !saved.ExpiresAt.Equal(expires) {
		t.Fatalf("unexpected concurrent exception creation: %d / %d, %+v", createdCount, conflictCount, saved)
	}

	summary := readSummary()
	if summary.ExceptedFindings != 1 || summary.Severity.Critical != 2 || len(summary.Findings) != 3 ||
		summary.Findings[2].ExceptionID == nil || *summary.Findings[2].ExceptionID != saved.ID {
		t.Fatalf("accepted finding did not retain severity or move behind open findings: %+v", summary)
	}
	during := readImageFixes()
	if during.Total != 1 || len(during.Candidates) != 1 || during.Candidates[0].Package != "test" {
		t.Fatalf("active exception still contributed a package fix: %+v", during)
	}
	excepted := readFindings(reader, "?state=excepted", http.StatusOK)
	if excepted.Filtered != 1 || len(excepted.Findings) != 1 || excepted.Findings[0].FindingID != key {
		t.Fatalf("wrong exception filter: %+v", excepted)
	}

	if _, err := env.DB.Pool.Exec(t.Context(), `
		UPDATE trivy_image_scans SET findings = jsonb_set(findings, '{2,installed_version}', '"9"') WHERE asset_id = $1
	`, assetID); err != nil {
		t.Fatal(err)
	}
	if observed := readSummary(); observed.ExceptedFindings != 0 || observed.Findings[0].FindingID == key {
		t.Fatalf("exception matched a changed installed version: %+v", observed)
	}
	if history := readHistory(reader, "", http.StatusOK); history.Entries[0].MatchesLatestReport {
		t.Fatalf("exception history matched an obsolete package version: %+v", history)
	}
	if _, err := env.DB.Pool.Exec(t.Context(), `
		UPDATE trivy_image_scans SET findings = jsonb_set(findings, '{2,installed_version}', '"1"') WHERE asset_id = $1
	`, assetID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Pool.Exec(t.Context(), `
		UPDATE trivy_image_exceptions SET created_at = NOW() - INTERVAL '2 hours',
			expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1
	`, saved.ID); err != nil {
		t.Fatal(err)
	}
	if observed := readSummary(); observed.ExceptedFindings != 0 {
		t.Fatalf("expired exception remained effective: %+v", observed)
	}
	replacement := loadDecision(require(send(admin, http.MethodPost, "", payload), http.StatusCreated))
	if replacement.ID == saved.ID {
		t.Fatal("renewing an expired exception replaced its history")
	}
	require(send(outsider, http.MethodDelete, "/"+replacement.ID, nil), http.StatusNotFound)
	require(send(operator, http.MethodDelete, "/"+replacement.ID, nil), http.StatusForbidden)
	require(send(admin, http.MethodDelete, "/"+replacement.ID, nil), http.StatusNoContent)
	require(send(admin, http.MethodDelete, "/"+replacement.ID, nil), http.StatusNoContent)

	history := readHistory(reader, "", http.StatusOK)
	if history.Total != 2 || len(history.Entries) != 2 || history.Entries[0].State != "revoked" ||
		history.Entries[1].State != "expired" || history.Entries[0].RevokedBy == nil || *history.Entries[0].RevokedBy != admin.ID {
		t.Fatalf("unexpected exception history: %+v", history)
	}
	if observed := readSummary(); observed.ExceptedFindings != 0 {
		t.Fatalf("revoked exception remained effective: %+v", observed)
	}
	if after := readImageFixes(); after.Total != 2 {
		t.Fatalf("revoked exception still excluded a package fix: %+v", after)
	}
	var decisions int
	err := env.DB.Pool.QueryRow(t.Context(), `
		SELECT count(*) FROM audit_log WHERE resource_id = $1 AND action IN ('create_trivy_exception', 'revoke_trivy_exception')
	`, assetID).Scan(&decisions)
	if err != nil || decisions != 3 {
		t.Fatalf("got %d decision audit events, want 3 (%v)", decisions, err)
	}
}

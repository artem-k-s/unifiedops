package integration

import (
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/ai-devops/control-plane/internal/database"
)

func TestOrganizationTenantScope(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	t.Chdir("../..")
	env := SetupTestEnvironment(t)
	t.Cleanup(func() { env.Cleanup(t) })
	tenant := env.CreateTestTenant(t, "Organization Scope")
	otherTenant := env.CreateTestTenant(t, "Other Organization Scope")
	org := env.CreateTestOrganization(t, tenant, "Local organization")
	otherOrg := env.CreateTestOrganization(t, otherTenant, "Foreign organization")
	admin := env.CreateTestUser(t, tenant, "org-scope-admin", "org-scope-admin@example.test", "admin")
	viewer := env.CreateTestUser(t, tenant, "org-scope-viewer", "org-scope-viewer@example.test", "viewer")
	member := env.CreateTestUser(t, tenant, "org-scope-member", "org-scope-member@example.test", "user")
	otherMember := env.CreateTestUser(t, otherTenant, "org-scope-foreign", "org-scope-foreign@example.test", "user")
	env.LoginUser(t, admin)
	env.LoginUser(t, viewer)
	env.AddUserToOrganization(t, otherMember.ID, otherOrg, "org_user")
	// Historical membership rows can predate validation.
	env.AddUserToOrganization(t, member.ID, otherOrg, "org_user")

	client := env.Server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	request := func(t *testing.T, actor *TestUser, method, path, contentType, body string, status int) (string, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, env.Server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session_token", Value: actor.SessionToken})
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		result, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != status {
			t.Fatalf("%s %s: got status %d, want %d. Body: %s", method, path, resp.StatusCode, status, result)
		}
		return resp.Header.Get("Location"), string(result)
	}
	getOrganization := func(t *testing.T, id string) *database.Organization {
		t.Helper()
		organization, err := env.DB.GetOrganizationByID(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return organization
	}
	checkMembership := func(t *testing.T, userID, orgID, wantRole string) {
		t.Helper()
		var role string
		err := env.DB.Pool.QueryRow(t.Context(), `
			SELECT COALESCE((
				SELECT role FROM user_organizations WHERE user_id = $1 AND organization_id = $2
			), '')
		`, userID, orgID).Scan(&role)
		if err != nil {
			t.Fatal(err)
		}
		if role != wantRole {
			t.Fatalf("membership for user %s and organization %s: got role %q, want %q", userID, orgID, role, wantRole)
		}
	}

	const form = "application/x-www-form-urlencoded"
	const json = "application/json"
	orgsPath := "/settings/organizations/"
	memberPath := "/api/users/" + member.ID + "/organizations"
	otherMemberPath := "/api/users/" + otherMember.ID + "/organizations"
	membershipBody := func(orgID, role string) string {
		return `{"organization_id":"` + orgID + `","role":"` + role + `"}`
	}
	updateForm := func(id string) string {
		return url.Values{"id": {id}, "name": {"Renamed organization"}, "slug": {"renamed-org"}}.Encode()
	}

	t.Run("organization writes", func(t *testing.T) {
		before := getOrganization(t, otherOrg)
		location, _ := request(t, admin, http.MethodPost, orgsPath+"update", form, updateForm(otherOrg), http.StatusSeeOther)
		if location != "/organizations?error=update_failed" {
			t.Fatalf("unexpected foreign update redirect: %s", location)
		}
		location, _ = request(t, admin, http.MethodPost, orgsPath+otherOrg+"/delete", "", "", http.StatusSeeOther)
		if location != "/organizations?error=delete_failed" {
			t.Fatalf("unexpected foreign delete redirect: %s", location)
		}
		if after := getOrganization(t, otherOrg); !reflect.DeepEqual(before, after) {
			t.Fatal("foreign organization changed")
		}

		request(t, viewer, http.MethodPost, orgsPath+"update", form, updateForm(org), http.StatusForbidden)
		request(t, viewer, http.MethodPost, orgsPath+org+"/delete", "", "", http.StatusForbidden)
		if local := getOrganization(t, org); local.Name != "Local organization" || local.Status != "active" {
			t.Fatalf("viewer changed local organization: %+v", local)
		}
	})

	t.Run("settings visibility and profile association", func(t *testing.T) {
		_, body := request(t, admin, http.MethodGet, "/settings", "", "", http.StatusOK)
		AssertContains(t, body, member.Username)
		AssertContains(t, body, "Local organization")
		AssertNotContains(t, body, otherMember.Username)
		AssertNotContains(t, body, "Foreign organization")

		profile := url.Values{"email": {"new-profile@example.test"}, "organization_id": {otherOrg}}
		_, body = request(t, viewer, http.MethodPost, "/settings/profile", form, profile.Encode(), http.StatusOK)
		AssertContains(t, body, "Failed to update profile")
		saved, err := env.DB.GetUserByID(t.Context(), viewer.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Email != viewer.Email || saved.OrganizationID != nil {
			t.Fatal("foreign organization changed the viewer's profile")
		}
		profile.Set("organization_id", org)
		_, body = request(t, viewer, http.MethodPost, "/settings/profile", form, profile.Encode(), http.StatusOK)
		AssertContains(t, body, `value="`+org+`" selected`)
		saved, err = env.DB.GetUserByID(t.Context(), viewer.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Email != profile.Get("email") || saved.OrganizationID == nil || *saved.OrganizationID != org {
			t.Fatal("same-tenant profile update did not persist")
		}
	})

	t.Run("membership access", func(t *testing.T) {
		_, body := request(t, admin, http.MethodGet, otherMemberPath, "", "", http.StatusOK)
		if strings.TrimSpace(body) != "[]" {
			t.Fatalf("expected empty foreign membership list, got %q", body)
		}
		_, body = request(t, admin, http.MethodGet, memberPath, "", "", http.StatusOK)
		if strings.TrimSpace(body) != "[]" {
			t.Fatalf("historical foreign membership was exposed: %q", body)
		}

		request(t, admin, http.MethodPost, otherMemberPath, json, membershipBody(otherOrg, "org_admin"), http.StatusNotFound)
		request(t, admin, http.MethodPost, memberPath, json, membershipBody(otherOrg, "org_admin"), http.StatusNotFound)
		request(t, admin, http.MethodPost, otherMemberPath, json, membershipBody(org, "org_admin"), http.StatusNotFound)

		for _, path := range []string{otherMemberPath, memberPath} {
			request(t, admin, http.MethodPut, path+"/"+otherOrg, json, `{"role":"org_admin"}`, http.StatusNotFound)
			request(t, admin, http.MethodDelete, path+"/"+otherOrg, "", "", http.StatusNotFound)
		}
		checkMembership(t, otherMember.ID, otherOrg, "org_user")
		checkMembership(t, member.ID, otherOrg, "org_user")
		checkMembership(t, otherMember.ID, org, "")

		request(t, viewer, http.MethodGet, memberPath, "", "", http.StatusForbidden)
		request(t, viewer, http.MethodPost, memberPath, json, membershipBody(org, "org_user"), http.StatusForbidden)
		request(t, admin, http.MethodPost, memberPath, json, membershipBody(org, "org_user"), http.StatusCreated)
		_, body = request(t, admin, http.MethodGet, memberPath, "", "", http.StatusOK)
		AssertContains(t, body, org)
		AssertNotContains(t, body, otherOrg)
		request(t, viewer, http.MethodPut, memberPath+"/"+org, json, `{"role":"org_admin"}`, http.StatusForbidden)
		request(t, viewer, http.MethodDelete, memberPath+"/"+org, "", "", http.StatusForbidden)
		checkMembership(t, member.ID, org, "org_user")
		request(t, admin, http.MethodPut, memberPath+"/"+org, json, `{"role":"org_admin"}`, http.StatusOK)
		checkMembership(t, member.ID, org, "org_admin")
		request(t, admin, http.MethodDelete, memberPath+"/"+org, "", "", http.StatusOK)
		checkMembership(t, member.ID, org, "")
	})

	t.Run("create user with foreign organization", func(t *testing.T) {
		const username = "org-scope-new-user"
		values := url.Values{
			"username": {username}, "email": {username + "@example.test"},
			"password": {"test-password"}, "password_confirm": {"test-password"},
			"role": {"user"}, "status": {"active"}, "organization_id": {otherOrg}, "org_role": {"org_user"},
		}
		location, _ := request(t, admin, http.MethodPost, "/settings/users/create", form, values.Encode(), http.StatusSeeOther)
		if location != "/settings#users?error=create_failed" {
			t.Fatalf("unexpected user creation redirect: %s", location)
		}
		var exists bool
		err := env.DB.Pool.QueryRow(t.Context(), "SELECT EXISTS (SELECT 1 FROM users WHERE username = $1)", username).Scan(&exists)
		if err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Fatal("user with foreign organization was created")
		}
		values.Set("organization_id", org)
		location, _ = request(t, admin, http.MethodPost, "/settings/users/create", form, values.Encode(), http.StatusSeeOther)
		if location != "/settings#users?success=user_created" {
			t.Fatalf("unexpected same-tenant user creation redirect: %s", location)
		}
		createdUser, err := env.DB.GetUserByUsername(t.Context(), username)
		if err != nil {
			t.Fatal(err)
		}
		checkMembership(t, createdUser.ID, org, "org_user")

		update := url.Values{
			"id": {createdUser.ID}, "email": {"updated@example.test"},
			"organization_id": {otherOrg}, "role": {"user"}, "status": {"active"},
		}
		location, _ = request(t, admin, http.MethodPost, "/settings/users/update", form, update.Encode(), http.StatusSeeOther)
		if location != "/settings#users?error=update_failed" {
			t.Fatalf("unexpected foreign organization update redirect: %s", location)
		}
		updatedUser, err := env.DB.GetUserByID(t.Context(), createdUser.ID)
		if err != nil {
			t.Fatal(err)
		}
		if updatedUser.Email != createdUser.Email || updatedUser.OrganizationID == nil || *updatedUser.OrganizationID != org {
			t.Fatal("foreign organization update changed the user")
		}
		update.Set("organization_id", org)
		location, _ = request(t, admin, http.MethodPost, "/settings/users/update", form, update.Encode(), http.StatusSeeOther)
		if location != "/settings#users?success=user_updated" {
			t.Fatalf("unexpected same-tenant user update redirect: %s", location)
		}
		location, _ = request(t, admin, http.MethodPost, "/settings/users/"+createdUser.ID+"/delete", "", "", http.StatusSeeOther)
		if location != "/settings#users?success=user_deleted" {
			t.Fatalf("unexpected same-tenant user deletion redirect: %s", location)
		}
		checkMembership(t, createdUser.ID, org, "")
	})

	t.Run("foreign user and cascading membership", func(t *testing.T) {
		update := url.Values{
			"id": {otherMember.ID}, "email": {"foreign-update@example.test"},
			"organization_id": {org}, "role": {"user"}, "status": {"active"},
		}
		location, _ := request(t, admin, http.MethodPost, "/settings/users/update", form, update.Encode(), http.StatusSeeOther)
		if location != "/settings#users?error=update_failed" {
			t.Fatalf("unexpected foreign user update redirect: %s", location)
		}
		location, _ = request(t, admin, http.MethodPost, "/settings/users/"+otherMember.ID+"/delete", "", "", http.StatusSeeOther)
		if location != "/settings#users?error=delete_failed" {
			t.Fatalf("unexpected foreign user deletion redirect: %s", location)
		}
		protected, err := env.DB.GetUserByID(t.Context(), otherMember.ID)
		if err != nil {
			t.Fatal(err)
		}
		if protected.Email != otherMember.Email || protected.OrganizationID != nil {
			t.Fatal("foreign user changed")
		}
		checkMembership(t, otherMember.ID, otherOrg, "org_user")
	})

	t.Run("same-tenant organization writes", func(t *testing.T) {
		location, _ := request(t, admin, http.MethodPost, orgsPath+"update", form, updateForm(org), http.StatusSeeOther)
		if location != "/organizations?success=updated" || getOrganization(t, org).Name != "Renamed organization" {
			t.Fatalf("local organization update failed: %s", location)
		}
		location, _ = request(t, admin, http.MethodPost, orgsPath+org+"/delete", "", "", http.StatusSeeOther)
		if location != "/organizations?success=deleted" || getOrganization(t, org).Status != "inactive" {
			t.Fatalf("local organization deletion failed: %s", location)
		}
	})
}

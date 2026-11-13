# Organizations Integration - Complete Implementation

## What Was Done

### 1. Database Schema
**Created `organizations` table:**
```sql
CREATE TABLE organizations (
    id UUID PRIMARY KEY,
    tenant_id UUID REFERENCES tenants(id),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(50) DEFAULT 'active',
    created_at TIMESTAMP,
    updated_at TIMESTAMP,
    UNIQUE(tenant_id, slug)
);
```

**Updated `users` table:**
- Added `organization_id UUID` (foreign key to organizations)
- Kept `organization VARCHAR(255)` for backward compatibility (deprecated)

**Default organizations created:**
- Default Organization (linked to admin user)
- Client A, B, C (sample data)

### 2. Go Models Updated

**File: `internal/database/models.go`**
```go
type User struct {
    // ... existing fields
    Organization     *string  // Deprecated
    OrganizationID   *string  // NEW: FK to organizations
    OrganizationName *string  // NEW: For display (from JOIN)
}

type Organization struct {
    ID          string
    TenantID    string
    Name        string
    Slug        string
    Description *string
    Status      string
    CreatedAt   time.Time
    UpdatedAt   time.Time
}
```

### 3. Database Functions

**File: `internal/database/organizations.go`** (NEW)
- `ListOrganizations(tenantID)` - Get all orgs for tenant
- `GetOrganizationByID(orgID)` - Get single org
- `CreateOrganization(org)` - Create new org
- `UpdateOrganization(org)` - Update org
- `DeleteOrganization(orgID)` - Soft delete

**File: `internal/database/users.go`** (UPDATED)
- `GetUserByID()` - Now JOINs with organizations table
- `GetUserByUsername()` - Now JOINs with organizations table
- `UpdateUserProfile()` - Changed parameter from `organization *string` to `organizationID *string`

### 4. API Handlers Updated

**File: `internal/api/rest/handlers_organizations.go`** (UPDATED)
- `listOrganizations()` - Now uses user's tenantID
- `createOrganization()` - Auto-generates slug, validates input
- Added proper Content-Type headers

**File: `internal/api/rest/handlers_web.go`** (UPDATED)
- `handleProfile()` - Loads organizations dropdown
- Changed form field from `organization` to `organization_id`

### 5. Web UI Updated

**File: `templates/pages/profile.html`** (UPDATED)
```html
<!-- Before: Text input -->
<input type="text" name="organization" value="{{.User.Organization}}">

<!-- After: Dropdown -->
<select name="organization_id">
    <option value="">Select Organization</option>
    {{range .Organizations}}
    <option value="{{.ID}}" {{if eq $.User.OrganizationID .ID}}selected{{end}}>
        {{.Name}}
    </option>
    {{end}}
</select>
```

### 6. Migration SQL Created

**File: `go-deployment/configs/migrations/001_add_organizations.sql`**
- Creates organizations table
- Adds organization_id to users
- Migrates existing text values to organizations
- Links users to organizations by matching names

## How It Works Now

### Profile Page Flow:
1. User opens `/profile`
2. Handler loads user WITH organization name via JOIN
3. Handler loads all organizations for dropdown
4. User selects organization from dropdown (not free text!)
5. On submit, `organization_id` (UUID) is saved to user record

### Dashboard Flow:
1. Dashboard loads organizations via `/api/v1/organizations`
2. Returns organizations from database table
3. Dropdown shows: "Default Organization", "Client A", "Client B", "Client C"
4. Now synced with Profile page!

## Problem Solved

### Before:
- **Profile:** Free text field `users.organization` = "test"
- **Dashboard:** Dropdown from `organizations` table (doesn't contain "test")
- ❌ **Result:** Not synchronized!

### After:
- **Profile:** Dropdown from `organizations` table
- **Dashboard:** Dropdown from `organizations` table  
- ✅ **Result:** Both use same data source!

## Testing

1. **Fresh Install:** 
   - Admin user created with "Default Organization"
   - 4 sample organizations available

2. **Existing Users:**
   - Migration SQL creates organizations from unique text values
   - Links users automatically by matching names
   - Falls back to "Default Organization" if no match

3. **Profile Update:**
   - Select org from dropdown
   - Save
   - User's `organization_id` and `organization_name` updated
   - Dashboard shows correct org

## API Endpoints

```
GET  /api/v1/organizations          - List all orgs (for tenant)
POST /api/v1/organizations          - Create new org
GET  /api/v1/organizations/{id}     - Get org by ID
GET  /api/v1/organizations/{id}/agents - Get agents for org
```

## Files Modified

### Created:
- `internal/database/organizations.go`
- `go-deployment/configs/migrations/001_add_organizations.sql`

### Modified:
- `go-deployment/configs/init-db.sql`
- `internal/database/models.go`
- `internal/database/users.go`
- `internal/api/rest/handlers_organizations.go`
- `internal/api/rest/handlers_web.go`
- `templates/pages/profile.html`

## Backward Compatibility

- Old `organization` VARCHAR field kept in database (deprecated)
- Can be dropped later: `ALTER TABLE users DROP COLUMN organization;`
- Existing data migrated automatically via migration SQL

## Next Steps

1. **Build Docker Image:**
   ```bash
   cd d:/project/ai-devops/control-plane-go
   docker build -t ai-devops/control-plane:latest .
   ```

2. **Apply Migration:**
   ```bash
   # Connect to database
   psql -U aidevops -d aidevops -h localhost
   
   # Run migration
   \i /path/to/migrations/001_add_organizations.sql
   ```

3. **Restart Control Plane:**
   ```bash
   docker-compose restart control-plane
   ```

4. **Test:**
   - Login as admin
   - Go to Profile
   - See organizations dropdown
   - Select organization
   - Save
   - Go to Dashboard
   - See same org in dropdown

---

**Status:** ✅ COMPLETE - Proper architecture with foreign keys  
**Date:** 2026-11-13  
**Version:** v2.2 - Organizations Integration  

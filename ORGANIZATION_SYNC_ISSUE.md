# Organization Sync Issue - Analysis & Solution

## Problem

**In Profile:** Organization is free-text field (`users.organization`) - user entered "test"  
**In Dashboard:** Dropdown loads from `organizations` (tenants) table - "test" doesn't exist there

## Current Architecture

### Profile (Free Text)
```sql
users.organization VARCHAR(255)  -- Free text, user can type anything
```

### Dashboard (Database Table)
```sql
organizations (tenants)
- id UUID
- name VARCHAR  -- "Default Organization", "Client A", "Client B", etc.
```

Dashboard JavaScript fetches from: `GET /api/v1/organizations`

## Solution Options

### Option 1: Make Profile Use Organizations Dropdown (RECOMMENDED)
Change profile organization field from text input to dropdown that loads from organizations table.

**Pros:**
- Data consistency
- No orphan organization names
- Easy to manage

**Cons:**
- Need to migrate existing free-text values

### Option 2: Keep as Free Text (Current)
**Pros:**
- No code changes needed
- Flexible

**Cons:**
- ❌ No sync between profile and dashboard
- ❌ User can type any organization name
- ❌ Dashboard dropdown won't show user's organization

## Recommended Implementation

### 1. Add Organization Dropdown to Profile

**File: `templates/pages/profile.html`**

Change from:
```html
<input type="text" name="organization" value="{{.User.Organization}}" class="form-control">
```

To:
```html
<select name="organization" class="form-control" x-data x-init="
    fetch('/api/v1/organizations')
        .then(r => r.json())
        .then(data => {
            const select = $el;
            data.data.forEach(org => {
                const option = document.createElement('option');
                option.value = org.id;
                option.textContent = org.name;
                if (org.name === '{{if .User.Organization}}{{.User.Organization}}{{end}}') {
                    option.selected = true;
                }
                select.appendChild(option);
            });
        })">
    <option value="">Select Organization</option>
</select>
```

### 2. Update Database Schema (Migration)

Currently `users.organization` stores free text. Should store `organization_id` (UUID) instead.

**Migration SQL:**
```sql
-- Add new column
ALTER TABLE users ADD COLUMN organization_id UUID;

-- Create foreign key
ALTER TABLE users ADD CONSTRAINT fk_users_organization 
    FOREIGN KEY (organization_id) REFERENCES organizations(id);

-- Migrate existing data (match by name)
UPDATE users u
SET organization_id = o.id
FROM organizations o
WHERE u.organization = o.name;

-- For unmatched, create organizations
INSERT INTO organizations (id, name, slug, status)
SELECT gen_random_uuid(), DISTINCT organization, lower(regexp_replace(organization, '[^a-zA-Z0-9]+', '-', 'g')), 'active'
FROM users
WHERE organization IS NOT NULL 
  AND organization != ''
  AND organization_id IS NULL;

-- Update again after insert
UPDATE users u
SET organization_id = o.id
FROM organizations o
WHERE u.organization = o.name
  AND u.organization_id IS NULL;

-- Drop old column (after verification)
-- ALTER TABLE users DROP COLUMN organization;
```

### 3. Update Models

**File: `internal/database/models.go`**

```go
type User struct {
    ID             string     `json:"id"`
    TenantID       string     `json:"tenant_id"`
    Username       string     `json:"username"`
    Email          *string    `json:"email,omitempty"`
    FirstName      *string    `json:"first_name,omitempty"`
    LastName       *string    `json:"last_name,omitempty"`
    // OLD: Organization *string `json:"organization,omitempty"`
    OrganizationID *string    `json:"organization_id,omitempty"` // NEW
    OrganizationName *string  `json:"organization_name,omitempty"` // For display
    PasswordHash   string     `json:"-"`
    Role           string     `json:"role"`
    // ...
}
```

### 4. Update Queries

Add JOIN to load organization name:

```go
func (db *Database) GetUserByID(ctx context.Context, userID string) (*User, error) {
    query := `
        SELECT u.id, u.tenant_id, u.username, u.email, u.first_name, u.last_name, 
               u.organization_id, o.name as organization_name,
               u.password_hash, u.role, u.status, u.last_login, u.created_at, u.updated_at
        FROM users u
        LEFT JOIN organizations o ON u.organization_id = o.id
        WHERE u.id = $1
    `
    // ...
}
```

## Quick Fix (No Migration)

If you want to keep current structure but sync data:

### Manual Sync
1. **Check what organizations exist:**
```sql
SELECT name FROM organizations ORDER BY name;
```

2. **Update user's organization to match:**
```sql
-- In profile, change "test" to one of existing organizations like "Default Organization"
UPDATE users SET organization = 'Default Organization' WHERE username = 'admin';
```

### Or Add "test" to organizations:
```sql
INSERT INTO organizations (id, name, slug, status)
VALUES (gen_random_uuid(), 'test', 'test', 'active');
```

Then dashboard dropdown will show "test".

## About API Keys Menu Position

Menu already updated in code (`templates/layout/base.html`) but **Docker image needs rebuild** to apply changes:

```bash
cd d:/project/ai-devops/control-plane-go
docker build -t ai-devops/control-plane:latest .
docker-compose restart control-plane
```

After restart, menu will show:
```
Dashboard
Agents
API Keys  ← Here (after Agents)
Metrics
Salt Stack
Settings
```

---

**Recommendation:** Use Quick Fix now (add "test" to organizations table), implement proper foreign key solution later during database refactoring phase.

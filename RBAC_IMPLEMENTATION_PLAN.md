# 🚧 RBAC & Multi-Organization System Implementation

## ✅ Completed Steps

### 1. Database Schema ✅
- ✅ Added `organization_id` to `agents` table
- ✅ Added `organization_id` to `api_keys` table
- ✅ Created `user_organizations` junction table with roles
- ✅ Migrated existing data to new schema
- ✅ Created indexes for performance

**Roles in user_organizations:**
- `super_admin` - Full system access across all organizations
- `org_admin` - Can manage organization (users, settings)
- `org_user` - Standard access within organization
- `org_viewer` - Read-only access within organization

### 2. Go Models ✅
- ✅ Updated `APIKey` model with `OrganizationID`
- ✅ Created `UserOrganization` struct
- ✅ Created `UserWithOrganizations` struct
- ✅ Created `UserOrganizationDetail` struct
- ✅ `Agent` already has `OrganizationID`

### 3. Current Database State ✅
```
Organizations: 4 (Default, Client A, B, C)
Users: 1 (admin with super_admin role in Client A)
Agents: All assigned to Default Organization
API Keys: 3 keys assigned to Default Organization
```

## 🚧 In Progress

### 4. Settings UI with Tabs
**Plan:**
- Settings page with tabs: Profile | Users | Organizations | API Keys | Security
- Move Organizations management to Settings
- Move API Keys management to Settings
- Add User Management tab (admin only)

**Files Created:**
- `templates/pages/settings_new.html` - Main settings page with tabs
- `templates/partials/settings_profile.html` - Profile tab content
- `templates/partials/settings_users.html` - User management tab (partial)

## 📋 TODO (Remaining Work)

### 5. Complete User Management UI
- [ ] Create user modals (create/edit)
- [ ] User CRUD handlers
- [ ] User-Organizations assignment UI
- [ ] API endpoints for user-org management

### 6. Move Existing Pages to Settings Tabs
- [ ] Copy organizations.html content to `settings_organizations.html` partial
- [ ] Copy api-keys content to `settings_apikeys.html` partial
- [ ] Create `settings_security.html` partial (password change, sessions)

### 7. Backend Handlers for User Management
- [ ] `POST /settings/users/create` - Create user
- [ ] `POST /settings/users/update` - Update user
- [ ] `POST /settings/users/{id}/delete` - Delete user
- [ ] `GET /api/users/{id}/organizations` - Get user orgs
- [ ] `POST /api/users/{id}/organizations` - Add user to org
- [ ] `PUT /api/users/{id}/organizations/{orgId}` - Update role
- [ ] `DELETE /api/users/{id}/organizations/{orgId}` - Remove from org

### 8. RBAC Middleware
- [ ] Create middleware to check organization access
- [ ] Filter agents by user's organizations
- [ ] Filter API keys by user's organizations
- [ ] Filter jobs/executions by organization

### 9. Update Existing Handlers
- [ ] Update agents list to filter by organization
- [ ] Update API keys to filter by organization
- [ ] Add organization selector in agent registration
- [ ] Add organization selector in API key creation

### 10. Menu Restructure
- [ ] Remove standalone "Organizations" from menu
- [ ] Remove standalone "API Keys" from menu
- [ ] Keep only "Settings" in menu
- [ ] Settings opens tabs UI

## 🎯 Architecture Overview

```
User (global role: admin/user/viewer)
  └─> UserOrganizations (many-to-many)
        ├─> Organization A (role: org_admin)
        ├─> Organization B (role: org_user)
        └─> Organization C (role: org_viewer)

Organization
  ├─> Agents (organization_id)
  ├─> API Keys (organization_id)
  ├─> Jobs (organization_id) - future
  └─> Resources filtered by organization
```

## 🔐 Access Control Logic

```go
// User can see resource if:
1. User is super_admin globally (role = 'admin')
   OR
2. User has membership in resource's organization
   AND user's role in that organization allows the action

// Actions by Organization Role:
- super_admin: all actions
- org_admin: manage users, create/edit/delete resources
- org_user: create/edit own resources, view all
- org_viewer: read-only access
```

## 📝 Next Steps (Recommendation)

Given the complexity, I recommend proceeding in phases:

**Phase 1 (Quick Win):**
1. Complete Settings UI structure
2. Move existing Organizations/API Keys pages into Settings tabs
3. Test navigation

**Phase 2 (User Management):**
1. Complete User Management UI
2. Implement CRUD handlers
3. Test user creation/editing

**Phase 3 (RBAC):**
1. Implement organization filtering
2. Add middleware
3. Update all handlers to respect organization isolation

**Phase 4 (Polish):**
1. Add role-based UI elements
2. Add audit logging
3. Performance optimization

---

**Current Status:** Phase 1 - 40% complete  
**Estimated Remaining Work:** ~4-6 hours of development  
**Risk:** High complexity - recommend incremental testing  

# User Profile and Settings Guide

## Overview
The AI-DevOps Control Plane now includes comprehensive user profile management and settings capabilities.

## Features

### 1. User Profile Management (`/profile`)
Update your personal information:
- **Email** (required) - Your contact email address
- **First Name** - Your first name
- **Last Name** - Your last name  
- **Organization** - Your company or organization name

**How to access:**
1. Click on your username dropdown in the top-right navbar
2. Select "Profile"
3. Update your information
4. Click "Save Changes"

### 2. Password Management (`/settings`)
Change your password securely:
- Requires current password verification
- Minimum 6 characters for new password
- Password confirmation to prevent typos

**How to change password:**
1. Click on your username dropdown in the top-right navbar
2. Select "Settings"
3. Enter your current password
4. Enter new password (min 6 chars)
5. Confirm new password
6. Click "Change Password"

### 3. Session Management
**Logout All Sessions** - Security feature to invalidate all active sessions across all devices.

**Use case:** If you suspect unauthorized access or want to force re-login from all devices.

**How to use:**
1. Go to Settings (`/settings`)
2. Scroll to "Danger Zone"
3. Click "Logout All Sessions"
4. You'll be redirected to login page

## Database Schema

### Users Table (Extended)
```sql
CREATE TABLE users (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    username VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL,
    first_name VARCHAR(255),           -- New
    last_name VARCHAR(255),            -- New
    organization VARCHAR(255),         -- New
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(50) NOT NULL,
    status VARCHAR(50) NOT NULL,
    last_login TIMESTAMP,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL,
    UNIQUE(tenant_id, username)
);
```

## API Endpoints

### Profile
- **GET /profile** - Display profile page
- **POST /profile** - Update profile information
  - Form fields: `email`, `first_name`, `last_name`, `organization`

### Settings
- **GET /settings** - Display settings page
- **POST /settings** - Change password
  - Form fields: `current_password`, `new_password`, `confirm_password`
- **POST /settings/logout-all** - Logout all sessions

## Security Features

1. **Session-based Authentication** - Secure cookie-based sessions
2. **Password Verification** - Current password required for password changes
3. **Password Hashing** - bcrypt with cost factor 10
4. **HttpOnly Cookies** - Protection against XSS attacks
5. **SameSite Lax** - CSRF protection
6. **Session Expiration** - 24-hour session lifetime

## User Roles
- **Admin** - Full access (red badge)
- **Operator** - Manage agents and services (yellow badge)
- **Viewer** - Read-only access (blue badge)

## Default Credentials
```
Username: admin
Password: admin123
Role: admin
```

**⚠️ Change the default password immediately after first login!**

## Navigation
Access profile and settings from the user dropdown menu in the navbar:
```
┌─────────────────────────────┐
│ 👤 admin [Admin]      ▼    │
└─────────────────────────────┘
  ├─ 👤 Profile
  ├─ ⚙️  Settings
  └─ 🚪 Logout
```

## Migration
If you're upgrading from a previous version, run this SQL migration:
```sql
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS first_name VARCHAR(255),
ADD COLUMN IF NOT EXISTS last_name VARCHAR(255),
ADD COLUMN IF NOT EXISTS organization VARCHAR(255);
```

## Troubleshooting

### "Email is required" error
- Email field cannot be empty when updating profile

### "Current password is incorrect"
- Verify you're entering the correct current password
- Password is case-sensitive

### "New password and confirmation do not match"
- Ensure both password fields match exactly

### Session expired on every page
- Check if cookies are enabled in your browser
- Verify the application is running on the expected port
- Check browser console for cookie errors

## Best Practices

1. **Use strong passwords** - Mix uppercase, lowercase, numbers, and symbols
2. **Update profile information** - Keep your contact details current
3. **Regular password changes** - Change password periodically
4. **Logout when done** - Use logout button, especially on shared computers
5. **Review sessions** - Use "Logout All Sessions" if suspicious activity detected

## Next Steps
- Add multi-factor authentication (MFA)
- Add email verification
- Add password reset via email
- Add user avatar upload
- Add session activity monitoring

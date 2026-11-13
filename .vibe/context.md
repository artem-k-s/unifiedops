# AI-DevOps Platform - Context for AI Coding

## TL;DR
Bootstrap SaaS for MSPs to manage multiple clients' infrastructure. 
Phase 2 (basic agent management) done, starting Phase 3 (multi-tenancy + command execution).

## Current Stack
- Backend: Go 1.21+, PostgreSQL 15, Redis, gRPC
- Frontend: Alpine.js, Bootstrap 5
- Agent: Go, OpenTelemetry
- Infra: Docker Compose (dev), Kubernetes (future)

## Code Conventions
- Go: standard library preferred, gofmt
- SQL: snake_case, explicit FK names
- REST: `/api/v1/resource/{id}/action`
- gRPC: CamelCase messages, snake_case fields
- Commits: `feat: add X`, `fix: resolve Y`

## Current Phase: 3 (Multi-tenant Foundation)

### Priority Tasks (Week 1-2):
1. Migration 003_organizations.sql
2. Update database/queries.go (org CRUD)
3. Add REST endpoints for organizations
4. UI organization selector
5. Implement RLS policies

### File Locations:
- Migrations: `go-deployment/configs/migrations/`
- Database: `control-plane-go/internal/database/`
- REST API: `control-plane-go/internal/api/rest/`
- gRPC: `control-plane-go/internal/api/grpc/`
- UI Templates: `control-plane-go/templates/pages/`
- UI Static: `control-plane-go/static/`
- Agent: `infra-agent-go/`

## Common Patterns

### Database Query:
```go
func (db *Database) GetAgentsByOrganization(ctx context.Context, orgID string) ([]Agent, error) {
    query := `SELECT * FROM agents WHERE organization_id = $1`
    rows, err := db.Pool.Query(ctx, query, orgID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var agents []Agent
    for rows.Next() {
        var a Agent
        err := rows.Scan(&a.ID, &a.Hostname, ...)
        if err != nil {
            return nil, err
        }
        agents = append(agents, a)
    }
    return agents, nil
}
```

### REST Handler:
```go
func (api *API) handlerName(w http.ResponseWriter, r *http.Request) {
    // Parse params
    id := chi.URLParam(r, "id")
    
    // Call database
    result, err := api.db.SomeQuery(r.Context(), id)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    // Return JSON
    json.NewEncoder(w).Encode(map[string]interface{}{"data": result})
}
```

### UI Component (Alpine.js):
```html
<div x-data="componentName()">
    <template x-for="item in items" :key="item.id">
        <div x-text="item.name"></div>
    </template>
</div>

<script>
function componentName() {
    return {
        items: [],
        init() {
            this.load();
        },
        async load() {
            const res = await fetch('/api/v1/endpoint');
            const data = await res.json();
            this.items = data.data || [];
        }
    }
}
</script>
```

## Testing Approach (MVP)
- Manual testing on real infrastructure
- No unit tests yet (add when team grows)
- TODO.md for bug tracking
- Test on 3 real clients before considering done

## Don'ts:
- ❌ Don't add dependencies without reason
- ❌ Don't write tests yet (MVP phase)
- ❌ Don't over-engineer (YAGNI)
- ❌ Don't worry about UI perfection
- ❌ Don't use ORMs (use pgx directly)

## Do's:
- ✅ Keep it simple
- ✅ Use standard library when possible
- ✅ Comment complex logic
- ✅ Log important actions
- ✅ Use existing patterns
- ✅ Think about RLS from start

## Key Decisions:

**Multi-tenancy:** Shared DB + RLS (not DB-per-tenant)
**Auth:** Simple for MVP (X-Admin-Secret), Keycloak later
**Agent Communication:** gRPC with mTLS (Phase 3)
**Metrics:** Prometheus now, VictoriaMetrics Phase 4
**Frontend:** Alpine.js (no build step needed)

## Next Steps:
1. Create migration 003_organizations.sql
2. Add Organization struct and CRUD to database layer
3. Add REST endpoints for organizations
4. Update UI with organization selector
5. Test with 3 organizations

---
See docs/PHASE-3-SPEC.md for detailed specification.
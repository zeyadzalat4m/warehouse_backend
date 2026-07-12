# Manufacturing ERP Backend

Production-oriented Go backend for a manufacturing ERP.

## Current Increment

This increment expands the backend from scaffolding into a more production-ready ERP core with working financial and workflow foundations:

- Go 1.25, Gin, MongoDB
- Clean Architecture module layout
- JWT access tokens and opaque refresh tokens
- Multi-device refresh token storage and token revocation
- RBAC permission middleware: `RequirePermission("Sales.Create")`
- User registration, login, logout, refresh, change password, user CRUD
- Soft delete, pagination, search, sorting, status filtering
- Security middleware for CORS, headers, body limits, and rate limiting
- Mongo indexes for users, roles, refresh tokens, and audit logs
- Accounts module payment posting and allocation journaling
- Fiscal period placeholders and chart-of-accounts-ready account handling
- Basic financial reporting endpoints and balance-sheet/trial-balance/aging scaffolding
- Approval workflow primitives for pending, approved, and rejected requests
- Docker and Docker Compose
- OpenAPI seed file and architecture diagrams

## Run

```powershell
Copy-Item .env.example .env
docker compose up --build
```

Health check:

```text
GET http://localhost:8080/health
```

## API Response Shape

```json
{
  "success": true,
  "message": "",
  "data": {},
  "pagination": {},
  "errors": []
}
```

## Module Roadmap

The requested ERP modules are scaffolded under `internal/`. The next increment should complete role and permission management, then move module-by-module through customers, suppliers, products, inventory, warehouses, manufacturing, purchases, sales, invoices, payments, accounts, reports, dashboard, settings, notifications, and audit browsing.

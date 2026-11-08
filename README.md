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
- Internal accounts payment/allocation service methods (not registered as HTTP routes)
- Fiscal period placeholders and chart-of-accounts-ready account handling
- Basic financial reporting endpoints and balance-sheet/trial-balance/aging scaffolding
- Approval workflow primitives for pending, approved, and rejected requests
- Docker and Docker Compose
- Swagger UI route (a generated OpenAPI document is not present in this checkout)

## Transaction integration tests

Business posting requires MongoDB transactions on a replica set or sharded
cluster. See [INTEGRATION_TESTING.md](./INTEGRATION_TESTING.md) for isolated
replica-set setup, regression coverage, and deployment checks.

## Run

```powershell
Copy-Item .env.example .env
docker compose up --build
```

The example JWT secrets are for local development only. In production, set
`JWT_ACCESS_SECRET` and `JWT_REFRESH_SECRET` through the deployment's secret
manager. Startup rejects secrets shorter than 32 bytes, the example
`change-me-*` values, and identical access/refresh secrets.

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

## Module Status

Core authentication, access control, master data, sales, purchases, inventory,
accounts, reports, dashboard, and notifications have registered endpoints.
Manufacturing, dedicated invoices, payments, settings, audit browsing, and
approval decisions remain blocked by missing backend contracts or workflows.
See [`../docs/frontend-integration.md`](../docs/frontend-integration.md) for the
verified route inventory and limitations.

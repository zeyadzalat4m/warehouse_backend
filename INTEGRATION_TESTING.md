# Backend transaction integration tests

The backend requires MongoDB multi-document transactions. `database.Connect`
accepts a replica set or sharded cluster with logical sessions enabled and
fails fast for a standalone MongoDB server.

## Reproducible isolated QA run

On Windows, from any directory, run:

```powershell
Set-Location <repository>\backend
.\scripts\test-qa.ps1
```

The script requires Docker Desktop with its daemon running and Go installed.
It starts a uniquely named MongoDB 7 container with no host data mount, binds
an ephemeral port on loopback only, initializes a single-node `rs0` replica
set, and waits for primary election. It then sets a process-local
`MONGO_INTEGRATION_URI`, runs all integration tests and the complete Go suite,
restores the caller's prior environment variable, and stops/removes that exact
container in `finally`. It does not use the normal Compose stack or read the
backend `.env` file. The script fails rather than falling back if Docker or
replica-set startup is unavailable.

## Use the installed local MongoDB service

The Docker workflow remains the default. To use the Windows MongoDB service,
first configure its existing `mongod.cfg` for a single-node replica set. Run
the following setup from an elevated PowerShell, after confirming that the
service's `storage.dbPath` and `net.bindIp` are correct. Keep `net.bindIp` set
to `127.0.0.1`; do not change authentication or the existing data directory.
Back up the configuration before editing it:

```powershell
$config = 'C:\Program Files\MongoDB\Server\9.0\bin\mongod.cfg'
Copy-Item $config "$config.bak-$(Get-Date -Format yyyyMMdd-HHmmss)"
```

Add the following top-level section to the backed-up configuration:

```yaml
replication:
  replSetName: rs0
```

Restart the existing MongoDB service, then from `backend` initialize and wait
for the local primary using the installed Go driver (no `mongosh` install is
needed):

```powershell
Restart-Service MongoDB
go run .\scripts\init-local-mongo-rs.go
.\scripts\test-qa.ps1 -MongoMode Local
```

The initializer only connects to `127.0.0.1:27017`. It initializes `rs0` if
the server was started with replica-set support, accepts an already healthy
`rs0`, and fails for a standalone server, another replica-set name, or an
unhealthy node. It does not alter application databases or data files.

Local test mode accepts only
`mongodb://127.0.0.1:27017/erp_integration?replicaSet=rs0`. Before running
tests, the runner confirms the service owns the port, MongoDB is bound only to
loopback, and the URI is the dedicated local test target. The integration
fixtures do not use the URI's marker database: each creates a unique
`erp_integration_<ObjectID>` database and drops only that database. The first
test also verifies that MongoDB has an elected primary and transaction support
before it creates test data. The runner does not initialize or reconfigure
the MongoDB service.

To run the backend against a separate local development database rather than
the database configured in `.env`, set both values in that PowerShell process:

```powershell
$env:MONGO_URI = 'mongodb://127.0.0.1:27017/?replicaSet=rs0'
$env:MONGO_DATABASE = 'manufacturing_erp_local'
go run ./cmd/api
```

The process environment overrides `.env`; the integration runner uses its own
`MONGO_INTEGRATION_URI` and never reads `.env`.

Each integration test accepts only a loopback Mongo host, creates its own
fresh `erp_integration_<ObjectID>` database, and drops only that database
during cleanup. Never point `MONGO_INTEGRATION_URI` at a shared or production
database; do not replace the generated URI with a URI for the standard Compose
stack.

When `MONGO_INTEGRATION_URI` is unset, the integration tests skip. A passing
`go test ./...` in that state covers package/unit tests only and is not evidence
that transaction or authenticated workflows ran.

The HTTP workflow test starts the real backend router over the unique test
database. It exercises public registration/login, refresh rotation and logout,
protected-route denial for role-less and read-only users, and role assignment
via the protected `POST /users` endpoint. The bootstrap Super Admin is created
inside the per-test database through the user service; no production or
developer database is involved. The test then runs sales, purchases, and
journal-entry requests through their registered, authenticated API routes and
checks transaction results, balances, idempotency, and unchanged state after
denied/invalid requests.

## Document lifecycle exercised by the backend

- Sales posting occurs once when a draft becomes approved. That path deducts
  inventory and posts receivable, revenue, cost-of-sales, and customer balance
  effects. An approved sale may become invoiced by a conditional status-only
  transition. Cancellation of an approved or invoiced sale reverses the
  original effects; it does not release reserved stock.
- A purchase follows draft -> approved -> received. Receipt adds inventory and
  posts the supplier liability. Cancellation of a received purchase reverses
  these effects in the same transaction. Deletion of a received purchase is
  rejected; cancellation is the supported path.
- Dashboard sales KPIs include approved/invoiced sales and exclude drafts and
  cancellations. Purchase totals include received documents only. This aligns
  the dashboard with posting lifecycle states; receivable/payable amounts still
  use full document totals for pending/partial payment states and are not
  audited remaining-balance calculations.
- Purchase cancellation rejects when available stock or the weighted-average
  valuation cannot support reversing the receipt. It does not clamp quantities
  to zero.
- Status transitions and posting effects use MongoDB transactions and
  conditional expected-state writes. Source document ID and entry type have a
  unique journal index to prevent duplicate posting/reversal entries.
- Manual journal-entry creation requires an `Idempotency-Key` request header.
  Repeating the same payload with the same key returns the existing entry;
  reusing that key with a different payload returns a conflict. The journal
  idempotency index is created at startup.
- `POST /api/v1/inventory/adjustments` and
  `POST /api/v1/inventory/transfers` also require an `Idempotency-Key` header
  (1–128 printable ASCII characters without surrounding whitespace). Each
  endpoint returns HTTP 200 for both the first successful request and a
  same-key/same-payload replay; the adjustment replay includes the original
  `InventoryItem`, while transfer returns no data. Reusing a key with a
  different actor-scoped request returns HTTP 409. A unique MongoDB index on
  the   actor ID and hashed key enforces this across concurrent workers; a same
  actor-scoped key with a changed request returns HTTP 409. The idempotency
  record and all stock/accounting effects commit in one
  transaction.
- No manual journal edit, delete, or reversal route is registered. The HTTP
  suite verifies initial posting, balanced-line enforcement, same-key retry,
  and conflict on a changed request; it does not claim a manual journal
  reversal workflow exists.

Sales `delivered` and `closed` statuses, and purchase invoice/return processing,
have enum/model support but no existing backend lifecycle implementation.
Unsupported status transitions now fail instead of silently changing status.
Their permitted transition paths and accounting effects still require business
rules before those workflows can be enabled.

## Deployment and existing-data checks

The inventory repository creates a unique active-item index on
`(productId, warehouseId)`. Before deploying where inventory data already
exists, inspect and resolve duplicate active records for the same
product/warehouse through a ledger-aware data migration. Index creation will
fail rather than silently merge stock history.
The journal repository also creates a unique source-document/type index.
Before deploying, verify existing source-linked journal entries contain no
duplicate `(sourceDocumentId, entryType)` pairs; reconcile duplicates against
the source documents and account balances before enabling the index.

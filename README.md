# Gosaz E-Commerce Example

A full-stack MVP e-commerce reference application built step-by-step with the [Gosaz](https://github.com/gosaz-dev/gosaz) framework (v0.4; `go.mod` pins a v0.4.1 pseudo-version).

## Features Exercised

- **Schema DSL & Codegen (`saz generate --api`)**: 5 modular domain packages (`accounts`, `catalog`, `cart`, `orders`, `inventory`) with 15 models embedding `<Model>Generated`, functional `schema.*Field` builders, `ForeignKeyField` / `OneToOneField` / `ManyToManyField` (`Through`), `Meta.Constraints`, `Meta.Indexes`, and lifecycle `Hooks()`.
- **Migrations (`cmd/makemigrations` + Gosaz migration runner)**: Driver-specific SQL migrations under `migrations/postgres/` and `migrations/sqlite/` (generated from `./app` models plus hand-written `000002_identity.*.sql`), applied on startup alongside `stores.Migrate` via `db.NewMigrationRunner`.
- **Type-Safe ORM & Transactions**: Generated `*Objects` managers, typed `*FieldsInstance`, `orm.AggregateValues` (`Count`, `Sum`, `Avg`, `Min`, `Max`), and `database.WithTx` with savepoints for atomic checkout and stock restoration.
- **FilterSet & Search**: `filter.NewFilterSet[Product]` with allowlisted lookups (`?name__icontains=`, `?price__gte=`, `?price__lte=`, `?category_id=`).
- **REST API & Auth**: `identity.SetupIdentitySystem` (`/api/auth/login`, `/register`, `/me`), `ReadOnly` ViewSets (`categories`, `tags`, `variants`, `inventory-logs`), `IsAuthenticated` / `IsAdminUser` permissions, `Idempotency-Key` checkout deduplication, and `409 Conflict` oversell protection.
- **Admin Console (`/admin/`)**: All 15 models registered with `ListDisplay`, `ListFilter`, `SearchFields`, `Fieldsets`, custom bulk `Actions`, object-level `HasDeletePermission` guards, live `core.SetDashboard` aggregates, `adminSite.UseDatabaseStores`, and `identity`-backed staff login.
- **Interactive Storefront & Customer Dashboard (`/`)**: Responsive catalog, variant selector, verified-purchase product reviews, slide-over cart drawer with coupon codes, atomic checkout, customer order history, and one-click demo logins.

## Demo Credentials (Auto-Seeded on First Run)

| Role | Email / Username | Password |
| --- | --- | --- |
| **Admin (Staff + Superuser)** | `admin@gosaz-shop.local` / `admin` | `Admin123!` |
| **Store Manager (Staff)** | `manager@gosaz-shop.local` / `manager` | `Manager123!` |
| **VIP Customer** | `alice@example.com` / `alice` | `Customer123!` |
| **Standard Customer** | `bob@example.com` / `bob` | `Customer123!` |

**Sample Coupons:** `GOSAZ20` (20% off $50+), `SAVE25` ($25 off $100+), `FREESHIP` (free shipping).

## Quick Start

### Local (Zero-Config SQLite Fallback or Local PostgreSQL)

```bash
cp .env.example .env
go run ./cmd/server
```

Open:
- **Storefront & Customer Dashboard**: http://127.0.0.1:8000/
- **Admin Console**: http://127.0.0.1:8000/admin/
- **OpenAPI Summary**: http://127.0.0.1:8000/api/openapi.json
- **Health Check**: http://127.0.0.1:8000/health

### Migrations

Driver-specific schema migrations live under `migrations/postgres/` and `migrations/sqlite/`. Each directory contains the generated model schema migration (`000001_initial.*.sql`) followed by the hand-written identity tables migration (`000002_identity.*.sql`).

Regenerate migrations for a driver with `cmd/makemigrations`:

```bash
go run ./cmd/makemigrations -driver postgres -out migrations/postgres
go run ./cmd/makemigrations -driver sqlite -out migrations/sqlite
```

`saz makemigrations` and `saz migrate` are the framework CLI commands (see `saz makemigrations --help` and `saz migrate --help`; for example `saz migrate up`, `saz migrate status`, `saz migrate rollback`).

On startup, the server applies framework store migrations (`stores.Migrate`) and then runs the matching driver directory through Gosaz's migration runner (`db.NewMigrationRunner`). The drift guard test in `app/dbsetup/migrations_drift_test.go` verifies that the committed initial migrations match the current models in `./app`.

### Docker Compose (PostgreSQL 15 + App)

```bash
docker compose up --build
```

## Tests

- Install the `saz` CLI (same as CI; `tests/cli` skips without it):

  ```bash
  go install github.com/gosaz-dev/gosaz/cmd/saz@$(go list -m -f '{{.Version}}' github.com/gosaz-dev/gosaz)
  saz version
  ```

- SQLite (default): each test boots a fresh SQLite database inside `t.TempDir()`.

  ```bash
  go test -race ./...
  ```

- PostgreSQL: set `GOSAZ_TEST_POSTGRES=1` and provide `GOSAZ_DATABASE_HOST`, `GOSAZ_DATABASE_PORT`, `GOSAZ_DATABASE_USER`, `GOSAZ_DATABASE_PASSWORD` (and `GOSAZ_DATABASE_SSLMODE` as needed). Each test creates an isolated `gosaz_test_<hex>` database on the configured PostgreSQL server and drops it on cleanup (see `tests/harness/harness.go`).

  ```bash
  GOSAZ_TEST_POSTGRES=1 GOSAZ_DATABASE_HOST=localhost GOSAZ_DATABASE_PORT=5432 \
    GOSAZ_DATABASE_USER=postgres GOSAZ_DATABASE_PASSWORD=postgres GOSAZ_DATABASE_SSLMODE=disable \
    go test -race ./...
  ```

- Feature coverage: `tests/catalog/catalog.jsonl` lists every documented Gosaz feature; each test names what it proves with a `// covers: F-area-NNN` line above `func`. Generate the coverage report with:

  ```bash
  GOSAZ_COVERAGE_REPORT=1 go test -run TestEveryFeatureCovered ./tests/catalog/
  ```

  This writes `tests/catalog/coverage.md`. Waivers live in `tests/catalog/waivers.json` with a reason each.

- Framework bugs: a test that hits a known framework bug calls `t.Skip("framework bug gosaz-dev/gosaz#NNN: ...")` and keeps the documented assertion after it. Each `tests/<area>/FINDINGS.md` lists findings.

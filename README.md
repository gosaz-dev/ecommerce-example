# Forge E-Commerce Example

A full-stack MVP e-commerce reference application built step-by-step with the [Forge](https://github.com/forgego/forge) framework (`v0.2+`).

## Features Exercised

- **Schema DSL & Codegen (`forge generate --api`)**: 5 modular domain packages (`accounts`, `catalog`, `cart`, `orders`, `inventory`) with 15 models embedding `<Model>Generated`, functional `schema.*Field` builders, `ForeignKeyField` / `OneToOneField` / `ManyToManyField` (`Through`), `Meta.Constraints`, `Meta.Indexes`, and lifecycle `Hooks()`.
- **Migrations (`cmd/makemigrations` + Forge migration runner)**: Driver-specific SQL migrations under `migrations/postgres/` and `migrations/sqlite/` (generated from `./app` models plus hand-written `000002_identity.*.sql`), applied on startup alongside `stores.Migrate` via `db.NewMigrationRunner`.
- **Type-Safe ORM & Transactions**: Generated `*Objects` managers, typed `*FieldsInstance`, `orm.AggregateValues` (`Count`, `Sum`, `Avg`, `Min`, `Max`), and `database.WithTx` with savepoints for atomic checkout and stock restoration.
- **FilterSet & Search**: `filter.NewFilterSet[Product]` with allowlisted lookups (`?name__icontains=`, `?price__gte=`, `?price__lte=`, `?category_id=`).
- **REST API & Auth**: `identity.SetupIdentitySystem` (`/api/auth/login`, `/register`, `/me`), `ReadOnly` ViewSets (`categories`, `tags`, `variants`, `inventory-logs`), `IsAuthenticated` / `IsAdminUser` permissions, `Idempotency-Key` checkout deduplication, and `409 Conflict` oversell protection.
- **Admin Console (`/admin/`)**: All 15 models registered with `ListDisplay`, `ListFilter`, `SearchFields`, `Fieldsets`, custom bulk `Actions`, object-level `HasDeletePermission` guards, live `core.SetDashboard` aggregates, `adminSite.UseDatabaseStores`, and `identity`-backed staff login.
- **Interactive Storefront & Customer Dashboard (`/`)**: Responsive catalog, variant selector, verified-purchase product reviews, slide-over cart drawer with coupon codes, atomic checkout, customer order history, and one-click demo logins.

## Demo Credentials (Auto-Seeded on First Run)

| Role | Email / Username | Password |
| --- | --- | --- |
| **Admin (Staff + Superuser)** | `admin@forge-shop.local` / `admin` | `Admin123!` |
| **Store Manager (Staff)** | `manager@forge-shop.local` / `manager` | `Manager123!` |
| **VIP Customer** | `alice@example.com` / `alice` | `Customer123!` |
| **Standard Customer** | `bob@example.com` / `bob` | `Customer123!` |

**Sample Coupons:** `FORGE20` (20% off $50+), `SAVE25` ($25 off $100+), `FREESHIP` (free shipping).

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

On startup, the server applies framework store migrations (`stores.Migrate`) and then runs the matching driver directory through Forge's migration runner (`db.NewMigrationRunner`). The drift guard test in `app/dbsetup/migrations_drift_test.go` verifies that the committed initial migrations match the current models in `./app`.

### Docker Compose (PostgreSQL 15 + App)

```bash
docker compose up --build
```

## Running Tests

```bash
go test -race ./...
```

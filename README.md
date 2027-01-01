# Gosaz Shop: B2C and B2B E-Commerce Example

Reference Go e-commerce application built with [Gosaz](https://github.com/gosaz-dev/gosaz) (`v0.7.1`) and PostgreSQL. It exercises Gosaz [models and AST codegen](https://gosaz-dev.github.io/gosaz/docs/models), [SQL migrations](https://gosaz-dev.github.io/gosaz/docs/migrations), [REST API viewsets](https://gosaz-dev.github.io/gosaz/docs/api/overview), [transactional operations](https://gosaz-dev.github.io/gosaz/docs/operations), [audit logging](https://gosaz-dev.github.io/gosaz/docs/audit-log), and the [embedded React admin panel](https://gosaz-dev.github.io/gosaz/docs/admin/overview) in one codebase.

## What is inside

### 14 apps (`app/*`) and 44 models

Generated with `saz generate` and migrated with `saz makemigrations`:

- `app/auth`: extends built-in `identity.User` via `schema.Meta{Extends: schema.ExtendsIdentityUser}` (`display_name`, `phone`, `customer_tier`, `loyalty_points`, `marketing_opt_in`, `default_currency`) plus `Address` with a PostgreSQL partial unique default index.
- `app/catalog`: `Brand`, hierarchical `Category`, `Product` (with `schema.JSON` attributes), `ProductVariant` (minor-unit `*_cents` pricing and JSON options), `ProductImage`, `Tag`, `ProductTag`, `Collection`, `CollectionProduct`.
- `app/inventory`: multi-warehouse `Warehouse`, `StockItem` (`OperationOnly` counters and `CHECK` constraints), `StockReservation`, and an immutable `StockMovement` ledger.
- `app/suppliers`: `Supplier`, `PurchaseOrder` and `PurchaseOrderItem` receiving, and two-step inter-warehouse `StockTransfer` (`transfer_out` / `transfer_in`).
- `app/b2b`: `CompanyAccount` (net-terms credit limit and exposure), `CompanyMember`, tiered `PriceList` and `PriceListEntry`, and `QuoteRequest` (RFQ to credit-checked order conversion).
- `app/promotions`: `Coupon` (`percentage`, `fixed_amount`, `free_shipping`, usage and per-user limits) and `CouponRedemption`.
- `app/giftcards`: `GiftCard` (`OperationOnly` balance and status) and an immutable `GiftCardTransaction` ledger.
- `app/loyalty`: `LoyaltyRule` tier multipliers and an immutable `LoyaltyTransaction` ledger with tier promotion (`standard` -> `silver` -> `gold` -> `vip`) and points-to-gift-card redemption.
- `app/cart`: `Cart` (authenticated and guest session token, partial unique active cart per user) and `CartItem`.
- `app/orders`: `Order` and `OrderItem` financial and `schema.JSON` address snapshots (`OperationOnly` status and totals).
- `app/payments`: `Payment` and `Refund` (`OperationOnly` status and amounts).
- `app/fulfillment`: `Shipment`, `ShipmentItem`, `ReturnRequest` (RMA), `ReturnItem`.
- `app/engagement`: verified-purchase `Review` (links delivered `order_item_id`) and `WishlistItem`.
- `app/notifications`: `WebhookEndpoint` (`schema.WriteOnly()` HMAC signing secret), post-commit `WebhookDelivery` outbox, and `BackInStockAlert` triggers.

### Operations, API, admin, and storefront

- `app/operations`: 15+ state transitions executed through `operation.Runner` and `audit.NewSQLSink` (`audit.FailClosed`), using `SELECT ... FOR UPDATE`, per-record `AuditDetails`, and post-commit `operation.Effect` callbacks for webhooks and restock alerts.
- Gosaz `v0.7.1` runtime features: `schema.JSON` serialization with PostgreSQL GIN JSONB indexes, dynamic admin dashboard via `core.SetDashboardFunc`, merged `gosaz_audit_events` in `/admin/api/activity` and `/admin/api/{model}/{id}/history`, read-only `OperationOnlyFields` in admin fieldsets, `IdempotencyMiddleware` on `DatabaseStore` (`422` `IDEMPOTENCY_CONFLICT` on payload mismatch, `409` on in-flight collisions), Bearer/cookie `POST /api/auth/logout`, structured `logging.access` config, RFC 7807 `application/problem+json` responses with `request_id`, and the Swiss-minimal Admin UI with interactive calendar pickers and collapsible sections.
- Admin (`/admin/`): typed `admin.Config[T]`, `admin/useradmin`, three server-driven plugins (`Analytics`, `Warehouse & Procurement`, `B2B Desk`), and an embedded React UI extension (`/admin/ext/commerce-ops/ops-center`) with custom field editors and action forms.
- Storefront (`/`): self-hosted SVG assets, variant picker, product spec and review modal, cart drawer with coupon validation, gift card lookup, loyalty wallet, B2B RFQ portal, and idempotent checkout.

## Run with Docker Compose

```bash
docker compose up --build
```

Services started by `compose.yaml`:

1. `db` (`postgres:17-alpine`) with `pg_isready` healthcheck
2. `migrate` (runs `/app/server migrate up` for framework, identity, audit, and app migrations)
3. `app` (serves storefront, REST API v1, OpenAPI 3.0, and admin UI on `:8000`, seeding demo data when `GOSAZ_SEED_DEMO=true`)

Endpoints:

- Storefront: `http://127.0.0.1:8000/`
- Admin panel: `http://127.0.0.1:8000/admin/`
- OpenAPI 3.0 spec: `http://127.0.0.1:8000/api/openapi.json`
- Readiness probe: `http://127.0.0.1:8000/health/ready`

### Demo accounts

| Role | Email / Username | Password |
| --- | --- | --- |
| Admin (Staff + Superuser) | `admin@gosaz-shop.local` / `admin` | `AdminPass1234!` |
| Operations Manager (Staff) | `manager@gosaz-shop.local` / `manager` | `ManagerPass123!` |
| VIP Customer and B2B Admin (Acme) | `alice@example.com` / `alice` | `CustomerPass123!` |
| Standard Customer | `bob@example.com` / `bob` | `CustomerPass123!` |

Sample coupons: `GOSAZ20` (20% off $50+), `SAVE25` ($25 off $100+), `FREESHIP` (free shipping).
Sample gift cards: `GIFT-VIP-100` ($100.00), `GIFT-WELCOME-25` ($25.00).

## Local CLI workflow

```bash
# Install saz matching go.mod
go install github.com/gosaz-dev/gosaz/cmd/saz@v0.7.1

# Start PostgreSQL only
docker compose up -d --wait db

# Verify generated code and apply migrations
saz generate --check
saz migrate up
saz migrate status

# Run PostgreSQL integration tests
go test -race -v ./tests/...
```

## Documentation

- [Gosaz documentation](https://gosaz-dev.github.io/gosaz/docs/)
- [Installation](https://gosaz-dev.github.io/gosaz/docs/installation) and [Tutorial](https://gosaz-dev.github.io/gosaz/docs/tutorial)
- [Support status](https://gosaz-dev.github.io/gosaz/docs/status)
- [Gosaz repository](https://github.com/gosaz-dev/gosaz)

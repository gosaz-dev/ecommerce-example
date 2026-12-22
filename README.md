# Gosaz Shop — Enterprise B2C & B2B E-Commerce Reference Platform

A full-featured, enterprise-structured B2C & B2B e-commerce backend, Admin control plane, and accessible storefront built with **[Gosaz](https://github.com/gosaz-dev/gosaz) `v0.7.0`** and **PostgreSQL**.

## Architecture Highlights

- **14 Bounded-Context Apps (`app/*`) & 44 Domain Models** generated with `saz generate` and `saz makemigrations`:
  - `app/auth`: Extends Gosaz's built-in `identity.User` via `schema.Meta{Extends: schema.ExtendsIdentityUser}` (`display_name`, `phone`, `customer_tier`, `loyalty_points`, `marketing_opt_in`, `default_currency`) + `Address` with PostgreSQL partial unique default index.
  - `app/catalog`: `Brand`, hierarchical `Category`, `Product` (SPU with native `schema.JSON` attributes), `ProductVariant` (SKU with integer minor-unit `*_cents` pricing & native JSON options), `ProductImage`, `Tag`, `ProductTag`, `Collection`, `CollectionProduct`.
  - `app/inventory`: Multi-warehouse `Warehouse` (priority-based allocation), `StockItem` (`OperationOnly` counters + `CHECK` invariants), `StockReservation`, and immutable `StockMovement` ledger.
  - `app/suppliers`: Upstream `Supplier`, inbound `PurchaseOrder` & `PurchaseOrderItem` receiving, and two-step inter-warehouse `StockTransfer` (`transfer_out` / `transfer_in`).
  - `app/b2b`: `CompanyAccount` (Net Terms credit limit & exposure), `CompanyMember`, volume-tiered `PriceList` & `PriceListEntry`, and `QuoteRequest` (RFQ -> Approval -> Credit-Checked B2B Order conversion).
  - `app/promotions`: `Coupon` (`percentage`, `fixed_amount`, `free_shipping`, usage & per-user limits) + `CouponRedemption`.
  - `app/giftcards`: Prepaid `GiftCard` (`OperationOnly` balance/status) + immutable `GiftCardTransaction` ledger.
  - `app/loyalty`: Configurable `LoyaltyRule` tier multipliers + immutable `LoyaltyTransaction` ledger with automatic tier promotion (`standard` -> `silver` -> `gold` -> `vip`) and points-to-gift-card redemption.
  - `app/cart`: `Cart` (authenticated & guest session token, partial unique active cart per user) + `CartItem`.
  - `app/orders`: Immutable `Order` & `OrderItem` financial and native `schema.JSON` address snapshots (`OperationOnly` status/totals).
  - `app/payments`: `Payment` & `Refund` (`OperationOnly` status/amounts).
  - `app/fulfillment`: `Shipment`, `ShipmentItem`, `ReturnRequest` (RMA), `ReturnItem`.
  - `app/engagement`: Verified-purchase `Review` (auto-links delivered `order_item_id`) + `WishlistItem`.
  - `app/notifications`: `WebhookEndpoint` (with `schema.WriteOnly()` HMAC signing secret), post-commit `WebhookDelivery` transactional outbox, and `BackInStockAlert` waitlist triggers.
- **15+ Transactional Business Operations (`app/operations`)**: All state transitions execute through `operation.Runner` + `audit.NewSQLSink` (`audit.FailClosed`) with deadlock-free `SELECT ... FOR UPDATE`, per-record `AuditDetails` (`ObjectID`, `ObjectRepr`, `CorrelationID`), and post-commit `operation.Effect` callbacks (webhook outbox fan-out and back-in-stock notifications).
- **Gosaz `v0.7.0` Capabilities Exercised End-to-End**:
  - `schema.JSON` native JSON serialization across REST serializers, Admin CRUD/export, and PostgreSQL GIN JSONB indexes.
  - Per-request dynamic Admin dashboard via `core.SetDashboardFunc`.
  - Admin `/admin/api/activity` and `/admin/api/{model}/{id}/history` automatically merging `gosaz_audit_events` from `operation.Runner`.
  - `OperationOnlyFields` preserved as read-only inside declared Admin `Fieldsets`, choice field filters, and computed `ListDisplay` columns.
  - `IdempotencyMiddleware` backed by `DatabaseStore` returning `422 Unprocessable Entity` (`IDEMPOTENCY_CONFLICT`) on payload mismatch and `409 Conflict` on in-flight collisions.
  - Bearer/cookie `POST /api/auth/logout` session revocation, `logging.access` configuration (`quiet`, `skip_paths`, `fields`), request-scoped `log.FromContext(ctx)`, RFC 7807 `application/problem+json` with `request_id`, and Admin UI extension SPA fallback (`/admin/ext/commerce-ops/ops-center`).
- **Embedded Enterprise Admin (`/admin/`)**: Typed `admin.Config[T]`, `admin/useradmin`, 3 server-driven plugins (`Analytics`, `Warehouse & Procurement`, `B2B Desk`), and an embedded React UI Extension (Live Enterprise Ops Command Center, USD field editors, custom action forms).
- **Accessible Enterprise Storefront (`/`)**: Self-hosted SVG assets, reactive variant picker, product spec & verified review modal, cart drawer with real-time coupon validation, gift card lookup/redemption, loyalty wallet, B2B RFQ portal, and idempotent checkout.

## Quick Start (Docker Compose)

```bash
docker compose up --build
```

Services started by `compose.yaml`:
1. **`db`** (`postgres:17-alpine`) with `pg_isready` healthcheck
2. **`migrate`** (runs `/app/server migrate up` for framework, identity, audit, and app migrations)
3. **`app`** (serves storefront, REST API v1, OpenAPI 3.0, and Admin UI on `:8000`, auto-seeding demo data when `GOSAZ_SEED_DEMO=true`)

Open:
- Storefront: http://127.0.0.1:8000/
- Admin Panel: http://127.0.0.1:8000/admin/
- OpenAPI 3.0 Spec: http://127.0.0.1:8000/api/openapi.json
- Readiness Probe: http://127.0.0.1:8000/health/ready

### Demo Accounts

| Role | Email / Username | Password |
|---|---|---|
| Admin (Staff + Superuser) | `admin@gosaz-shop.local` / `admin` | `AdminPass1234!` |
| Operations Manager (Staff) | `manager@gosaz-shop.local` / `manager` | `ManagerPass123!` |
| VIP Customer & B2B Admin (Acme) | `alice@example.com` / `alice` | `CustomerPass123!` |
| Standard Customer | `bob@example.com` / `bob` | `CustomerPass123!` |

Sample coupons: `GOSAZ20` (20% off $50+), `SAVE25` ($25 off $100+), `FREESHIP` (free shipping).
Sample gift cards: `GIFT-VIP-100` ($100.00), `GIFT-WELCOME-25` ($25.00).

## Local CLI Workflow

```bash
# Install saz matching go.mod
go install github.com/gosaz-dev/gosaz/cmd/saz@v0.7.0

# Start PostgreSQL only
docker compose up -d --wait db

# Verify generated code & apply migrations
saz generate --check
saz migrate up
saz migrate status

# Run full PostgreSQL integration test suite
go test -race -v ./tests/...
```

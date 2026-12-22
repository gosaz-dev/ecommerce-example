package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/promotions"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	apitest "github.com/gosaz-dev/gosaz/api/testing"
	"github.com/gosaz-dev/gosaz/api/throttling"
	"github.com/gosaz-dev/gosaz/api/versioning"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/filter"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/server"
)

func TestORMHooksAggregatesSavepointsAndFilterSet(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	// 1. Lifecycle hooks: Coupon.BeforeSave uppercases code; Coupon.Clean rejects percentage > 100.
	c, err := promotions.CouponObjects.New()
	if err != nil {
		t.Fatalf("CouponObjects.New: %v", err)
	}
	c.Code = "  summer50  "
	c.Name = "Summer Half Off"
	c.DiscountType = "percentage"
	c.DiscountValue = 50
	if err := promotions.CouponObjects.Create(ctx, c); err != nil {
		t.Fatalf("Create valid coupon: %v", err)
	}
	if c.Code != "SUMMER50" {
		t.Fatalf("BeforeSave did not uppercase coupon code: got %q", c.Code)
	}

	bad, err := promotions.CouponObjects.New()
	if err != nil {
		t.Fatalf("CouponObjects.New: %v", err)
	}
	bad.Code = "BAD150"
	bad.Name = "Invalid Percent"
	bad.DiscountType = "percentage"
	bad.DiscountValue = 150
	if err := promotions.CouponObjects.Create(ctx, bad); err == nil {
		t.Fatal("expected Clean() hook to reject percentage > 100")
	}

	// 2. ORM Aggregates (Count, Sum, Avg, Min, Max) on ProductVariant.
	qs := catalog.ProductVariantObjects.QuerySet()
	agg, err := orm.AggregateValues(ctx, qs,
		orm.Count("id"),
		orm.Sum("price_cents"),
		orm.Avg("price_cents"),
		orm.Min("price_cents"),
		orm.Max("price_cents"),
	)
	if err != nil {
		t.Fatalf("orm.AggregateValues: %v", err)
	}
	if len(agg) < 5 {
		t.Fatalf("expected 5 aggregate values, got %v", agg)
	}

	// 3. QuerySet.Values, ValuesList, Exists, First, Last.
	exists, err := catalog.BrandObjects.QuerySet().Exists(ctx)
	if err != nil || !exists {
		t.Fatalf("BrandObjects.Exists() = (%v, %v), want (true, nil)", exists, err)
	}
	firstBrand, err := catalog.BrandObjects.QuerySet().First(ctx)
	if err != nil || firstBrand == nil {
		t.Fatalf("BrandObjects.First() = (%v, %v)", firstBrand, err)
	}
	lastBrand, err := catalog.BrandObjects.QuerySet().Last(ctx)
	if err != nil || lastBrand == nil {
		t.Fatalf("BrandObjects.Last() = (%v, %v)", lastBrand, err)
	}
	vals, err := catalog.BrandObjects.QuerySet().Limit(2).Values("name", "slug").All(ctx)
	if err != nil || len(vals) != 2 {
		t.Fatalf("BrandObjects.Values() = (%d rows, %v), want 2", len(vals), err)
	}
	vlist, err := catalog.BrandObjects.QuerySet().Limit(2).ValuesList("slug").All(ctx)
	if err != nil || len(vlist) != 2 {
		t.Fatalf("BrandObjects.ValuesList() = (%d rows, %v), want 2", len(vlist), err)
	}

	// 4. Transaction with Savepoint partial rollback.
	err = env.DB.WithTx(ctx, func(tx *db.Tx) error {
		tagMgr := catalog.TagObjects.WithTx(tx)
		kept := &catalog.Tag{}
		kept.Name = "Kept Tag"
		kept.Slug = "kept-tag"
		if err := tagMgr.Create(ctx, kept); err != nil {
			return err
		}
		sp, err := tx.CreateSavepoint("sp_discard")
		if err != nil {
			return err
		}
		rolled := &catalog.Tag{}
		rolled.Name = "Rolled Back Tag"
		rolled.Slug = "rolled-back-tag"
		if err := tagMgr.Create(ctx, rolled); err != nil {
			return err
		}
		return sp.RollbackToSavepoint()
	})
	if err != nil {
		t.Fatalf("WithTx + savepoint: %v", err)
	}
	keptCount, _ := catalog.TagObjects.QuerySet().Filter(catalog.TagFields.Slug.Eq("kept-tag")).Count(ctx)
	rolledCount, _ := catalog.TagObjects.QuerySet().Filter(catalog.TagFields.Slug.Eq("rolled-back-tag")).Count(ctx)
	if keptCount != 1 || rolledCount != 0 {
		t.Fatalf("savepoint rollback mismatch: kept=%d rolled=%d (want 1, 0)", keptCount, rolledCount)
	}

	// 5. AST FilterSet[Product] with allowlisted fields/lookups.
	fs, err := filter.NewFilterSet[catalog.Product]()
	if err != nil {
		t.Fatalf("NewFilterSet[Product]: %v", err)
	}
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields = map[string][]string{"*": {"title", "status"}, "Product": {"title", "status"}}
	sec.AllowedLookups = map[string][]string{"title": {"icontains"}, "status": {"exact"}}
	fs.WithQueryset(catalog.ProductObjects.QuerySet()).WithSecurity(sec)
	filterReq := httptest.NewRequest(http.MethodGet, "/products/?title__icontains=Keyboard&status=active", nil)
	filteredQS, err := fs.ApplyQueryParams(ctx, filterReq)
	if err != nil {
		t.Fatalf("FilterSet.Apply: %v", err)
	}
	matched, err := filteredQS.All(ctx)
	if err != nil || len(matched) != 1 {
		t.Fatalf("FilterSet matched %d products (err=%v), want 1", len(matched), err)
	}
}

func TestRESTPaginationThrottlingVersioningAuthAndAPITest(t *testing.T) {
	env := newTestEnv(t)

	// 1. PaginationLimitOffset on /api/v1/brands/?limit=2&offset=1
	respBrands, bodyBrands := env.doJSON(t, http.MethodGet, "/api/v1/brands/?limit=2&offset=1", nil, nil)
	if respBrands.StatusCode != http.StatusOK {
		t.Fatalf("brands limit/offset failed (%d): %s", respBrands.StatusCode, string(bodyBrands))
	}

	// 2. PaginationAuto on /api/v1/products/ (page_number, limit_offset, and 400 on ?cursor=)
	respPage, _ := env.doJSON(t, http.MethodGet, "/api/v1/products/?page=1&page_size=3", nil, nil)
	if respPage.StatusCode != http.StatusOK {
		t.Fatalf("products page_number failed (%d)", respPage.StatusCode)
	}
	respLO, _ := env.doJSON(t, http.MethodGet, "/api/v1/products/?limit=2&offset=0", nil, nil)
	if respLO.StatusCode != http.StatusOK {
		t.Fatalf("products limit_offset failed (%d)", respLO.StatusCode)
	}
	respCursor, _ := env.doJSON(t, http.MethodGet, "/api/v1/products/?cursor=abc", nil, nil)
	if respCursor.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on unsupported ?cursor=, got %d", respCursor.StatusCode)
	}

	// 3. Custom ViewSet action: GET /api/v1/products/featured
	respFeat, bodyFeat := env.doJSON(t, http.MethodGet, "/api/v1/products/featured", nil, nil)
	if respFeat.StatusCode != http.StatusOK || !strings.Contains(string(bodyFeat), `"featured"`) {
		t.Fatalf("products/featured failed (%d): %s", respFeat.StatusCode, string(bodyFeat))
	}

	// 4. Built-in JWTAuthentication + APIKeyAuthentication + Throttling (429 + Retry-After) + HeaderVersioning via apitest.NewApp.
	secret := []byte("super-secret-jwt-key-for-testing-32bytes!")
	jwtAuth := authentication.NewJWTAuthentication(secret, func(claims authentication.JWTClaims) (interface{}, error) {
		return principal.Principal{ID: fmt.Sprint(claims["sub"]), Kind: principal.KindUser, DisplayName: "jwt-user"}, nil
	})
	apiKeyAuth := authentication.NewAPIKeyAuthentication(func(key string) (interface{}, error) {
		if key == "valid-api-key-123" {
			return principal.Principal{ID: "99", Kind: principal.KindUser, DisplayName: "svc"}, nil
		}
		return nil, nil
	})

	vs := api.NewConfigurableViewSet(&api.ViewSetConfig[catalog.Tag]{
		Model:          &catalog.Tag{},
		Queryset:       catalog.TagObjects,
		Serializer:     api.NewBaseSerializer(nil),
		ReadOnly:       true,
		Authentication: []authentication.Authentication{jwtAuth, apiKeyAuth},
		Permissions:    []permissions.Permission{permissions.NewIsAuthenticated()},
		Throttles:      []throttling.Throttle{throttling.NewAnonRateThrottle("2/min")},
		Versioning:     versioning.NewHeaderVersioning(),
	})

	r := server.NewRouter()
	ar := api.NewRouter("/api/v1")
	ar.Register("secure-tags", vs)
	ar.RegisterRoutes(r)

	// Unauthenticated request must return 401 with WWW-Authenticate: Bearer
	rec401 := httptest.NewRecorder()
	req401 := httptest.NewRequest(http.MethodGet, "/api/v1/secure-tags/", nil)
	r.ServeHTTP(rec401, req401)
	if rec401.Code != http.StatusUnauthorized || rec401.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("expected 401 with WWW-Authenticate, got %d hdr=%q", rec401.Code, rec401.Header().Get("WWW-Authenticate"))
	}

	// Valid X-API-Key succeeds (200)
	recKey := httptest.NewRecorder()
	reqKey := httptest.NewRequest(http.MethodGet, "/api/v1/secure-tags/", nil)
	reqKey.Header.Set("X-API-Key", "valid-api-key-123")
	r.ServeHTTP(recKey, reqKey)
	if recKey.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-API-Key, got %d: %s", recKey.Code, recKey.Body.String())
	}

	// Throttle check: 3rd anonymous request hits 429 + Retry-After
	publicVS := api.NewConfigurableViewSet(&api.ViewSetConfig[catalog.Tag]{
		Model:       &catalog.Tag{},
		Queryset:    catalog.TagObjects,
		Serializer:  api.NewBaseSerializer(nil),
		ReadOnly:    true,
		Permissions: []permissions.Permission{permissions.NewAllowAny()},
		Throttles:   []throttling.Throttle{throttling.NewAnonRateThrottle("2/min")},
	})
	tr := server.NewRouter()
	tar := api.NewRouter("/api/v1")
	tar.Register("throttled-tags", publicVS)
	tar.RegisterRoutes(tr)

	var got429 bool
	for i := 0; i < 4; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/throttled-tags/", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		tr.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "" {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("expected 429 Too Many Requests with Retry-After header from AnonRateThrottle")
	}

	// apitest.NewApp + Client + AsPrincipal
	app := apitest.NewApp(t, apitest.WithHandler(r))
	alice := principal.Principal{ID: "3", Kind: principal.KindUser, DisplayName: "alice"}
	client := app.Client().AsPrincipal(alice)
	res := client.Get("/api/v1/secure-tags/")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("apitest AsPrincipal GET failed (%d)", res.StatusCode)
	}
}

func TestAdminExportHistoryActivityAndSavedViewsAPI(t *testing.T) {
	env := newTestEnv(t)

	// Login to Admin as superadmin.
	resp, body := env.doJSON(t, http.MethodPost, "/admin/api/login", map[string]string{
		"username": "admin",
		"password": "AdminPass1234!",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login failed (%d): %s", resp.StatusCode, string(body))
	}
	var loginPayload map[string]any
	_ = json.Unmarshal(body, &loginPayload)
	token, _ := loginPayload["token"].(string)
	hdrs := map[string]string{"Authorization": "Bearer " + token}

	// 1. Export CSV & JSON on orders.
	respCSV, bodyCSV := env.doJSON(t, http.MethodGet, "/admin/api/orders/export?format=csv", nil, hdrs)
	if respCSV.StatusCode != http.StatusOK || !strings.Contains(string(bodyCSV), "ORD-2026-DEMO01") {
		t.Fatalf("admin orders CSV export failed (%d): %s", respCSV.StatusCode, string(bodyCSV))
	}
	respJSON, bodyJSON := env.doJSON(t, http.MethodGet, "/admin/api/orders/export?format=json", nil, hdrs)
	if respJSON.StatusCode != http.StatusOK || !strings.Contains(string(bodyJSON), "ORD-2026-DEMO01") {
		t.Fatalf("admin orders JSON export failed (%d)", respJSON.StatusCode)
	}

	// 2. Patch Product #1 via Admin API -> verify record history + global activity log.
	respPatch, bodyPatch := env.doJSON(t, http.MethodPatch, "/admin/api/products/1", map[string]any{
		"subtitle": "Updated subtitle for audit history check",
	}, hdrs)
	if respPatch.StatusCode != http.StatusOK {
		t.Fatalf("admin PATCH product failed (%d): %s", respPatch.StatusCode, string(bodyPatch))
	}
	respHist, bodyHist := env.doJSON(t, http.MethodGet, "/admin/api/products/1/history", nil, hdrs)
	if respHist.StatusCode != http.StatusOK || !strings.Contains(string(bodyHist), "subtitle") {
		t.Fatalf("admin product history missing change diff (%d): %s", respHist.StatusCode, string(bodyHist))
	}
	respAct, bodyAct := env.doJSON(t, http.MethodGet, "/admin/api/activity?limit=10", nil, hdrs)
	if respAct.StatusCode != http.StatusOK || !strings.Contains(string(bodyAct), `"results"`) {
		t.Fatalf("admin global activity failed (%d): %s", respAct.StatusCode, string(bodyAct))
	}

	// 3. Saved Views CRUD API (POST -> GET -> DELETE).
	respCreateSV, bodyCreateSV := env.doJSON(t, http.MethodPost, "/admin/api/saved-views/orders/", map[string]any{
		"name":     "VIP Orders",
		"filters":  map[string]any{"status": "completed"},
		"ordering": []string{"-placed_at"},
	}, hdrs)
	if respCreateSV.StatusCode != http.StatusCreated && respCreateSV.StatusCode != http.StatusOK {
		t.Fatalf("create saved view failed (%d): %s", respCreateSV.StatusCode, string(bodyCreateSV))
	}
	var sv map[string]any
	_ = json.Unmarshal(bodyCreateSV, &sv)
	svID := fmt.Sprint(sv["id"])

	respListSV, bodyListSV := env.doJSON(t, http.MethodGet, "/admin/api/saved-views/orders/", nil, hdrs)
	if respListSV.StatusCode != http.StatusOK || !strings.Contains(string(bodyListSV), "VIP Orders") {
		t.Fatalf("list saved views missing VIP Orders (%d): %s", respListSV.StatusCode, string(bodyListSV))
	}
	if svID != "" && svID != "<nil>" {
		respDelSV, _ := env.doJSON(t, http.MethodDelete, "/admin/api/saved-views/orders/"+svID, nil, hdrs)
		if respDelSV.StatusCode != http.StatusNoContent && respDelSV.StatusCode != http.StatusOK {
			t.Fatalf("delete saved view failed (%d)", respDelSV.StatusCode)
		}
	}
}

func TestServerHealthProbesIdentityPolicyAndGoMigration(t *testing.T) {
	env := newTestEnv(t)

	// 1. Liveness & Readiness probes + X-Request-ID propagation.
	respLive, _ := env.doJSON(t, http.MethodGet, "/health/live", nil, map[string]string{"X-Request-ID": "req-e2e-999"})
	if respLive.StatusCode != http.StatusOK {
		t.Fatalf("/health/live = %d, want 200", respLive.StatusCode)
	}
	if got := respLive.Header.Get("X-Request-ID"); got != "req-e2e-999" {
		t.Fatalf("X-Request-ID echo = %q, want req-e2e-999", got)
	}

	// 2. Identity password policy rejects short password (< 12 chars).
	respWeak, bodyWeak := env.doJSON(t, http.MethodPost, "/api/auth/register", map[string]any{
		"username": fmt.Sprintf("weak_%d", time.Now().UnixNano()),
		"email":    fmt.Sprintf("weak_%d@example.com", time.Now().UnixNano()),
		"password": "short",
	}, nil)
	if respWeak.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for weak password, got %d: %s", respWeak.StatusCode, string(bodyWeak))
	}

	// 3. Verify Go data migration 000003_normalize_coupons is recorded in gosaz_migrations.
	var migCount int
	if err := env.DB.QueryRow(`SELECT count(*) FROM gosaz_migrations WHERE version = 3 AND name = 'normalize_coupons'`).Scan(&migCount); err != nil {
		t.Fatalf("query gosaz_migrations: %v", err)
	}
	if migCount != 1 {
		t.Fatalf("expected Go migration 000003_normalize_coupons applied, got count=%d", migCount)
	}
}

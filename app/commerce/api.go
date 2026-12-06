package commerce

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/ecommerce-example/app/accounts"
	"github.com/gosaz-dev/ecommerce-example/app/cart"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/dashboard"
	"github.com/gosaz-dev/ecommerce-example/app/inventory"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/api/rest"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/parsers"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/api/renderers"
	"github.com/gosaz-dev/gosaz/api/throttling"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/filter"
	"github.com/gosaz-dev/gosaz/identity"
	identitymodels "github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/server"
)

// RegisterAll wires identity & admin auth and mounts all /api/v1 REST endpoints
// using managers bound to database.
func RegisterAll(router *server.Router, cfg *config.Config, database *db.DB, idSys *identity.IdentitySystem, adminSite *admin.Site) error {
	// Wire Gosaz Admin authentication to identity.UserRepo so seeded staff users
	// (e.g. admin@gosaz-shop.local / manager@gosaz-shop.local) can sign into /admin.
	if adminSite != nil && idSys != nil {
		adminSite.SetUserStore(idSys.UserRepo)
		adminSite.SetLoginAuthenticator(&identityAdminAuthenticator{idSys: idSys})
	}

	svc, err := newService(cfg, database, idSys)
	if err != nil {
		return err
	}

	// Build API authenticators for ViewSets (accepts Bearer <session_key> or Token <session_key>).
	sessionLookup := func(token string) (interface{}, error) {
		return svc.resolveUserFromToken(context.Background(), token)
	}
	tokenAuth := newSessionTokenAuthentication(sessionLookup)
	svc.initAPIAuth()
	jwtAuth := svc.jwtAuthentication()
	apiKeyAuth := svc.apiKeyAuthentication()
	writeAuth := []authentication.Authentication{tokenAuth}
	if jwtAuth != nil {
		writeAuth = append(writeAuth, jwtAuth)
	}
	writeAuth = append(writeAuth, apiKeyAuth)

	apiRouter := api.NewRouter("/api/v1")

	// Read-only catalog & inventory ViewSets (demonstrates ViewSet.ReadOnly = true).
	catVS := catalog.NewCategoryViewSet()
	catVS.Queryset = svc.categories
	catVS.ReadOnly = true
	apiRouter.Register("categories", catVS)

	tagVS := catalog.NewTagViewSet()
	tagVS.Queryset = svc.tags
	tagVS.ReadOnly = true
	apiRouter.Register("tags", tagVS)

	varVS := catalog.NewProductVariantViewSet()
	varVS.Queryset = svc.productVariants
	varVS.ReadOnly = true
	apiRouter.Register("variants", varVS)

	invVS := inventory.NewInventoryLogViewSet()
	invVS.Queryset = svc.inventoryLogs
	invVS.ReadOnly = true
	invVS.Authentication = writeAuth
	invVS.Permissions = []permissions.Permission{permissions.NewIsAdminUser()}
	apiRouter.Register("inventory-logs", invVS)

	// Products ViewSet (public read, staff write).
	prodVS := catalog.NewProductViewSet()
	prodVS.Queryset = svc.products
	prodVS.Authentication = writeAuth
	prodVS.Permissions = []permissions.Permission{permissions.NewIsAuthenticatedOrReadOnly()}
	prodVS.Filterable = []string{"category_id", "is_featured", "is_active", "name", "price"}
	prodVS.Renderers = []renderers.Renderer{renderers.NewJSONRenderer(), renderers.NewCSVRenderer()}
	apiRouter.Register("products", prodVS)

	// Reviews ViewSet (public read, authenticated write).
	revVS := catalog.NewProductReviewViewSet()
	revVS.Queryset = svc.productReviews
	revVS.Authentication = writeAuth
	revVS.Permissions = []permissions.Permission{permissions.NewIsAuthenticatedOrReadOnly()}
	revVS.Throttles = []throttling.Throttle{
		throttling.NewAnonRateThrottle("2/min"),
		throttling.NewUserRateThrottle("100/hour"),
	}
	apiRouter.Register("reviews", revVS)

	// Coupons ViewSet (admin only).
	couponVS := cart.NewCouponViewSet()
	couponVS.Queryset = svc.coupons
	couponVS.Authentication = writeAuth
	couponVS.Permissions = []permissions.Permission{permissions.NewIsAdminUser()}
	apiRouter.Register("coupons", couponVS)

	// Orders ViewSet (authenticated, scoped to the requesting customer).
	orderVS := orders.NewOrderViewSet()
	orderVS.Queryset = svc.orders
	orderVS.Authentication = writeAuth
	orderVS.Permissions = []permissions.Permission{permissions.NewIsAuthenticated()}
	orderVS.Parsers = []parsers.Parser{parsers.NewJSONParser(), parsers.NewFormParser()}
	apiRouter.Register("orders", &customerOrderViewSet{OrderViewSet: orderVS, svc: svc})

	// Addresses ViewSet (authenticated, scoped to the requesting customer).
	addrVS := accounts.NewAddressViewSet()
	addrVS.Queryset = svc.addresses
	addrVS.Authentication = writeAuth
	addrVS.Permissions = []permissions.Permission{permissions.NewIsAuthenticated()}
	addrVS.Parsers = []parsers.Parser{parsers.NewJSONParser(), parsers.NewFormParser()}
	apiRouter.Register("addresses", &customerAddressViewSet{AddressViewSet: addrVS, svc: svc})

	// Custom viewset action (admin only): POST /api/v1/products/{id}/feature
	apiRouter.Action("products", "feature", api.ActionConfig{
		Methods: []string{http.MethodPost},
		Detail:  true,
	}, svc.handleFeatureProduct)

	apiRouter.RegisterRoutes(router)

	// Custom REST endpoints for storefront, FilterSet search, cart, coupons,
	// atomic checkout, order cancellation, reviews, and customer account.
	router.Get("/api/v1/catalog/search", svc.handleCatalogSearch)
	router.Get("/api/v1/catalog/stats", svc.handleCatalogStats)
	router.Get("/api/v1/products/{id}/detail", svc.handleProductDetail)
	router.Get("/api/v1/catalog/versioned", svc.handleVersionedCatalog)

	router.Get("/api/v1/cart", svc.handleGetCart)
	router.Post("/api/v1/cart/items", svc.handleAddCartItem)
	router.Patch("/api/v1/cart/items/{id}", svc.handleUpdateCartItem)
	router.Delete("/api/v1/cart/items/{id}", svc.handleDeleteCartItem)
	router.Post("/api/v1/cart/apply-coupon", svc.handleApplyCoupon)
	router.Delete("/api/v1/cart/coupon", svc.handleRemoveCoupon)
	router.Post("/api/v1/coupons/validate", svc.handleValidateCoupon)

	router.Post("/api/v1/orders/checkout", svc.handleCheckout)
	router.Post("/api/v1/orders/{id}/cancel", svc.handleCancelOrder)
	router.Get("/api/v1/orders/summary", svc.handleOrdersSummary)

	router.Post("/api/v1/reviews/submit", svc.handleSubmitReview)
	router.Get("/api/v1/account/overview", svc.handleAccountOverview)
	router.Post("/api/v1/account/addresses", svc.handleCreateAddress)
	router.Delete("/api/v1/account/addresses/{id}", svc.handleDeleteAddress)

	router.Post("/api/v1/auth/jwt", svc.handleIssueJWT)

	// Framework OpenAPI generator (replaces hand-rolled document).
	router.Get("/api/openapi.json", svc.frameworkOpenAPIHandler(apiRouter))

	return nil
}

type identityAdminAuthenticator struct {
	idSys *identity.IdentitySystem
}

func (a *identityAdminAuthenticator) AuthenticateAdmin(ctx context.Context, username, password string) (string, error) {
	u, err := a.idSys.UserRepo.GetByUsername(ctx, username)
	if err != nil || u == nil {
		u, err = a.idSys.UserRepo.GetByEmail(ctx, username)
		if err != nil || u == nil {
			return "", rest.ErrInvalidLogin
		}
	}
	if !u.IsActive || u.IsLocked || (!u.IsStaff && !u.IsSuperuser) {
		return "", rest.ErrInvalidLogin
	}
	if !identity.CheckPassword(password, u.Password) {
		return "", rest.ErrInvalidLogin
	}
	return u.Username, nil
}

// sessionTokenAuthentication accepts the session key as either a Bearer or a
// Token credential so the same login response works for the storefront and the
// generated ViewSets. Parsing, token lookup and account-state validation are
// delegated to the framework TokenAuthentication; Bearer credentials are
// rewritten to the framework's Token scheme before delegating.
type sessionTokenAuthentication struct {
	token *authentication.TokenAuthentication
}

func newSessionTokenAuthentication(lookup func(string) (interface{}, error)) *sessionTokenAuthentication {
	return &sessionTokenAuthentication{token: authentication.NewTokenAuthentication(lookup)}
}

func (a *sessionTokenAuthentication) Authenticate(r *http.Request) (*authentication.AuthResult, error) {
	parts := strings.SplitN(strings.TrimSpace(r.Header.Get("Authorization")), " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		cred := strings.TrimSpace(parts[1])
		// A JWT has exactly three non-empty dot-separated segments. Pass those
		// through so JWTAuthentication can validate them; session keys never
		// have this shape.
		if isJWTShape(cred) {
			return nil, nil
		}
		clone := r.Clone(r.Context())
		clone.Header.Set("Authorization", "Token "+cred)
		return a.token.Authenticate(clone)
	}
	return a.token.Authenticate(r)
}

func isJWTShape(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
	}
	return true
}

func (a *sessionTokenAuthentication) AuthenticateHeader(r *http.Request) string {
	return a.token.AuthenticateHeader(r)
}

type idempotencyEntry struct {
	status int
	body   []byte
}

type service struct {
	cfg         *config.Config
	db          *db.DB
	idSys       *identity.IdentitySystem
	idemMu      sync.Mutex
	idempotency map[string]idempotencyEntry
	opRunner    *operation.Runner
	auditSink   *audit.SQLSink
	jwtSecret   []byte

	customerProfiles *orm.Manager[accounts.CustomerProfile]
	addresses        *orm.Manager[accounts.Address]
	categories       *orm.Manager[catalog.Category]
	tags             *orm.Manager[catalog.Tag]
	productTags      *orm.Manager[catalog.ProductTag]
	products         *orm.Manager[catalog.Product]
	productVariants  *orm.Manager[catalog.ProductVariant]
	productReviews   *orm.Manager[catalog.ProductReview]
	coupons          *orm.Manager[cart.Coupon]
	carts            *orm.Manager[cart.Cart]
	cartItems        *orm.Manager[cart.CartItem]
	orders           *orm.Manager[orders.Order]
	orderItems       *orm.Manager[orders.OrderItem]
	payments         *orm.Manager[orders.Payment]
	inventoryLogs    *orm.Manager[inventory.InventoryLog]
}

func newService(cfg *config.Config, database *db.DB, idSys *identity.IdentitySystem) (*service, error) {
	customerProfiles, err := orm.NewManagerWithDB[accounts.CustomerProfile]("customer_profiles", database)
	if err != nil {
		return nil, err
	}
	addresses, err := orm.NewManagerWithDB[accounts.Address]("addresses", database)
	if err != nil {
		return nil, err
	}
	categories, err := orm.NewManagerWithDB[catalog.Category]("categories", database)
	if err != nil {
		return nil, err
	}
	tags, err := orm.NewManagerWithDB[catalog.Tag]("tags", database)
	if err != nil {
		return nil, err
	}
	productTags, err := orm.NewManagerWithDB[catalog.ProductTag]("product_tags", database)
	if err != nil {
		return nil, err
	}
	products, err := orm.NewManagerWithDB[catalog.Product]("products", database)
	if err != nil {
		return nil, err
	}
	productVariants, err := orm.NewManagerWithDB[catalog.ProductVariant]("product_variants", database)
	if err != nil {
		return nil, err
	}
	productReviews, err := orm.NewManagerWithDB[catalog.ProductReview]("product_reviews", database)
	if err != nil {
		return nil, err
	}
	coupons, err := orm.NewManagerWithDB[cart.Coupon]("coupons", database)
	if err != nil {
		return nil, err
	}
	carts, err := orm.NewManagerWithDB[cart.Cart]("carts", database)
	if err != nil {
		return nil, err
	}
	cartItems, err := orm.NewManagerWithDB[cart.CartItem]("cart_items", database)
	if err != nil {
		return nil, err
	}
	ordersMgr, err := orm.NewManagerWithDB[orders.Order]("orders", database)
	if err != nil {
		return nil, err
	}
	orderItems, err := orm.NewManagerWithDB[orders.OrderItem]("order_items", database)
	if err != nil {
		return nil, err
	}
	payments, err := orm.NewManagerWithDB[orders.Payment]("payments", database)
	if err != nil {
		return nil, err
	}
	inventoryLogs, err := orm.NewManagerWithDB[inventory.InventoryLog]("inventory_logs", database)
	if err != nil {
		return nil, err
	}
	return &service{
		cfg:              cfg,
		db:               database,
		idSys:            idSys,
		idempotency:      make(map[string]idempotencyEntry),
		customerProfiles: customerProfiles,
		addresses:        addresses,
		categories:       categories,
		tags:             tags,
		productTags:      productTags,
		products:         products,
		productVariants:  productVariants,
		productReviews:   productReviews,
		coupons:          coupons,
		carts:            carts,
		cartItems:        cartItems,
		orders:           ordersMgr,
		orderItems:       orderItems,
		payments:         payments,
		inventoryLogs:    inventoryLogs,
	}, nil
}

func (s *service) resolveUserFromToken(ctx context.Context, token string) (*identitymodels.User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("empty token")
	}
	sess, err := s.idSys.SessionRepo.GetByKey(ctx, token)
	if err != nil || sess == nil {
		return nil, fmt.Errorf("invalid session")
	}
	if sess.ExpiresAt != nil && !sess.ExpiresAt.IsZero() && sess.ExpiresAt.Before(time.Now().UTC()) {
		return nil, fmt.Errorf("session expired")
	}
	u, err := s.idSys.UserRepo.GetByID(ctx, sess.UserID)
	if err != nil || u == nil || !u.IsActive || u.IsLocked {
		return nil, fmt.Errorf("user inactive")
	}
	return u, nil
}

func (s *service) currentUser(r *http.Request) *identitymodels.User {
	auth := r.Header.Get("Authorization")
	if auth != "" {
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) == 2 && (strings.EqualFold(parts[0], "Bearer") || strings.EqualFold(parts[0], "Token")) {
			if u, err := s.resolveUserFromToken(r.Context(), parts[1]); err == nil {
				return u
			}
		}
	}
	// The storefront authenticates with bearer tokens.
	return nil
}

// currentCustomerProfile resolves the customer profile that owns the rows the
// request may read or write. It returns false when the request is anonymous or
// the user has no customer profile (for example staff and managers), so callers
// never invent a profile just to satisfy an ownership check.
func (s *service) currentCustomerProfile(r *http.Request) (*accounts.CustomerProfile, bool) {
	u := s.currentUser(r)
	if u == nil {
		return nil, false
	}
	qs, err := s.customerProfiles.Filter(accounts.CustomerProfileFieldsInstance.UserId.Eq(u.ID))
	if err != nil {
		return nil, false
	}
	prof, err := qs.Get(r.Context())
	if err != nil || prof == nil {
		return nil, false
	}
	return prof, true
}

// ownerScopedManager narrows a manager to the rows owned by one customer.
// QuerySet covers list pagination and Get covers retrieve, update and destroy,
// so every route of a scoped viewset only sees the requesting user's records.
type ownerScopedManager[T any] struct {
	*orm.Manager[T]
	field   orm.Field[int64]
	ownerID int64
}

func (m ownerScopedManager[T]) QuerySet() orm.QuerySet[T] {
	return m.Manager.QuerySet().Filter(m.field.Eq(m.ownerID))
}

func (m ownerScopedManager[T]) Get(ctx context.Context, id int64) (*T, error) {
	return m.QuerySet().Filter(orm.F("id").Eq(id)).Get(ctx)
}

var errUnsupportedMediaType = errors.New("unsupported media type")
var errInvalidJSONBody = errors.New("invalid json body")

// withOwnerField rewrites the request body so its owner column always names the
// requesting customer rather than a client-supplied value.
func (s *service) withOwnerField(r *http.Request, field string, ownerID int64) (*http.Request, error) {
	if r.Body == nil {
		return r, nil
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))

	mediaType := ""
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mediaType, _, err = mime.ParseMediaType(ct)
		if err != nil {
			return nil, fmt.Errorf("invalid content type: %w", err)
		}
	}

	var encoded []byte
	switch mediaType {
	case "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid form body: %w", err)
		}
		values.Set(field, strconv.FormatInt(ownerID, 10))
		encoded = []byte(values.Encode())
	case "multipart/form-data":
		return nil, errUnsupportedMediaType
	case "application/json", "":
		var data map[string]interface{}
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("%w: %v", errInvalidJSONBody, err)
		}
		if data == nil {
			return nil, fmt.Errorf("%w: expected an object", errInvalidJSONBody)
		}
		data[field] = ownerID
		encoded, err = json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
	default:
		// Default to JSON parsing for backwards-compatible behavior.
		var data map[string]interface{}
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("%w: %v", errInvalidJSONBody, err)
		}
		if data == nil {
			return nil, fmt.Errorf("%w: expected an object", errInvalidJSONBody)
		}
		data[field] = ownerID
		encoded, err = json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
	}

	clone := r.Clone(r.Context())
	clone.Body = io.NopCloser(bytes.NewReader(encoded))
	clone.ContentLength = int64(len(encoded))
	clone.Header = r.Header.Clone()
	clone.Header.Set("Content-Length", strconv.Itoa(len(encoded)))
	return clone, nil
}

// scopeWriteBody rejects authenticated users without a customer profile (staff
// cannot create or update customer-owned rows) and forces the owner column to
// the caller's profile id. It writes the error response itself and reports
// whether the caller may continue.
func (s *service) scopeWriteBody(w http.ResponseWriter, r *http.Request, ownerID int64, field string) (*http.Request, bool) {
	if ownerID == 0 {
		writeErr(w, http.StatusForbidden, "a customer profile is required for this operation")
		return nil, false
	}
	scoped, err := s.withOwnerField(r, field, ownerID)
	if err != nil {
		if errors.Is(err, errUnsupportedMediaType) {
			writeErr(w, http.StatusUnsupportedMediaType, "unsupported media type")
			return nil, false
		}
		if errors.Is(err, errInvalidJSONBody) {
			_ = server.SendError(w, http.StatusBadRequest, "Invalid JSON")
			return nil, false
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	return scoped, true
}

// scopedBase copies a viewset configuration onto a fresh request viewset with
// a different Queryset. BaseViewSet carries a mutex, so it must not be copied
// by assignment.
func scopedBase(base *api.BaseViewSet, queryset interface{}) *api.BaseViewSet {
	return &api.BaseViewSet{
		Serializer:                 base.Serializer,
		Queryset:                   queryset,
		Model:                      base.Model,
		Filterable:                 base.Filterable,
		ExcludeResponseFields:      base.ExcludeResponseFields,
		ReadOnlyRequestFields:      base.ReadOnlyRequestFields,
		OperationOnlyFields:        base.OperationOnlyFields,
		RejectUnknownRequestFields: base.RejectUnknownRequestFields,
		ReadOnly:                   base.ReadOnly,
		Authentication:             base.Authentication,
		Permissions:                base.Permissions,
		Throttles:                  base.Throttles,
		Parsers:                    base.Parsers,
		Renderers:                  base.Renderers,
		Versioning:                 base.Versioning,
		PerPage:                    base.PerPage,
		ErrorWriter:                base.ErrorWriter,
	}
}

type customerAddressViewSet struct {
	*accounts.AddressViewSet
	svc *service
}

func (v *customerAddressViewSet) ownerView(r *http.Request) (*api.BaseViewSet, int64) {
	var ownerID int64
	if prof, ok := v.svc.currentCustomerProfile(r); ok {
		ownerID = prof.Id
	}
	base := scopedBase(v.AddressViewSet.BaseViewSet, ownerScopedManager[accounts.Address]{
		Manager: v.svc.addresses,
		field:   accounts.AddressFieldsInstance.CustomerId,
		ownerID: ownerID,
	})
	return base, ownerID
}

func (v *customerAddressViewSet) List(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.List(w, r)
}

func (v *customerAddressViewSet) Create(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.Create(w, r)
}

func (v *customerAddressViewSet) Retrieve(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.Retrieve(w, r)
}

func (v *customerAddressViewSet) Update(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.Update(w, r)
}

func (v *customerAddressViewSet) PartialUpdate(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.PartialUpdate(w, r)
}

func (v *customerAddressViewSet) Destroy(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.Destroy(w, r)
}

type customerOrderViewSet struct {
	*orders.OrderViewSet
	svc *service
}

func (v *customerOrderViewSet) ownerView(r *http.Request) (*api.BaseViewSet, int64) {
	var ownerID int64
	if prof, ok := v.svc.currentCustomerProfile(r); ok {
		ownerID = prof.Id
	}
	base := scopedBase(v.OrderViewSet.BaseViewSet, ownerScopedManager[orders.Order]{
		Manager: v.svc.orders,
		field:   orders.OrderFieldsInstance.CustomerId,
		ownerID: ownerID,
	})
	return base, ownerID
}

func (v *customerOrderViewSet) List(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.List(w, r)
}

func (v *customerOrderViewSet) Create(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.Create(w, r)
}

func (v *customerOrderViewSet) Retrieve(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.Retrieve(w, r)
}

func (v *customerOrderViewSet) Update(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.Update(w, r)
}

func (v *customerOrderViewSet) PartialUpdate(w http.ResponseWriter, r *http.Request) {
	base, ownerID := v.ownerView(r)
	r, ok := v.svc.scopeWriteBody(w, r, ownerID, "customer_id")
	if !ok {
		return
	}
	base.PartialUpdate(w, r)
}

func (v *customerOrderViewSet) Destroy(w http.ResponseWriter, r *http.Request) {
	base, _ := v.ownerView(r)
	base.Destroy(w, r)
}

func (s *service) ensureCustomerProfile(ctx context.Context, u *identitymodels.User) (*accounts.CustomerProfile, error) {
	qs, err := s.customerProfiles.Filter(accounts.CustomerProfileFieldsInstance.UserId.Eq(u.ID))
	if err != nil {
		return nil, err
	}
	if p, err := qs.Get(ctx); err == nil && p != nil {
		return p, nil
	}
	fullName := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if fullName == "" {
		fullName = u.Username
	}
	p := &accounts.CustomerProfile{
		CustomerProfileGenerated: accounts.CustomerProfileGenerated{
			UserId:          u.ID,
			FullName:        fullName,
			LoyaltyTier:     "standard",
			DefaultCurrency: "USD",
		},
	}
	if err := s.customerProfiles.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *service) handleCatalogSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fs, err := filter.NewFilterSet[catalog.Product]()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields["product"] = []string{"category_id", "price", "is_featured", "is_active", "name", "stock_quantity"}
	sec.AllowedLookups["name"] = []string{"icontains", "contains", "exact"}
	sec.AllowedLookups["price"] = []string{"gte", "lte", "gt", "lt"}
	sec.AllowedLookups["category_id"] = []string{"exact", "in"}
	sec.AllowedLookups["is_featured"] = []string{"exact"}
	sec.AllowedLookups["is_active"] = []string{"exact"}
	sec.AllowedLookups["stock_quantity"] = []string{"gt", "gte"}

	baseQS, err := s.products.Filter(catalog.ProductFieldsInstance.IsActive.Eq(true))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Strip non-FilterSet query params (q, in_stock, sort, tag_id) before ApplyQueryParams
	// so DefaultSecurityConfig's strict allowlist only validates FilterSet parameters.
	fsReq := r.Clone(ctx)
	fq := fsReq.URL.Query()
	for _, k := range []string{"q", "in_stock", "sort", "tag_id"} {
		fq.Del(k)
	}
	fsReq.URL.RawQuery = fq.Encode()

	fs.WithQueryset(baseQS).WithSecurity(sec)
	qs, err := fs.ApplyQueryParams(ctx, fsReq)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		qs = qs.Filter(orm.Or(
			catalog.ProductFieldsInstance.Name.IContains(q),
			catalog.ProductFieldsInstance.ShortDescription.IContains(q),
			catalog.ProductFieldsInstance.Sku.IContains(q),
		))
	}
	if r.URL.Query().Get("in_stock") == "true" {
		qs = qs.Filter(catalog.ProductFieldsInstance.StockQuantity.Gt(0))
	}

	switch r.URL.Query().Get("sort") {
	case "price_asc":
		qs = qs.OrderBy(catalog.ProductFieldsInstance.Price.Asc())
	case "price_desc":
		qs = qs.OrderBy(catalog.ProductFieldsInstance.Price.Desc())
	case "rating":
		qs = qs.OrderBy(catalog.ProductFieldsInstance.RatingAverage.Desc())
	default:
		qs = qs.OrderBy(catalog.ProductFieldsInstance.IsFeatured.Desc(), catalog.ProductFieldsInstance.Id.Asc())
	}

	items, err := qs.All(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Optional tag_id filter via ProductTag join table.
	if tagIDStr := r.URL.Query().Get("tag_id"); tagIDStr != "" {
		tagID, _ := strconv.ParseInt(tagIDStr, 10, 64)
		if tagID > 0 {
			ptQS, _ := s.productTags.Filter(catalog.ProductTagFieldsInstance.TagId.Eq(tagID))
			links, _ := ptQS.All(ctx)
			allowed := make(map[int64]bool, len(links))
			for _, l := range links {
				allowed[l.ProductId] = true
			}
			filtered := make([]*catalog.Product, 0, len(items))
			for _, p := range items {
				if allowed[p.Id] {
					filtered = append(filtered, p)
				}
			}
			items = filtered
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"count":   len(items),
		"results": items,
	})
}

func (s *service) handleCatalogStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	activeQS, err := s.products.Filter(catalog.ProductFieldsInstance.IsActive.Eq(true))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	agg, err := orm.AggregateValues(ctx, activeQS,
		orm.Count("id"),
		orm.Min("price"),
		orm.Max("price"),
		orm.Sum("stock_quantity"),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	prods, _ := activeQS.All(ctx)
	var priceSum float64
	for _, p := range prods {
		priceSum += p.Price
	}
	var avgPrice float64
	if len(prods) > 0 {
		avgPrice = round2(priceSum / float64(len(prods)))
	}
	catsCount, _ := s.categories.QuerySet().Count(ctx)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"active_products": agg["count"],
		"average_price":   avgPrice,
		"min_price":       agg["min"],
		"max_price":       agg["max"],
		"total_units":     agg["sum"],
		"categories":      catsCount,
	})
}

func (s *service) handleProductDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid product id")
		return
	}
	pQS, err := s.products.Filter(catalog.ProductFieldsInstance.Id.Eq(id))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p, err := pQS.Get(ctx)
	if err != nil || p == nil {
		writeErr(w, http.StatusNotFound, "product not found")
		return
	}
	var cat *catalog.Category
	if cQS, err := s.categories.Filter(catalog.CategoryFieldsInstance.Id.Eq(p.CategoryId)); err == nil {
		cat, _ = cQS.Get(ctx)
	}
	vQS, _ := s.productVariants.Filter(catalog.ProductVariantFieldsInstance.ProductId.Eq(p.Id))
	variants, _ := vQS.OrderBy(catalog.ProductVariantFieldsInstance.IsDefault.Desc(), catalog.ProductVariantFieldsInstance.Id.Asc()).All(ctx)

	rQS, _ := s.productReviews.Filter(orm.And(
		catalog.ProductReviewFieldsInstance.ProductId.Eq(p.Id),
		catalog.ProductReviewFieldsInstance.Status.Eq("approved"),
	))
	reviews, _ := rQS.OrderBy(catalog.ProductReviewFieldsInstance.CreatedAt.Desc()).All(ctx)

	ptQS, _ := s.productTags.Filter(catalog.ProductTagFieldsInstance.ProductId.Eq(p.Id))
	ptLinks, _ := ptQS.All(ctx)
	var tags []*catalog.Tag
	if len(ptLinks) > 0 {
		tagIDs := make([]int64, 0, len(ptLinks))
		for _, l := range ptLinks {
			tagIDs = append(tagIDs, l.TagId)
		}
		if tQS, err := s.tags.Filter(catalog.TagFieldsInstance.Id.In(tagIDs...)); err == nil {
			tags, _ = tQS.All(ctx)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"product":  p,
		"category": cat,
		"variants": variants,
		"tags":     tags,
		"reviews":  reviews,
	})
}

func (s *service) getOrCreateActiveCart(ctx context.Context, r *http.Request) (*cart.Cart, error) {
	u := s.currentUser(r)
	if u != nil {
		prof, err := s.ensureCustomerProfile(ctx, u)
		if err != nil {
			return nil, err
		}
		qs, err := s.carts.Filter(orm.And(
			cart.CartFieldsInstance.CustomerId.Eq(prof.Id),
			cart.CartFieldsInstance.Status.Eq("active"),
		))
		if err == nil {
			if c, err := qs.Get(ctx); err == nil && c != nil {
				return c, nil
			}
		}
		c := &cart.Cart{
			CartGenerated: cart.CartGenerated{
				CustomerId: prof.Id,
				Status:     "active",
			},
		}
		if err := s.carts.Create(ctx, c); err != nil {
			return nil, err
		}
		return c, nil
	}

	sessionTok := strings.TrimSpace(r.Header.Get("X-Cart-Session"))
	if sessionTok == "" {
		sessionTok = "guest-default"
	}
	qs, err := s.carts.Filter(orm.And(
		cart.CartFieldsInstance.SessionToken.Eq(sessionTok),
		cart.CartFieldsInstance.Status.Eq("active"),
	))
	if err == nil {
		if c, err := qs.Get(ctx); err == nil && c != nil {
			return c, nil
		}
	}
	c := &cart.Cart{
		CartGenerated: cart.CartGenerated{
			SessionToken: sessionTok,
			Status:       "active",
		},
	}
	if err := s.carts.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) recalculateCart(ctx context.Context, c *cart.Cart) (*cart.Cart, []*cart.CartItem, error) {
	itemsQS, err := s.cartItems.Filter(cart.CartItemFieldsInstance.CartId.Eq(c.Id))
	if err != nil {
		return nil, nil, err
	}
	items, err := itemsQS.OrderBy(cart.CartItemFieldsInstance.Id.Asc()).All(ctx)
	if err != nil {
		return nil, nil, err
	}

	var subtotal float64
	for _, it := range items {
		subtotal += it.LineTotal
	}

	var discount float64
	shipping := 12.00
	if subtotal == 0 || subtotal >= 150.00 {
		shipping = 0
	}

	if c.CouponId > 0 {
		if cQS, err := s.coupons.Filter(cart.CouponFieldsInstance.Id.Eq(c.CouponId)); err == nil {
			if coup, err := cQS.Get(ctx); err == nil && coup != nil && isCouponValid(coup, subtotal) == nil {
				switch coup.DiscountType {
				case "percentage":
					discount = subtotal * (coup.DiscountValue / 100.0)
					if coup.MaxDiscountAmount > 0 && discount > coup.MaxDiscountAmount {
						discount = coup.MaxDiscountAmount
					}
				case "fixed":
					discount = coup.DiscountValue
					if discount > subtotal {
						discount = subtotal
					}
				case "free_shipping":
					shipping = 0
				}
			}
		}
	}

	taxable := subtotal - discount
	if taxable < 0 {
		taxable = 0
	}
	tax := round2(taxable * 0.08)
	total := round2(taxable + tax + shipping)

	_ = s.carts.UpdateFields(ctx, c.Id, orm.UpdateMap{
		"subtotal":        round2(subtotal),
		"discount_amount": round2(discount),
		"tax_amount":      tax,
		"shipping_amount": round2(shipping),
		"total":           total,
	})
	c.Subtotal = round2(subtotal)
	c.DiscountAmount = round2(discount)
	c.TaxAmount = tax
	c.ShippingAmount = round2(shipping)
	c.Total = total
	return c, items, nil
}

func (s *service) handleGetCart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) buildCartPayload(ctx context.Context, c *cart.Cart, items []*cart.CartItem) map[string]interface{} {
	type enrichedItem struct {
		*cart.CartItem
		ProductName string `json:"product_name"`
		VariantName string `json:"variant_name,omitempty"`
		ImageURL    string `json:"image_url,omitempty"`
		SKU         string `json:"sku"`
	}
	out := make([]enrichedItem, 0, len(items))
	for _, it := range items {
		ei := enrichedItem{CartItem: it}
		if pQS, err := s.products.Filter(catalog.ProductFieldsInstance.Id.Eq(it.ProductId)); err == nil {
			if p, err := pQS.Get(ctx); err == nil && p != nil {
				ei.ProductName = p.Name
				ei.ImageURL = p.ImageUrl
				ei.SKU = p.Sku
			}
		}
		if it.VariantId > 0 {
			if vQS, err := s.productVariants.Filter(catalog.ProductVariantFieldsInstance.Id.Eq(it.VariantId)); err == nil {
				if v, err := vQS.Get(ctx); err == nil && v != nil {
					ei.VariantName = v.Name
					ei.SKU = v.Sku
				}
			}
		}
		out = append(out, ei)
	}
	var couponCode string
	if c.CouponId > 0 {
		if cQS, err := s.coupons.Filter(cart.CouponFieldsInstance.Id.Eq(c.CouponId)); err == nil {
			if coup, err := cQS.Get(ctx); err == nil && coup != nil {
				couponCode = coup.Code
			}
		}
	}
	return map[string]interface{}{
		"cart":        c,
		"coupon_code": couponCode,
		"items":       out,
	}
}

func (s *service) handleAddCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		ProductID int64 `json:"product_id"`
		VariantID int64 `json:"variant_id"`
		Quantity  int32 `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}

	pQS, err := s.products.Filter(catalog.ProductFieldsInstance.Id.Eq(req.ProductID))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	prod, err := pQS.Get(ctx)
	if err != nil || prod == nil || !prod.IsActive {
		writeErr(w, http.StatusNotFound, "product not found")
		return
	}

	unitPrice := prod.Price
	availStock := prod.StockQuantity
	if req.VariantID > 0 {
		vQS, err := s.productVariants.Filter(orm.And(
			catalog.ProductVariantFieldsInstance.Id.Eq(req.VariantID),
			catalog.ProductVariantFieldsInstance.ProductId.Eq(prod.Id),
		))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		variant, err := vQS.Get(ctx)
		if err != nil || variant == nil || !variant.IsActive {
			writeErr(w, http.StatusNotFound, "variant not found")
			return
		}
		if variant.PriceOverride > 0 {
			unitPrice = variant.PriceOverride
		}
		availStock = variant.StockQuantity
	}

	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	existingQS, err := s.cartItems.Filter(orm.And(
		cart.CartItemFieldsInstance.CartId.Eq(c.Id),
		cart.CartItemFieldsInstance.ProductId.Eq(req.ProductID),
		cart.CartItemFieldsInstance.VariantId.Eq(req.VariantID),
	))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing, err := existingQS.Get(ctx); err == nil && existing != nil {
		newQty := existing.Quantity + req.Quantity
		if newQty > availStock {
			writeErr(w, http.StatusConflict, fmt.Sprintf("only %d units in stock", availStock))
			return
		}
		existing.Quantity = newQty
		existing.UnitPrice = unitPrice
		if err := s.cartItems.Update(ctx, existing); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		if req.Quantity > availStock {
			writeErr(w, http.StatusConflict, fmt.Sprintf("only %d units in stock", availStock))
			return
		}
		ci := &cart.CartItem{
			CartItemGenerated: cart.CartItemGenerated{
				CartId:    c.Id,
				ProductId: req.ProductID,
				VariantId: req.VariantID,
				Quantity:  req.Quantity,
				UnitPrice: unitPrice,
			},
		}
		if err := s.cartItems.Create(ctx, ci); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) handleUpdateCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid item id")
		return
	}
	var req struct {
		Quantity int32 `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	itQS, err := s.cartItems.Filter(orm.And(
		cart.CartItemFieldsInstance.Id.Eq(id),
		cart.CartItemFieldsInstance.CartId.Eq(c.Id),
	))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	it, err := itQS.Get(ctx)
	if err != nil || it == nil {
		writeErr(w, http.StatusNotFound, "cart item not found")
		return
	}
	if req.Quantity <= 0 {
		_ = s.cartItems.Delete(ctx, it)
	} else {
		it.Quantity = req.Quantity
		if err := s.cartItems.Update(ctx, it); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) handleDeleteCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid item id")
		return
	}
	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	itQS, _ := s.cartItems.Filter(orm.And(
		cart.CartItemFieldsInstance.Id.Eq(id),
		cart.CartItemFieldsInstance.CartId.Eq(c.Id),
	))
	if it, err := itQS.Get(ctx); err == nil && it != nil {
		_ = s.cartItems.Delete(ctx, it)
	}
	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) handleApplyCoupon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c, _, err = s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coupQS, _ := s.coupons.Filter(cart.CouponFieldsInstance.Code.Eq(code))
	coup, err := coupQS.Get(ctx)
	if err != nil || coup == nil {
		writeErr(w, http.StatusNotFound, "coupon code not found")
		return
	}
	if err := isCouponValid(coup, c.Subtotal); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.carts.UpdateFields(ctx, c.Id, orm.UpdateMap{"coupon_id": coup.Id})
	c.CouponId = coup.Id
	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) handleRemoveCoupon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.getOrCreateActiveCart(ctx, r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.carts.UpdateFields(ctx, c.Id, orm.UpdateMap{"coupon_id": nil})
	c.CouponId = 0
	c, items, err := s.recalculateCart(ctx, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildCartPayload(ctx, c, items))
}

func (s *service) handleValidateCoupon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		Code     string  `json:"code"`
		Subtotal float64 `json:"subtotal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	coupQS, _ := s.coupons.Filter(cart.CouponFieldsInstance.Code.Eq(code))
	coup, err := coupQS.Get(ctx)
	if err != nil || coup == nil {
		writeErr(w, http.StatusNotFound, "coupon not found")
		return
	}
	if err := isCouponValid(coup, req.Subtotal); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"valid":  true,
		"coupon": coup,
	})
}

var errInsufficientStock = errors.New("insufficient stock")

func (s *service) handleCheckout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "please sign in to checkout")
		return
	}

	if idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); idemKey != "" {
		cacheKey := fmt.Sprintf("%d:%s", u.ID, idemKey)
		s.idemMu.Lock()
		entry, ok := s.idempotency[cacheKey]
		s.idemMu.Unlock()
		if ok {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Idempotent-Replay", "true")
			w.WriteHeader(entry.status)
			_, _ = w.Write(entry.body)
			return
		}
	}

	var req checkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	s.ensureOperationRunner()
	res, err := operation.Run(operation.WithActor(ctx, checkoutActor(u)), s.opRunner, s.checkoutOperation(), checkoutInput{
		UserID:      u.ID,
		Username:    u.Username,
		Email:       u.Email,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		Req:         req,
		Idempotency: strings.TrimSpace(r.Header.Get("Idempotency-Key")),
	})
	if err != nil {
		if errors.Is(err, errInsufficientStock) || strings.Contains(err.Error(), "insufficient stock") {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, operation.ErrDenied) {
			writeErr(w, http.StatusUnauthorized, "please sign in to checkout")
			return
		}
		// preserve previous behaviour for empty cart / validation
		msg := err.Error()
		if strings.Contains(msg, "cart is empty") {
			writeErr(w, http.StatusBadRequest, "cart is empty")
			return
		}
		writeErr(w, http.StatusBadRequest, msg)
		return
	}

	dashboard.RefreshWithDB(ctx, s.db)

	respBytes, _ := json.Marshal(map[string]interface{}{
		"order": res.Order,
		"items": res.Items,
	})
	if idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); idemKey != "" {
		cacheKey := fmt.Sprintf("%d:%s", u.ID, idemKey)
		s.idemMu.Lock()
		s.idempotency[cacheKey] = idempotencyEntry{status: http.StatusCreated, body: respBytes}
		s.idemMu.Unlock()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(respBytes)
}

func (s *service) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid order id")
		return
	}
	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	oQS, _ := s.orders.Filter(orders.OrderFieldsInstance.Id.Eq(id))
	ord, err := oQS.Get(ctx)
	if err != nil || ord == nil {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}
	if ord.CustomerId != prof.Id && !u.IsStaff && !u.IsSuperuser {
		writeErr(w, http.StatusForbidden, "cannot cancel another customer's order")
		return
	}
	if ord.Status == "shipped" || ord.Status == "delivered" || ord.Status == "cancelled" {
		writeErr(w, http.StatusConflict, fmt.Sprintf("order in status %q cannot be cancelled", ord.Status))
		return
	}

	err = s.db.WithTx(ctx, func(tx *db.Tx) error {
		itemMgr := s.orderItems.WithTx(tx)
		prodMgr := s.products.WithTx(tx)
		varMgr := s.productVariants.WithTx(tx)
		invMgr := s.inventoryLogs.WithTx(tx)
		orderMgr := s.orders.WithTx(tx)

		oiQS, _ := itemMgr.Filter(orders.OrderItemFieldsInstance.OrderId.Eq(ord.Id))
		items, _ := oiQS.All(ctx)
		for _, oi := range items {
			if oi.VariantId > 0 {
				if vQS, err := varMgr.Filter(catalog.ProductVariantFieldsInstance.Id.Eq(oi.VariantId)); err == nil {
					if v, err := vQS.Get(ctx); err == nil && v != nil {
						_ = varMgr.UpdateFields(ctx, v.Id, orm.UpdateMap{"stock_quantity": v.StockQuantity + oi.Quantity})
					}
				}
			}
			if pQS, err := prodMgr.Filter(catalog.ProductFieldsInstance.Id.Eq(oi.ProductId)); err == nil {
				if p, err := pQS.Get(ctx); err == nil && p != nil {
					before := p.StockQuantity
					_ = prodMgr.UpdateFields(ctx, p.Id, orm.UpdateMap{"stock_quantity": before + oi.Quantity})
					_ = invMgr.Create(ctx, &inventory.InventoryLog{
						InventoryLogGenerated: inventory.InventoryLogGenerated{
							ProductId:      p.Id,
							VariantId:      oi.VariantId,
							ChangeType:     "return",
							Delta:          oi.Quantity,
							QuantityBefore: before,
							ReferenceType:  "order",
							ReferenceId:    ord.Id,
							ActorUserId:    u.ID,
							Note:           "Order cancelled stock return",
						},
					})
				}
			}
		}
		return orderMgr.UpdateFields(ctx, ord.Id, orm.UpdateMap{
			"status":       "cancelled",
			"cancelled_at": time.Now().UTC(),
		})
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	dashboard.RefreshWithDB(ctx, s.db)
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "cancelled", "order_id": ord.Id})
}

func (s *service) handleOrdersSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	qs := s.orders.Exclude(orders.OrderFieldsInstance.Status.Eq("cancelled"))
	agg, err := orm.AggregateValues(ctx, qs, orm.Count("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, _ := qs.All(ctx)
	var revenue float64
	for _, o := range list {
		revenue += o.Total
	}
	var avg float64
	if len(list) > 0 {
		avg = round2(revenue / float64(len(list)))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_orders":        agg["count"],
		"gross_revenue":       round2(revenue),
		"average_order_value": avg,
	})
}

func (s *service) handleSubmitReview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "please sign in to write a review")
		return
	}
	var req struct {
		ProductID int64  `json:"product_id"`
		Rating    int32  `json:"rating"`
		Title     string `json:"title"`
		Body      string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Check if customer has purchased this product.
	var verified bool
	var matchedOrderID int64
	if oQS, err := s.orders.Filter(orders.OrderFieldsInstance.CustomerId.Eq(prof.Id)); err == nil {
		custOrders, _ := oQS.All(ctx)
		for _, o := range custOrders {
			if o.Status == "cancelled" {
				continue
			}
			if oiQS, err := s.orderItems.Filter(orm.And(
				orders.OrderItemFieldsInstance.OrderId.Eq(o.Id),
				orders.OrderItemFieldsInstance.ProductId.Eq(req.ProductID),
			)); err == nil {
				if exists, _ := oiQS.Exists(ctx); exists {
					verified = true
					matchedOrderID = o.Id
					break
				}
			}
		}
	}

	rev := &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:          req.ProductID,
			CustomerId:         prof.Id,
			OrderId:            matchedOrderID,
			Rating:             req.Rating,
			Title:              req.Title,
			Body:               req.Body,
			IsVerifiedPurchase: verified,
			Status:             "approved",
		},
	}
	if err := s.productReviews.Create(catalog.WithDB(ctx, s.db), rev); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rev)
}

func (s *service) handleAccountOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	addrQS, _ := s.addresses.Filter(accounts.AddressFieldsInstance.CustomerId.Eq(prof.Id))
	addrs, _ := addrQS.All(ctx)

	ordQS, _ := s.orders.Filter(orders.OrderFieldsInstance.CustomerId.Eq(prof.Id))
	ordList, _ := ordQS.OrderBy(orders.OrderFieldsInstance.CreatedAt.Desc()).All(ctx)

	type orderWithItems struct {
		*orders.Order
		Items []*orders.OrderItem `json:"items"`
	}
	enrichedOrders := make([]orderWithItems, 0, len(ordList))
	for _, o := range ordList {
		oiQS, _ := s.orderItems.Filter(orders.OrderItemFieldsInstance.OrderId.Eq(o.Id))
		items, _ := oiQS.All(ctx)
		enrichedOrders = append(enrichedOrders, orderWithItems{Order: o, Items: items})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user": map[string]interface{}{
			"id":           u.ID,
			"username":     u.Username,
			"email":        u.Email,
			"first_name":   u.FirstName,
			"last_name":    u.LastName,
			"is_staff":     u.IsStaff,
			"is_superuser": u.IsSuperuser,
		},
		"profile":   prof,
		"addresses": addrs,
		"orders":    enrichedOrders,
	})
}

func (s *service) handleCreateAddress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		Label         string `json:"label"`
		RecipientName string `json:"recipient_name"`
		Phone         string `json:"phone"`
		Line1         string `json:"line1"`
		City          string `json:"city"`
		State         string `json:"state"`
		PostalCode    string `json:"postal_code"`
		CountryCode   string `json:"country_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	addr := &accounts.Address{
		AddressGenerated: accounts.AddressGenerated{
			CustomerId:    prof.Id,
			Label:         req.Label,
			RecipientName: req.RecipientName,
			Phone:         req.Phone,
			Line1:         req.Line1,
			City:          req.City,
			State:         req.State,
			PostalCode:    req.PostalCode,
			CountryCode:   req.CountryCode,
		},
	}
	if err := s.addresses.Create(ctx, addr); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, addr)
}

func (s *service) handleDeleteAddress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid address id")
		return
	}
	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	qs, _ := s.addresses.Filter(orm.And(
		accounts.AddressFieldsInstance.Id.Eq(id),
		accounts.AddressFieldsInstance.CustomerId.Eq(prof.Id),
	))
	addr, err := qs.Get(ctx)
	if err != nil || addr == nil {
		writeErr(w, http.StatusNotFound, "address not found")
		return
	}
	if err := s.addresses.Delete(ctx, addr); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *service) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]string{
			"title":   "Gosaz E-Commerce Example API",
			"version": "1.0.0",
		},
		"paths": map[string]interface{}{
			"/api/auth/login":              map[string]string{"post": "Authenticate with username/email and password"},
			"/api/auth/register":           map[string]string{"post": "Register a new customer account"},
			"/api/v1/catalog/search":       map[string]string{"get": "FilterSet-powered catalog search"},
			"/api/v1/catalog/stats":        map[string]string{"get": "ORM AggregateValues catalog stats"},
			"/api/v1/products/{id}/detail": map[string]string{"get": "Product detail with variants, tags, and reviews"},
			"/api/v1/cart":                 map[string]string{"get": "Get active cart with totals"},
			"/api/v1/cart/items":           map[string]string{"post": "Add product/variant to cart"},
			"/api/v1/cart/apply-coupon":    map[string]string{"post": "Validate and apply coupon code"},
			"/api/v1/orders/checkout":      map[string]string{"post": "Atomic transactional checkout with Idempotency-Key"},
			"/api/v1/orders/{id}/cancel":   map[string]string{"post": "Cancel order and restore inventory"},
			"/api/v1/account/overview":     map[string]string{"get": "Customer profile, addresses, and order history"},
		},
	})
}

func isCouponValid(c *cart.Coupon, subtotal float64) error {
	now := time.Now().UTC()
	if !c.IsActive {
		return fmt.Errorf("coupon %s is inactive", c.Code)
	}
	if now.Before(c.ValidFrom) || now.After(c.ValidUntil) {
		return fmt.Errorf("coupon %s is expired or not yet active", c.Code)
	}
	if c.UsageLimit > 0 && c.UsageCount >= c.UsageLimit {
		return fmt.Errorf("coupon %s has reached its usage limit", c.Code)
	}
	if subtotal < c.MinOrderAmount {
		return fmt.Errorf("coupon %s requires a minimum order of $%.2f", c.Code, c.MinOrderAmount)
	}
	return nil
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

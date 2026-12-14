package commerce

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/ecommerce-example/app/cart"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/inventory"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/docs"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/api/versioning"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	identitymodels "github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/orm"
)

const (
	checkoutPermission = "orders.checkout"
	featurePermission  = "catalog.feature_product"
)

// userActor adapts an identity user to the operation.Actor contract.
type userActor struct {
	id    string
	kind  string
	perms map[string]bool
}

func (a userActor) ID() string   { return a.id }
func (a userActor) Kind() string { return a.kind }
func (a userActor) HasPermission(_ context.Context, permission string) (bool, error) {
	if a.perms == nil {
		return false, nil
	}
	return a.perms[permission], nil
}

func checkoutActor(u *identitymodels.User) operation.Actor {
	return userActor{
		id:   strconv.FormatInt(u.ID, 10),
		kind: "user",
		perms: map[string]bool{
			checkoutPermission: u != nil && u.IsActive && !u.IsLocked,
		},
	}
}

func adminActor(u *identitymodels.User) operation.Actor {
	isAdmin := u != nil && u.IsActive && !u.IsLocked && (u.IsStaff || u.IsSuperuser)
	return userActor{
		id:   strconv.FormatInt(u.ID, 10),
		kind: "user",
		perms: map[string]bool{
			featurePermission: isAdmin,
		},
	}
}

type checkoutInput struct {
	UserID      int64
	Username    string
	Email       string
	FirstName   string
	LastName    string
	Req         checkoutRequest
	Idempotency string
}

type checkoutRequest struct {
	RecipientName string `json:"recipient_name"`
	Line1         string `json:"line1"`
	City          string `json:"city"`
	State         string `json:"state"`
	PostalCode    string `json:"postal_code"`
	CountryCode   string `json:"country_code"`
	CardLast4     string `json:"card_last4"`
	CouponCode    string `json:"coupon_code"`
	Items         []struct {
		ProductID int64 `json:"product_id"`
		VariantID int64 `json:"variant_id"`
		Quantity  int32 `json:"quantity"`
	} `json:"items"`
}

type checkoutResult struct {
	Order *orders.Order       `json:"order"`
	Items []*orders.OrderItem `json:"items"`
}

func (s *service) ensureOperationRunner() {
	if s.opRunner != nil {
		return
	}
	s.auditSink = audit.NewSQLSink(s.db)
	s.opRunner = operation.NewRunner(s.db, s.auditSink)
}

func (s *service) checkoutOperation() operation.Operation[checkoutInput, checkoutResult] {
	return operation.Operation[checkoutInput, checkoutResult]{
		Name:       "orders.checkout",
		Permission: checkoutPermission,
		Audit: operation.AuditDetails{
			Model:  "orders.Order",
			Source: "api",
		},
		Run: func(ctx context.Context, tx operation.Transaction, _ operation.Actor, in checkoutInput) (checkoutResult, []operation.Effect, error) {
			res, err := s.executeCheckoutTx(ctx, tx, in)
			return res, nil, err
		},
	}
}

// executeCheckoutTx contains the checkout business logic. It runs inside the
// operation transaction so order creation, stock decrement and cart clearing
// commit or roll back together.
func (s *service) executeCheckoutTx(ctx context.Context, tx operation.Transaction, in checkoutInput) (checkoutResult, error) {
	// tx is a *db.Tx (or compatible) from the operation runner; we need *db.Tx
	// for WithTx/BeginSavepoint used by existing helpers. The runner uses db.DB.BeginTx.
	sqlTx, ok := tx.(*db.Tx)
	if !ok {
		return checkoutResult{}, fmt.Errorf("unexpected transaction type %T", tx)
	}

	u := &identitymodels.User{ID: in.UserID, Email: in.Email, Username: in.Username, FirstName: in.FirstName, LastName: in.LastName}
	req := in.Req
	if req.RecipientName == "" {
		req.RecipientName = strings.TrimSpace(u.FirstName + " " + u.LastName)
		if req.RecipientName == "" {
			req.RecipientName = u.Username
		}
	}
	if req.Line1 == "" {
		req.Line1 = "742 Market Street"
	}
	if req.City == "" {
		req.City = "San Francisco"
	}
	if req.PostalCode == "" {
		req.PostalCode = "94103"
	}
	if req.CountryCode == "" {
		req.CountryCode = "US"
	}
	if req.CardLast4 == "" {
		req.CardLast4 = "4242"
	}

	prof, err := s.ensureCustomerProfile(ctx, u)
	if err != nil {
		return checkoutResult{}, err
	}

	var activeCart *cart.Cart
	type lineSpec struct {
		ProductID int64
		VariantID int64
		Quantity  int32
	}
	var lines []lineSpec
	var couponID int64

	if len(req.Items) > 0 {
		for _, it := range req.Items {
			if it.Quantity > 0 {
				lines = append(lines, lineSpec{ProductID: it.ProductID, VariantID: it.VariantID, Quantity: it.Quantity})
			}
		}
	} else {
		// Use active cart owned by this customer profile.
		c, err := s.getOrCreateActiveCartByCustomer(ctx, prof.Id)
		if err != nil {
			return checkoutResult{}, err
		}
		activeCart = c
		couponID = c.CouponId
		cItemsQS, _ := s.cartItems.Filter(cart.CartItemFieldsInstance.CartId.Eq(c.Id))
		cItems, _ := cItemsQS.All(ctx)
		for _, ci := range cItems {
			lines = append(lines, lineSpec{ProductID: ci.ProductId, VariantID: ci.VariantId, Quantity: ci.Quantity})
		}
	}
	if len(lines) == 0 {
		return checkoutResult{}, fmt.Errorf("cart is empty")
	}
	if req.CouponCode != "" {
		cQS, _ := s.coupons.Filter(cart.CouponFieldsInstance.Code.Eq(strings.ToUpper(strings.TrimSpace(req.CouponCode))))
		if coup, err := cQS.Get(ctx); err == nil && coup != nil {
			couponID = coup.Id
		}
	}
	snapBytes, _ := json.Marshal(map[string]string{
		"recipient_name": req.RecipientName,
		"line1":          req.Line1, "city": req.City, "state": req.State,
		"postal_code": req.PostalCode, "country_code": req.CountryCode,
	})

	sp, err := sqlTx.CreateSavepoint("checkout_stock")
	if err != nil {
		return checkoutResult{}, err
	}

	prodMgr := s.products.WithTx(sqlTx)
	varMgr := s.productVariants.WithTx(sqlTx)
	invMgr := s.inventoryLogs.WithTx(sqlTx)
	orderMgr := s.orders.WithTx(sqlTx)
	itemMgr := s.orderItems.WithTx(sqlTx)
	payMgr := s.payments.WithTx(sqlTx)
	coupMgr := s.coupons.WithTx(sqlTx)
	profMgr := s.customerProfiles.WithTx(sqlTx)
	cartMgr := s.carts.WithTx(sqlTx)
	cartItemMgr := s.cartItems.WithTx(sqlTx)

	var subtotal float64
	pendingItems := make([]*orders.OrderItem, 0, len(lines))
	for _, ln := range lines {
		pQS, err := prodMgr.Filter(catalog.ProductFieldsInstance.Id.Eq(ln.ProductID))
		if err != nil {
			return checkoutResult{}, err
		}
		prod, err := pQS.Get(ctx)
		if err != nil || prod == nil {
			return checkoutResult{}, fmt.Errorf("product %d not found", ln.ProductID)
		}
		unitPrice := prod.Price
		sku := prod.Sku
		varName := ""
		if ln.VariantID > 0 {
			vQS, err := varMgr.Filter(catalog.ProductVariantFieldsInstance.Id.Eq(ln.VariantID))
			if err != nil {
				return checkoutResult{}, err
			}
			v, err := vQS.Get(ctx)
			if err != nil || v == nil {
				return checkoutResult{}, fmt.Errorf("variant %d not found", ln.VariantID)
			}
			if v.StockQuantity < ln.Quantity {
				_ = sp.RollbackToSavepoint()
				return checkoutResult{}, fmt.Errorf("%w: %s (%s) has %d left", errInsufficientStock, prod.Name, v.Name, v.StockQuantity)
			}
			if v.PriceOverride > 0 {
				unitPrice = v.PriceOverride
			}
			sku = v.Sku
			varName = v.Name
			if err := varMgr.UpdateFields(ctx, v.Id, orm.UpdateMap{"stock_quantity": v.StockQuantity - ln.Quantity}); err != nil {
				return checkoutResult{}, err
			}
		} else if prod.StockQuantity < ln.Quantity {
			_ = sp.RollbackToSavepoint()
			return checkoutResult{}, fmt.Errorf("%w: %s has %d left", errInsufficientStock, prod.Name, prod.StockQuantity)
		}
		if prod.StockQuantity < ln.Quantity {
			_ = sp.RollbackToSavepoint()
			return checkoutResult{}, fmt.Errorf("%w: %s has %d left", errInsufficientStock, prod.Name, prod.StockQuantity)
		}
		beforeStock := prod.StockQuantity
		if err := prodMgr.UpdateFields(ctx, prod.Id, orm.UpdateMap{"stock_quantity": prod.StockQuantity - ln.Quantity}); err != nil {
			return checkoutResult{}, err
		}
		if err := invMgr.Create(ctx, &inventory.InventoryLog{InventoryLogGenerated: inventory.InventoryLogGenerated{
			ProductId: prod.Id, VariantId: ln.VariantID, ChangeType: "sale", Delta: -ln.Quantity,
			QuantityBefore: beforeStock, ReferenceType: "order", ActorUserId: u.ID, Note: "Order checkout deduction",
		}}); err != nil {
			return checkoutResult{}, err
		}
		lineTotal := round2(float64(ln.Quantity) * unitPrice)
		subtotal += lineTotal
		pendingItems = append(pendingItems, &orders.OrderItem{OrderItemGenerated: orders.OrderItemGenerated{
			ProductId: prod.Id, VariantId: ln.VariantID, ProductName: prod.Name, Sku: sku, VariantName: varName,
			Quantity: ln.Quantity, UnitPrice: unitPrice, LineTotal: lineTotal,
		}})
	}

	var discount float64
	shipping := 12.00
	if subtotal >= 150.00 {
		shipping = 0
	}
	if couponID > 0 {
		if cQS, err := coupMgr.Filter(cart.CouponFieldsInstance.Id.Eq(couponID)); err == nil {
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
				_ = coupMgr.UpdateFields(ctx, coup.Id, orm.UpdateMap{"usage_count": coup.UsageCount + 1})
			}
		}
	}
	taxable := subtotal - discount
	if taxable < 0 {
		taxable = 0
	}
	tax := round2(taxable * 0.08)
	total := round2(taxable + tax + shipping)
	now := time.Now().UTC()
	ord := &orders.Order{OrderGenerated: orders.OrderGenerated{
		OrderNumber: fmt.Sprintf("ORD-%s", randomHex(4)), CustomerId: prof.Id, CouponId: couponID,
		CustomerEmail: u.Email, ShippingSnapshot: snapBytes, Subtotal: round2(subtotal),
		DiscountAmount: round2(discount), TaxAmount: tax, ShippingAmount: round2(shipping), Total: total,
		Status: "paid", PaymentStatus: "succeeded", PaidAt: &now,
	}}
	if err := orderMgr.Create(ctx, ord); err != nil {
		return checkoutResult{}, err
	}
	for _, oi := range pendingItems {
		oi.OrderId = ord.Id
		if err := itemMgr.Create(ctx, oi); err != nil {
			return checkoutResult{}, err
		}
	}
	if err := payMgr.Create(ctx, &orders.Payment{PaymentGenerated: orders.PaymentGenerated{
		OrderId: ord.Id, Provider: "demo_card", TransactionId: fmt.Sprintf("TXN-%s", randomHex(6)),
		Amount: total, Currency: "USD", Status: "succeeded", CardLast4: req.CardLast4, PaidAt: &now,
	}}); err != nil {
		return checkoutResult{}, err
	}
	_ = profMgr.UpdateFields(ctx, prof.Id, orm.UpdateMap{"total_orders": prof.TotalOrders + 1, "total_spent": round2(prof.TotalSpent + total)})
	if activeCart != nil {
		_ = cartMgr.UpdateFields(ctx, activeCart.Id, orm.UpdateMap{"status": "converted"})
		// Clear cart items so a successful checkout empties the cart.
		itemsQS, _ := cartItemMgr.Filter(cart.CartItemFieldsInstance.CartId.Eq(activeCart.Id))
		items, _ := itemsQS.All(ctx)
		for _, it := range items {
			_ = cartItemMgr.Delete(ctx, it)
		}
	}
	if err := sp.ReleaseSavepoint(); err != nil {
		return checkoutResult{}, err
	}
	return checkoutResult{Order: ord, Items: pendingItems}, nil
}

func (s *service) getOrCreateActiveCartByCustomer(ctx context.Context, customerID int64) (*cart.Cart, error) {
	qs, err := s.carts.Filter(orm.And(
		cart.CartFieldsInstance.CustomerId.Eq(customerID),
		cart.CartFieldsInstance.Status.Eq("active"),
	))
	if err == nil {
		if c, err := qs.Get(ctx); err == nil && c != nil {
			return c, nil
		}
	}
	c := &cart.Cart{CartGenerated: cart.CartGenerated{CustomerId: customerID, Status: "active"}}
	if err := s.carts.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) initAPIAuth() {
	if s.jwtSecret != nil {
		s.ensureOperationRunner()
		return
	}
	// security.jwt_secret is read from config. gosaz/config binds env vars
	// automatically as GOSAZ_<KEY_WITH_DOTS_AS_UNDERSCORES> (AutomaticEnv +
	// prefixReplacer), so GOSAZ_SECURITY_JWT_SECRET is picked up without an
	// explicit BindEnv. Missing or shorter than 32 bytes means JWT is disabled.
	secret := ""
	if s.cfg != nil {
		secret = strings.TrimSpace(s.cfg.GetString("security.jwt_secret", ""))
	}
	if len(secret) >= 32 {
		s.jwtSecret = []byte(secret)
	}
	// A missing or too-short secret is treated as unset (fail closed).
	s.ensureOperationRunner()
}

func (s *service) jwtConfigured() bool {
	s.initAPIAuth()
	return len(s.jwtSecret) >= 32
}

func (s *service) jwtAuthentication() authentication.Authentication {
	s.initAPIAuth()
	if len(s.jwtSecret) < 32 {
		return nil
	}
	return authentication.NewJWTAuthentication(s.jwtSecret, func(claims authentication.JWTClaims) (interface{}, error) {
		// Prefer explicit user_id claim.
		if raw, ok := claims["user_id"]; ok {
			switch v := raw.(type) {
			case float64:
				u, err := s.idSys.UserRepo.GetByID(context.Background(), int64(v))
				if err != nil || u == nil {
					return nil, fmt.Errorf("user not found")
				}
				return u, nil
			case string:
				id, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					return nil, err
				}
				u, err := s.idSys.UserRepo.GetByID(context.Background(), id)
				if err != nil || u == nil {
					return nil, fmt.Errorf("user not found")
				}
				return u, nil
			}
		}
		if sub, ok := claims["sub"].(string); ok && sub != "" {
			u, err := s.idSys.UserRepo.GetByUsername(context.Background(), sub)
			if err == nil && u != nil {
				return u, nil
			}
			// try as id
			if id, err := strconv.ParseInt(sub, 10, 64); err == nil {
				u, err := s.idSys.UserRepo.GetByID(context.Background(), id)
				if err == nil && u != nil {
					return u, nil
				}
			}
		}
		return nil, fmt.Errorf("invalid jwt claims")
	})
}

func (s *service) apiKeyAuthentication() *authentication.APIKeyAuthentication {
	return authentication.NewAPIKeyAuthentication(func(key string) (interface{}, error) {
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, nil
		}
		sum := sha256.Sum256([]byte(key))
		keyHash := hex.EncodeToString(sum[:])
		var userID int64
		row := s.db.DB.QueryRowContext(context.Background(), s.db.RebindPlaceholders("SELECT user_id FROM api_keys WHERE key_hash = $1"), keyHash)
		if err := row.Scan(&userID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			return nil, err
		}
		u, err := s.idSys.UserRepo.GetByID(context.Background(), userID)
		if err != nil || u == nil {
			return nil, nil
		}
		return u, nil
	})
}

func (s *service) handleIssueJWT(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !s.jwtConfigured() {
		writeErr(w, http.StatusServiceUnavailable, "jwt authentication is not configured")
		return
	}
	// Reuse identity login semantics: accept username or email.
	u, err := s.idSys.UserRepo.GetByUsername(r.Context(), req.Username)
	if err != nil || u == nil {
		u, err = s.idSys.UserRepo.GetByEmail(r.Context(), req.Username)
	}
	if err != nil || u == nil || !u.IsActive || u.IsLocked || !identity.CheckPassword(req.Password, u.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	jwtAuth := s.jwtAuthentication().(*authentication.JWTAuthentication)
	token, err := jwtAuth.SignToken(authentication.JWTClaims{
		"user_id":  u.ID,
		"username": u.Username,
		"sub":      strconv.FormatInt(u.ID, 10),
		"exp":      time.Now().Add(2 * time.Hour).Unix(),
		"iat":      time.Now().Unix(),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"token": token,
		"user":  map[string]interface{}{"id": u.ID, "username": u.Username},
	})
}

func (s *service) handleVersionedCatalog(w http.ResponseWriter, r *http.Request) {
	// Support all three framework versioning schemes as documented.
	// Query/header take precedence when explicitly provided; URL path provides the
	// version embedded in /api/v1/... when no explicit selector is sent.
	schemes := versioning.VersioningList{
		versioning.NewQueryParameterVersioning(),
		versioning.NewHeaderVersioning(),
		versioning.NewURLPathVersioning(),
	}
	version, err := schemes.DetermineVersion(r)
	if err != nil {
		apierrors.WriteError(w, r, apierrors.NewProblem(apierrors.ErrorTypeNotFound, apierrors.CodeNotFound, http.StatusNotFound, "Invalid version", "Invalid API version"))
		return
	}
	// Handler reads the resolved version (and returns it).
	resolved := version
	_ = api.RequestVersion(r) // framework helper (set by viewsets); custom endpoint reads resolved directly
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"api_version": resolved,
		"status":      "ok",
	})
}

func (s *service) handleFeatureProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid product id")
		return
	}
	s.ensureOperationRunner()
	_, err = operation.Run(operation.WithActor(ctx, adminActor(u)), s.opRunner, operation.Operation[struct{}, map[string]interface{}]{
		Name:       "catalog.feature_product",
		Permission: featurePermission,
		Audit:      operation.AuditDetails{Model: "catalog.Product", ObjectID: strconv.FormatInt(id, 10), Source: "api"},
		Run: func(ctx context.Context, tx operation.Transaction, _ operation.Actor, _ struct{}) (map[string]interface{}, []operation.Effect, error) {
			sqlTx, ok := tx.(*db.Tx)
			if !ok {
				return nil, nil, fmt.Errorf("unexpected transaction type %T", tx)
			}
			mgr := s.products.WithTx(sqlTx)
			qs, err := mgr.Filter(catalog.ProductFieldsInstance.Id.Eq(id))
			if err != nil {
				return nil, nil, err
			}
			p, err := qs.Get(ctx)
			if err != nil || p == nil {
				return nil, nil, fmt.Errorf("product not found")
			}
			if err := mgr.UpdateFields(ctx, p.Id, orm.UpdateMap{"is_featured": true}); err != nil {
				return nil, nil, err
			}
			return map[string]interface{}{"id": id, "is_featured": true}, nil, nil
		},
	}, struct{}{})
	if err != nil {
		if errors.Is(err, operation.ErrDenied) {
			writeErr(w, http.StatusForbidden, "admin access required")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"id": id, "is_featured": true})
}

func (s *service) frameworkOpenAPIHandler(apiRouter *api.Router) http.HandlerFunc {
	routes := api.DocsRoutes(apiRouter.Routes())
	for i := range routes {
		switch routes[i].Resource {
		case "products":
			routes[i].Fields = []docs.Field{
				{Name: "id", Type: "integer"},
				{Name: "name", Type: "string", Required: true},
				{Name: "price", Type: "number"},
			}
		case "addresses":
			routes[i].Fields = []docs.Field{
				{Name: "id", Type: "integer"},
				{Name: "label", Type: "string"},
				{Name: "line1", Type: "string"},
			}
		case "orders":
			routes[i].Fields = []docs.Field{
				{Name: "id", Type: "integer"},
				{Name: "order_number", Type: "string"},
				{Name: "status", Type: "string"},
			}
		}
	}
	generator := docs.NewOpenAPIGenerator("Gosaz E-Commerce Example API", "1.0.0").WithRoutes(routes)
	generator.Description = "Catalog and orders"
	return generator.Handler()
}

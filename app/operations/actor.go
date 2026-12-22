package operations

import (
	"context"
	"fmt"
	"strconv"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/operation"
)

func sqlTx(tx operation.Transaction) (*db.Tx, error) {
	t, ok := tx.(*db.Tx)
	if !ok || t == nil {
		return nil, fmt.Errorf("expected *db.Tx, got %T", tx)
	}
	return t, nil
}

// Permission constants enforced by operation.Runner.
const (
	PermCheckout             = "commerce.checkout"
	PermOrderCancel          = "commerce.order.cancel"
	PermPaymentCapture       = "commerce.payment.capture"
	PermInventoryAdjust      = "commerce.inventory.adjust"
	PermInventoryTransfer    = "commerce.inventory.transfer"
	PermFulfillmentShip      = "commerce.fulfillment.ship"
	PermFulfillmentDeliver   = "commerce.fulfillment.deliver"
	PermReturnRequest        = "commerce.returns.request"
	PermReturnProcess        = "commerce.returns.process"
	PermRefundIssue          = "commerce.refund.issue"
	PermB2BCompanyApprove    = "commerce.b2b.company.approve"
	PermB2BQuoteSubmit       = "commerce.b2b.quote.submit"
	PermB2BQuoteApprove      = "commerce.b2b.quote.approve"
	PermB2BQuoteConvert      = "commerce.b2b.quote.convert"
	PermGiftCardIssue        = "commerce.giftcards.issue"
	PermGiftCardRedeem       = "commerce.giftcards.redeem"
	PermProcurementCreatePO  = "commerce.procurement.po.create"
	PermProcurementReceivePO = "commerce.procurement.po.receive"
	PermLoyaltyRedeem        = "commerce.loyalty.redeem"
)

// UserActor adapts an authenticated user (customer, staff, or system) to operation.Actor.
type UserActor struct {
	UserID      int64
	Username    string
	IsStaff     bool
	IsSuperuser bool
	System      bool
}

func (a UserActor) ID() string {
	if a.System {
		return "system"
	}
	if a.UserID > 0 {
		return strconv.FormatInt(a.UserID, 10)
	}
	return "guest"
}

func (a UserActor) Kind() string {
	if a.System {
		return "system"
	}
	if a.IsSuperuser || a.IsStaff {
		return "staff"
	}
	if a.UserID > 0 {
		return "customer"
	}
	return "guest"
}

func (a UserActor) HasPermission(_ context.Context, perm string) (bool, error) {
	if perm == "" {
		return false, nil
	}
	if a.System || a.IsSuperuser || a.IsStaff {
		return true, nil
	}
	switch perm {
	case PermCheckout:
		return true, nil
	case PermOrderCancel, PermPaymentCapture, PermReturnRequest,
		PermB2BQuoteSubmit, PermB2BQuoteConvert,
		PermGiftCardRedeem, PermLoyaltyRedeem:
		return a.UserID > 0, nil
	default:
		return false, nil
	}
}

// ActorUserID extracts the numeric user ID from an operation.Actor if present.
func ActorUserID(actor operation.Actor) int64 {
	if ua, ok := actor.(UserActor); ok {
		return ua.UserID
	}
	if ua, ok := actor.(*UserActor); ok && ua != nil {
		return ua.UserID
	}
	id, err := strconv.ParseInt(actor.ID(), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// IsStaffActor reports whether actor has staff/superuser/system privileges.
func IsStaffActor(actor operation.Actor) bool {
	switch actor.Kind() {
	case "staff", "system":
		return true
	default:
		return false
	}
}

// WithAuditTarget returns a copy of op annotated with ObjectID, ObjectRepr, and CorrelationID
// so Gosaz v0.7.0 Admin activity and per-record history endpoints merge the operation audit event.
func WithAuditTarget[In, Out any](ctx context.Context, op operation.Operation[In, Out], objectID int64, objectRepr string) operation.Operation[In, Out] {
	if objectID > 0 {
		op.Audit.ObjectID = strconv.FormatInt(objectID, 10)
	}
	if objectRepr != "" {
		op.Audit.ObjectRepr = objectRepr
	}
	if reqID := apierrors.GetRequestIDFromContext(ctx); reqID != "" {
		op.Audit.CorrelationID = reqID
	}
	return op
}

func formatOrderNumber(seq int64, nowYear int) string {
	return fmt.Sprintf("ORD-%d-%06d", nowYear, seq)
}

func formatRMANumber(seq int64, nowYear int) string {
	return fmt.Sprintf("RMA-%d-%06d", nowYear, seq)
}

func formatQuoteNumber(seq int64, nowYear int) string {
	return fmt.Sprintf("QT-%d-%06d", nowYear, seq)
}

func formatPONumber(seq int64, nowYear int) string {
	return fmt.Sprintf("PO-%d-%06d", nowYear, seq)
}

func formatTransferNumber(seq int64, nowYear int) string {
	return fmt.Sprintf("TRF-%d-%06d", nowYear, seq)
}

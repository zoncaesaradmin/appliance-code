package httpapi

import (
	"appliance-code/services/offering-svc/internal/commerce"
	"context"
	"errors"
	"net/http"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/payments"
)

type PaymentProviderPolicy interface {
	ResolveProviderAccess(context.Context, string, string) (foundation.ProviderAccess, error)
	Check(context.Context, string, string) error
}
type WaterPaymentPolicy interface {
	WaterPaymentContext(context.Context, string, string, string, string, bool) (payments.Payable, error)
}

func (h Handler) customerPayments(w http.ResponseWriter, r *http.Request) {
	actor, ok := customerActor(w, r)
	if !ok {
		return
	}
	if h.Payments == nil {
		servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
		return
	}
	payments.HTTP{Store: h.Payments}.Customer(w, r, foundation.OperatorAccount(r.Context()), actor, strings.TrimPrefix(r.URL.Path, "/api/offering/v1/payments/"))
}

func (h Handler) providerPayments(w http.ResponseWriter, r *http.Request) {
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if h.Payments == nil || h.PaymentPolicy == nil {
		servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
		return
	}
	provider := r.URL.Query().Get("provider_id")
	access, e := h.PaymentPolicy.ResolveProviderAccess(r.Context(), actor, provider)
	if writeOfferingError(w, r, e) {
		return
	}
	if !access.CanFulfill() {
		servicehealth.WriteHTTPProblem(w, r, 403, "Provider collection access required.")
		return
	}
	payments.HTTP{Store: h.Payments}.Provider(w, r, payments.Scope{Account: access.OperatorAccountID, Kind: "provider", Payee: provider}, actor, access.CanManage(), "", strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering/payments/"))
}

func (h Handler) customerWaterPayment(w http.ResponseWriter, r *http.Request) {
	actor, ok := customerActor(w, r)
	if !ok {
		return
	}
	h.openWaterPayment(w, r, actor, true)
}
func (h Handler) providerWaterPayment(w http.ResponseWriter, r *http.Request) {
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	h.openWaterPayment(w, r, actor, false)
}
func (h Handler) openWaterPayment(w http.ResponseWriter, r *http.Request, actor string, customer bool) {
	if h.Payments == nil || h.WaterPayments == nil {
		servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
		return
	}
	if r.Method != http.MethodPost {
		menuMethod(w, r, "POST")
		return
	}
	var in struct {
		Provider string `json:"provider_id"`
		Order    string `json:"order_id,omitempty"`
		Currency string `json:"currency,omitempty"`
	}
	if decodeJSON(w, r, &in, 4096) != nil {
		servicehealth.WriteHTTPProblem(w, r, 400, "Check payment details.")
		return
	}
	ctx := r.Context()
	if !customer {
		access, e := h.PaymentPolicy.ResolveProviderAccess(ctx, actor, in.Provider)
		if writeOfferingError(w, r, e) {
			return
		}
		if !access.CanFulfill() {
			servicehealth.WriteHTTPProblem(w, r, 403, "Collection access required.")
			return
		}
		ctx = foundation.WithOperatorAccount(ctx, access.OperatorAccountID)
	}
	p, e := h.WaterPayments.WaterPaymentContext(ctx, actor, in.Provider, in.Order, in.Currency, customer)
	if writeOfferingError(w, r, e) {
		return
	}
	payments.HTTP{Store: h.Payments}.Open(w, r, p)
}

// Legacy clients recorded external receipts without identifying cash or UPI.
// Preserve that provenance while posting through the shared engine.
func (h Handler) recordLegacyWaterPayment(w http.ResponseWriter, r *http.Request, ctx context.Context, actor string, in commerce.WaterKhataPayment) {
	access, e := h.PaymentPolicy.ResolveProviderAccess(ctx, actor, in.ProviderID)
	if writeOfferingError(w, r, e) {
		return
	}
	if !access.CanManage() {
		servicehealth.WriteHTTPProblem(w, r, 403, "Provider administrator access required.")
		return
	}
	p, e := h.WaterPayments.WaterPaymentContext(ctx, actor, in.ProviderID, in.OrderID, "", false)
	if writeOfferingError(w, r, e) {
		return
	}
	c, e := h.Payments.Open(ctx, p)
	if e == nil {
		_, e = h.Payments.Record(ctx, c, actor, payments.RecordInput{StartInput: payments.StartInput{Key: r.Header.Get("Idempotency-Key"), Amount: in.Amount}, Method: "external", Reference: in.Reference})
	}
	if e != nil {
		switch {
		case errors.Is(e, payments.ErrInvalid):
			servicehealth.WriteHTTPProblem(w, r, 400, "Invalid payment details.")
		case errors.Is(e, payments.ErrConflict):
			servicehealth.WriteHTTPProblem(w, r, 409, "Payment conflicts with existing receipts.")
		default:
			servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

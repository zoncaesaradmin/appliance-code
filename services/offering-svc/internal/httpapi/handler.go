package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/application"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
	"appliance-code/services/offering-svc/internal/payments"
)

var headerIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,256}$`)

type CustomerAccessChecker interface {
	Check(context.Context, string, string, string) error
}

type Handler struct {
	Payments       *payments.Store
	PaymentPolicy  PaymentProviderPolicy
	WaterPayments  WaterPaymentPolicy
	CustomerAccess CustomerAccessChecker
	Catalog        CatalogStore
	Listings       ListingStore
	Menus          MenuStore
	Advertisements AdvertisementStore
	Orders         OrderStore
	Participation  ParticipationStore
	ChannelID      string
	Ready          func(context.Context) error
}

// New preserves the complete generic commerce HTTP contract.
func New(h Handler) (http.Handler, error) { return compose(h, true) }

// NewFoundation needs no order, listing, Geo or customer-admission dependency.
func NewFoundation(h Handler) (http.Handler, error) { return compose(h, false) }

// Components extracts route ownership without changing handler behavior. The
// composition root replaces lifecycle hooks with schema/readiness owner hooks;
// HTTP-only callers may already own initialized stores.
func Components(h Handler, commerceEnabled bool) ([]application.Component, error) {
	if h.Catalog == nil || h.Participation == nil {
		return nil, errors.New("invalid foundation HTTP handler")
	}
	if commerceEnabled && (h.CustomerAccess == nil || h.Listings == nil || h.Orders == nil || !headerIDPattern.MatchString(h.ChannelID)) {
		return nil, errors.New("invalid commerce HTTP handler")
	}
	if !commerceEnabled && (h.Listings != nil || h.Orders != nil || h.Advertisements != nil) {
		return nil, errors.New("commerce stores supplied to foundation-only handler")
	}
	handlers := map[string]http.Handler{}
	register := func(prefix string, fn http.HandlerFunc) { handlers[prefix] = fn }
	register("/health/live", func(w http.ResponseWriter, r *http.Request) {
		status(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	register("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if h.Ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if err := h.Ready(ctx); err != nil {
				status(w, http.StatusServiceUnavailable, map[string]string{"status": "unready"})
				return
			}
		}
		status(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	register("/api/offering/v1/release", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		status(w, http.StatusOK, map[string]string{"service": "offering-svc", "public_api_version": "v1"})
	})

	register("/api/offering/v1/payments/", h.customerPayments)
	register("/api/provider/v1/offering/payments/", h.providerPayments)
	register("/api/provider/v1/offering/operator-offerings", h.providerOperatorOfferings)
	register("/api/provider/v1/offering/order-statistics", h.providerOrderStatistics)
	register("/api/provider/v1/offering/operator-offerings/", h.participationRequest)
	register("/api/provider/v1/offering/offering-access/", h.providerAccess)
	register("/api/operator/v1/offerings", h.operatorOfferings)
	register("/api/operator/v1/overview", h.operatorOverview)
	register("/api/operator/v1/offering-access-requests", h.operatorAccessRequests)
	register("/api/operator/v1/offering-access-requests/", h.operatorAccessDecision)
	if commerceEnabled {
		register("/api/offering/v1/offerings", h.offerings)
		register("/api/offering/v1/menus", h.customerMenus)
		register("/api/offering/v1/cart", h.customerCart)
		register("/api/offering/v1/purchases", h.customerPurchases)
		register("/api/offering/v1/water-khata", h.customerWaterKhata)
		register("/api/offering/v1/water-khata/payment-context", h.customerWaterPayment)
		register("/api/provider/v1/offering/water-khata/payment-context", h.providerWaterPayment)
		register("/api/provider/v1/offering/water-khata", h.providerWaterKhata)
		register("/api/provider/v1/offering/water-khata/overview", h.providerWaterKhataOverview)
		register("/api/provider/v1/offering/menu-items", h.providerMenu)
		register("/api/provider/v1/offering/menu-pricing", h.providerMenuPricing)
		register("/api/provider/v1/offering/menu-zonity-prices", h.providerMenuZonityPrices)
		register("/api/provider/v1/offering/pricing-customers", h.providerPricingCustomers)
		register("/api/provider/v1/offering/menu-products", h.providerMenuProduct)
		register("/api/provider/v1/offering/menu-zonities", h.providerMenuZonities)
		register("/api/provider/v1/offering/zonity-coverage", h.providerMenuCoverage)
		register("/api/provider/v1/offering/work", h.providerWork)
		register("/api/provider/v1/offering/water-schedule", h.providerWaterSchedule)
		register("/api/provider/v1/offering/water-delivery-day", h.providerWaterDeliveryDay)
		register("/api/offering/v1/orders", h.orders)
		register("/api/offering/v1/orders/", h.order)
		register("/api/provider/v1/offering/offerings/", h.providerRoutes)
		register("/api/operator/v1/offering-coverage/", h.operatorCoverage)
		register("/api/offering/v1/advertisements", h.customerAdvertisements)
		register("/api/offering/v1/advertisements/", h.customerAdvertisementImage)
		register("/api/operator/v1/advertisements", h.operatorAdvertisements)
		register("/api/operator/v1/advertisements/", h.operatorAdvertisement)
		register("/api/operator/v1/zonities/", h.operatorZonityAdvertisements)
	}
	components := []application.Component{}
	for _, d := range application.CoreManifest(commerceEnabled) {
		routes := map[string]http.Handler{}
		for _, prefix := range d.RoutePrefixes {
			if handlers[prefix] == nil {
				return nil, errors.New("compiled route missing handler")
			}
			routes[prefix] = handlers[prefix]
			delete(handlers, prefix)
		}
		components = append(components, application.Component{Descriptor: d, Handlers: routes, Initialize: func(context.Context) error { return nil }, Ready: func(context.Context) error { return nil }})
	}
	if len(handlers) != 0 {
		return nil, errors.New("handler route missing compiled descriptor")
	}
	return components, nil
}

func compose(h Handler, commerceEnabled bool) (http.Handler, error) {
	components, err := Components(h, commerceEnabled)
	if err != nil {
		return nil, err
	}
	runtime, err := application.New(nil, components)
	if err != nil {
		return nil, err
	}
	return Scoped(runtime), nil
}

// Scoped supplies trusted ForwardAuth account context to all compiled routes.
func Scoped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := foundation.WithOperatorAccount(r.Context(), strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID")))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func userID(r *http.Request) (string, error) {
	id := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-User-ID"))
	if !headerIDPattern.MatchString(id) {
		return "", errors.New("authenticated user header is missing")
	}
	return id, nil
}

func isOperator(r *http.Request) bool {
	for _, scope := range strings.Split(r.Header.Get("X-Appliance-Scopes"), ",") {
		if strings.TrimSpace(scope) == "providers.manage" {
			return true
		}
	}
	return false
}

func operatorAudience(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "operator")
}

func writeOfferingError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	code := http.StatusServiceUnavailable
	message := "offering unavailable"
	problemCode := "service_unavailable"
	switch {
	case errors.Is(err, foundation.ErrInvalid):
		code, message = http.StatusBadRequest, "invalid offering input"
		problemCode = "validation_error"
	case errors.Is(err, foundation.ErrForbidden):
		code, message = http.StatusForbidden, "offering access forbidden"
		problemCode = "forbidden"
	case errors.Is(err, foundation.ErrUnavailable):
		code, message = http.StatusServiceUnavailable, "offering unavailable"
	case errors.Is(err, foundation.ErrConflict):
		code, message = http.StatusConflict, "conflicting resource version"
		problemCode = "version_conflict"
	case errors.Is(err, foundation.ErrCatalogDisabled):
		code, message = http.StatusConflict, "offering catalog entry is disabled"
		problemCode = "catalog_disabled"
	case errors.Is(err, foundation.ErrNotFound):
		code, message = http.StatusNotFound, "offering not found"
		problemCode = "not_found"

	}
	servicehealth.WriteProblem(w, r, code, problemCode, http.StatusText(code), message)
	return true
}

func interactionHeader(r *http.Request, name, fallback string) string {
	value := strings.TrimSpace(r.Header.Get(name))
	if value == "" || !headerIDPattern.MatchString(value) {
		return fallback
	}
	return value
}
func newCorrelation() string { return time.Now().UTC().Format("20060102T150405.000000000Z") }
func decodeJSON(w http.ResponseWriter, r *http.Request, out any, limit int64) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return errors.New("unsupported JSON media type")
	}
	if r.Body == nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "JSON body is required")
		return errors.New("missing body")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "invalid JSON")
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "invalid JSON")
		return errors.New("trailing JSON")
	}
	return nil
}
func status(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func pageQuery(w http.ResponseWriter, r *http.Request) (foundation.PageQuery, bool) {
	values := r.URL.Query()
	q := foundation.PageQuery{Cursor: values.Get("cursor"), Status: values.Get("status")}
	if values.Has("limit") {
		value, err := strconv.Atoi(values.Get("limit"))
		if err != nil || value < 1 || value > 100 {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return q, false
		}
		q.Limit = value
	}
	if values.Has("enabled") {
		value, err := strconv.ParseBool(values.Get("enabled"))
		if err != nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return q, false
		}
		q.Enabled = &value
	}
	return q, true
}

// admitCustomerZone uses only the decoded target and the identity stamped by
// ForwardAuth. Caller-supplied zone/admission headers are never consulted.
func (h Handler) admitCustomerZone(w http.ResponseWriter, r *http.Request, zoneID string) bool {
	user, ok := customerActor(w, r)
	if !ok {
		return false
	}
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	if !headerIDPattern.MatchString(account) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "customer account scope required")
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := h.CustomerAccess.Check(ctx, user, account, zoneID)
	switch {
	case err == nil:
		return true
	case errors.Is(err, identityclient.ErrInvalid):
		servicehealth.WriteHTTPProblem(w, r, 400, "invalid geo zone")
	case errors.Is(err, identityclient.ErrForbidden):
		servicehealth.WriteHTTPProblem(w, r, 403, "customer zone access denied")
	default:
		servicehealth.WriteHTTPProblem(w, r, 503, "membership verification unavailable")
	}
	return false
}

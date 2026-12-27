package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
)

type MenuStore interface {
	WaterSchedule(context.Context, string, string, string, string) (commerce.WaterSchedule, error)
	SaveWaterSchedule(context.Context, string, string, string, commerce.WaterSchedule) (commerce.WaterSchedule, error)
	WaterDeliveryDay(context.Context, string, string, string, string) (commerce.WaterDeliveryDay, error)
	ChangeWaterDayWindow(context.Context, string, string, string, string, commerce.WaterDayWindowChange) error
	MenuZonities(context.Context, string, string, string, int) (commerce.ZonityPage, error)
	PricingZonities(context.Context, string, string, string, int) (commerce.ZonityPage, error)
	NearbyMenuZonities(context.Context, string, string, int, []string) (commerce.ZonityPage, error)
	ProviderMenuCoverage(context.Context, string, string) (commerce.MenuCoverageSettings, error)
	SetProviderMenuCoverage(context.Context, string, commerce.MenuCoverageChange) error
	CustomerMenus(context.Context, string, string, string, string, string, string) (commerce.MenuPage, error)
	MenuPricing(context.Context, string, commerce.MenuPricingKey) (commerce.MenuPricing, error)
	ListZonityPrices(context.Context, string, string, string, string) (commerce.ZonityPricePage, error)
	PricingCustomers(context.Context, string, string, string) ([]commerce.PricingCustomer, error)
	SetMenuPricing(context.Context, string, commerce.MenuPricingKey, *int64) error
	ProviderMenu(context.Context, string, string, string, string) ([]commerce.MenuItem, string, error)
	SaveMenuItem(context.Context, string, commerce.MenuUpdate) (commerce.MenuItem, error)
	SaveMenuProduct(context.Context, string, commerce.MenuProductUpdate) ([]commerce.MenuItem, error)
	DeleteMenuProduct(context.Context, string, commerce.MenuProductDelete) error
	Cart(context.Context, string, string) (commerce.CartView, error)
	ChangeCart(context.Context, string, commerce.CartChange) error
	CheckoutReplay(context.Context, string, string, commerce.PurchaseInput) (commerce.PurchaseReceipt, error)
	Checkout(context.Context, string, string, string, string, commerce.PurchaseInput) (commerce.PurchaseReceipt, error)
	Activity(context.Context, string, string, bool) (commerce.WorkPage, error)
	CancelChangedWaterOrder(context.Context, string, string) error
	SaveFeedback(context.Context, string, commerce.FeedbackInput) error
	Work(context.Context, string, string, commerce.WorkQuery) (commerce.WorkPage, error)
	SetWorkStatus(context.Context, string, string, string, string, string) error
	ConfirmWaterDelivery(context.Context, string, string, string, []commerce.DeliveredLine, *int64, *int64) error
	CustomerWaterKhata(context.Context, string, string) (commerce.WaterKhata, error)
	ProviderWaterKhata(context.Context, string, string, string, string) (commerce.WaterKhata, error)
	ProviderWaterKhataOverview(context.Context, string, string, string, string, int) (commerce.WaterKhataOverview, error)
	RecordWaterKhataPayment(context.Context, string, string, commerce.WaterKhataPayment) error
	RecordWaterCanReturn(context.Context, string, string, commerce.WaterCanReturn) error
}

func (h Handler) menuEnabled(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	if h.Menus == nil {
		servicehealth.WriteHTTPProblem(w, r, 404, "offering menu is unavailable")
		return false
	}
	return true
}
func menuMethod(w http.ResponseWriter, r *http.Request, allowed string) {
	w.Header().Set("Allow", allowed)
	servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
}

func (h Handler) providerMenuCoverage(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		result, err := h.Menus.ProviderMenuCoverage(r.Context(), actor, r.URL.Query().Get("provider_id"))
		if !writeOfferingError(w, r, err) {
			status(w, http.StatusOK, result)
		}
	case http.MethodPut:
		var change commerce.MenuCoverageChange
		if decodeJSON(w, r, &change, 4<<10) != nil {
			return
		}
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, change.ProviderID)
		if writeOfferingError(w, r, err) {
			return
		}
		if !writeOfferingError(w, r, h.Menus.SetProviderMenuCoverage(foundation.WithOperatorAccount(r.Context(), account), actor, change)) {
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		menuMethod(w, r, "GET, PUT")
	}
}

func (h Handler) customerMenus(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	q := r.URL.Query()
	zone := q.Get("geo_zone_id")
	actor, ok := customerActor(w, r)
	if !ok || !h.admitCustomerZone(w, r, zone) {
		return
	}
	page, err := h.Menus.CustomerMenus(r.Context(), actor, zone, q.Get("offering_slug"), q.Get("provider_id"), q.Get("cursor"), q.Get("item_cursor"))
	if !writeOfferingError(w, r, err) {
		status(w, 200, page)
	}
}

func (h Handler) providerPricingCustomers(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	query := r.URL.Query()
	provider := query.Get("provider_id")
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	customers, err := h.Menus.PricingCustomers(foundation.WithOperatorAccount(r.Context(), account), actor, provider, query.Get("order_ref"))
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, struct {
			Customers []commerce.PricingCustomer `json:"customers"`
		}{Customers: customers})
	}
}

func (h Handler) providerMenuZonityPrices(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	query := r.URL.Query()
	provider := query.Get("provider_id")
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	page, err := h.Menus.ListZonityPrices(foundation.WithOperatorAccount(r.Context(), account), actor, provider, query.Get("item_id"), query.Get("cursor"))
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, page)
	}
}

func (h Handler) providerMenuPricing(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	key := commerce.MenuPricingKey{ProviderID: q.Get("provider_id"), ItemID: q.Get("item_id"), ZoneID: q.Get("geo_zone_id"), OrderID: q.Get("order_id")}
	var amount *int64
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		var input struct {
			commerce.MenuPricingKey
			Amount json.RawMessage `json:"amount_minor"`
		}
		if decodeJSON(w, r, &input, 4<<10) != nil {
			return
		}
		if err := json.Unmarshal(input.Amount, &amount); err != nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
		key = input.MenuPricingKey
	default:
		menuMethod(w, r, "GET, PUT")
		return
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, key.ProviderID)
	if writeOfferingError(w, r, err) {
		return
	}
	ctx := foundation.WithOperatorAccount(r.Context(), account)
	if r.Method == http.MethodPut {
		if !writeOfferingError(w, r, h.Menus.SetMenuPricing(ctx, actor, key, amount)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	price, err := h.Menus.MenuPricing(ctx, actor, key)
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, price)
	}
}

func (h Handler) customerCart(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := customerActor(w, r)
	if !ok {
		return
	}
	zone := r.URL.Query().Get("geo_zone_id")
	switch r.Method {
	case http.MethodGet:
		if !h.admitCustomerZone(w, r, zone) {
			return
		}
	case http.MethodPut:
		var in commerce.CartChange
		if decodeJSON(w, r, &in, 4096) != nil {
			return
		}
		zone = in.Zone
		if !h.admitCustomerZone(w, r, zone) {
			return
		}
		if writeOfferingError(w, r, h.Menus.ChangeCart(r.Context(), actor, in)) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		menuMethod(w, r, "GET, PUT")
		return
	}
	out, err := h.Menus.Cart(r.Context(), actor, zone)
	if !writeOfferingError(w, r, err) {
		status(w, 200, out)
	}
}

func (h Handler) customerPurchases(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := customerActor(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		query := r.URL.Query()
		list, err := h.Menus.Activity(r.Context(), actor, query.Get("cursor"), query.Get("delivery_updates") == "true")
		if !writeOfferingError(w, r, err) {
			status(w, 200, list)
		}
	case http.MethodPatch:
		var in commerce.FeedbackInput
		if decodeJSON(w, r, &in, 4096) != nil {
			return
		}
		err := h.Menus.SaveFeedback(r.Context(), actor, in)
		if errors.Is(err, commerce.ErrFeedbackAlreadySubmitted) {
			servicehealth.WriteProblem(w, r, http.StatusConflict, "feedback_already_submitted", http.StatusText(http.StatusConflict), "Feedback has already been submitted for this order.")
			return
		}
		if !writeOfferingError(w, r, err) {
			w.WriteHeader(http.StatusNoContent)
		}
	case http.MethodPost:
		var in commerce.PurchaseInput
		if decodeJSON(w, r, &in, 4096) != nil {
			return
		}
		key := r.Header.Get("Idempotency-Key")
		receipt, err := h.Menus.CheckoutReplay(r.Context(), actor, key, in)
		if !errors.Is(err, foundation.ErrNotFound) {
			if !writeOfferingError(w, r, err) {
				status(w, 201, receipt)
			}
			return
		}
		if !h.admitCustomerZone(w, r, in.Zone) {
			return
		}
		out, err := h.Menus.Checkout(r.Context(), actor, key, interactionHeader(r, "X-Appliance-Channel-Id", h.ChannelID), interactionHeader(r, "X-Appliance-Correlation-Id", newCorrelation()), in)
		if !writeOfferingError(w, r, err) {
			status(w, 201, out)
		}
	default:
		menuMethod(w, r, "GET, POST, PATCH")
	}
}

func (h Handler) providerMenu(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		provider := q.Get("provider_id")
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
		if writeOfferingError(w, r, err) {
			return
		}
		items, next, err := h.Menus.ProviderMenu(foundation.WithOperatorAccount(r.Context(), account), actor, provider, q.Get("offering_slug"), q.Get("cursor"))
		if !writeOfferingError(w, r, err) {
			status(w, 200, map[string]any{"items": items, "next_cursor": next})
		}
	case http.MethodPost:
		var in commerce.MenuUpdate
		if decodeJSON(w, r, &in, 32<<10) != nil {
			return
		}
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, in.ProviderID)
		if writeOfferingError(w, r, err) {
			return
		}
		out, err := h.Menus.SaveMenuItem(foundation.WithOperatorAccount(r.Context(), account), actor, in)
		if !writeOfferingError(w, r, err) {
			status(w, 200, out)
		}
	default:
		menuMethod(w, r, "GET, POST")
	}
}

func (h Handler) providerMenuProduct(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		menuMethod(w, r, "POST, DELETE")
		return
	}
	if r.Method == http.MethodDelete {
		var in commerce.MenuProductDelete
		if decodeJSON(w, r, &in, 4096) != nil {
			return
		}
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, in.ProviderID)
		if writeOfferingError(w, r, err) {
			return
		}
		if !writeOfferingError(w, r, h.Menus.DeleteMenuProduct(foundation.WithOperatorAccount(r.Context(), account), actor, in)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	var in commerce.MenuProductUpdate
	if decodeJSON(w, r, &in, 1<<20) != nil {
		return
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, in.ProviderID)
	if writeOfferingError(w, r, err) {
		return
	}
	items, err := h.Menus.SaveMenuProduct(foundation.WithOperatorAccount(r.Context(), account), actor, in)
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, map[string]any{"items": items})
	}
}

func (h Handler) providerWork(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		provider := q.Get("provider_id")
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
		if writeOfferingError(w, r, err) {
			return
		}
		filters := commerce.WorkQuery{Cursor: q.Get("cursor"), Slug: q.Get("offering_slug"), Status: q.Get("status")}
		if zone, start, end := q.Get("run_zone"), q.Get("run_start"), q.Get("run_end"); zone != "" || start != "" || end != "" {
			from, startErr := time.Parse(time.RFC3339, start)
			to, endErr := time.Parse(time.RFC3339, end)
			if zone == "" || startErr != nil || endErr != nil {
				writeOfferingError(w, r, foundation.ErrInvalid)
				return
			}
			filters.Run = &commerce.WaterRunFilter{Zone: zone, WaterWindow: commerce.WaterWindow{Start: from, End: to}}
		}
		out, err := h.Menus.Work(foundation.WithOperatorAccount(r.Context(), account), actor, provider, filters)
		if !writeOfferingError(w, r, err) {
			status(w, 200, out)
		}
	case http.MethodPatch:
		var in struct {
			Provider  string                   `json:"provider_id"`
			ID        string                   `json:"order_id"`
			From      string                   `json:"status"`
			To        string                   `json:"next_status"`
			Delivered []commerce.DeliveredLine `json:"delivered_lines"`
			Returned  *int64                   `json:"empty_cans_returned"`
			Opening   *int64                   `json:"opening_cans"`
		}
		if decodeJSON(w, r, &in, 4096) != nil {
			return
		}
		account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, in.Provider)
		if writeOfferingError(w, r, err) {
			return
		}
		ctx := foundation.WithOperatorAccount(r.Context(), account)
		if in.Delivered != nil {
			if in.From != "accepted" || in.To != "fulfilled" {
				writeOfferingError(w, r, foundation.ErrInvalid)
				return
			}
			err = h.Menus.ConfirmWaterDelivery(ctx, actor, in.Provider, in.ID, in.Delivered, in.Returned, in.Opening)
		} else {
			if in.Returned != nil || in.Opening != nil {
				writeOfferingError(w, r, foundation.ErrInvalid)
				return
			}
			err = h.Menus.SetWorkStatus(ctx, actor, in.Provider, in.ID, in.From, in.To)
		}
		if !writeOfferingError(w, r, err) {
			w.WriteHeader(204)
		}
	default:
		menuMethod(w, r, "GET, PATCH")
	}
}

func (h Handler) customerWaterKhata(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	actor, ok := customerActor(w, r)
	if !ok {
		return
	}
	result, err := h.Menus.CustomerWaterKhata(r.Context(), actor, r.URL.Query().Get("month"))
	result.PaymentsEnabled = h.Payments != nil
	if !writeOfferingError(w, r, err) {
		status(w, 200, result)
	}
}

func (h Handler) providerWaterKhataOverview(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	provider := query.Get("provider_id")
	var offset int
	if raw := query.Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	result, err := h.Menus.ProviderWaterKhataOverview(foundation.WithOperatorAccount(r.Context(), account), actor, provider, query.Get("month"), query.Get("q"), offset)
	if !writeOfferingError(w, r, err) {
		status(w, 200, result)
	}
}

func (h Handler) providerWaterKhata(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	provider := query.Get("provider_id")
	var payment commerce.WaterKhataPayment
	var returned commerce.WaterCanReturn
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		if decodeJSON(w, r, &payment, 4096) != nil {
			return
		}
		provider = payment.ProviderID
	case http.MethodPatch:
		if decodeJSON(w, r, &returned, 4096) != nil {
			return
		}
		provider = returned.ProviderID
	default:
		menuMethod(w, r, "GET, POST, PATCH")
		return
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	ctx := foundation.WithOperatorAccount(r.Context(), account)
	if r.Method == http.MethodPatch {
		if !writeOfferingError(w, r, h.Menus.RecordWaterCanReturn(ctx, actor, r.Header.Get("Idempotency-Key"), returned)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	if r.Method == http.MethodPost {
		if h.Payments != nil && h.WaterPayments != nil {
			h.recordLegacyWaterPayment(w, r, ctx, actor, payment)
			return
		}
		if !writeOfferingError(w, r, h.Menus.RecordWaterKhataPayment(ctx, actor, r.Header.Get("Idempotency-Key"), payment)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	result, err := h.Menus.ProviderWaterKhata(ctx, actor, provider, query.Get("order_id"), query.Get("month"))
	result.PaymentsEnabled = h.Payments != nil
	if !writeOfferingError(w, r, err) {
		status(w, 200, result)
	}
}

func (h Handler) providerMenuZonities(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		menuMethod(w, r, "GET")
		return
	}
	query := r.URL.Query()
	var offset int
	if raw := query.Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
	}
	provider := query.Get("provider_id")
	if item := query.Get("item_id"); item != "" {
		page, err := h.Menus.PricingZonities(r.Context(), actor, provider, item, offset)
		if !writeOfferingError(w, r, err) {
			status(w, 200, page)
		}
		return
	}
	if query.Get("nearby") == "true" {
		var selected []string
		if ids := query.Get("selected"); ids != "" {
			selected = strings.Split(ids, ",")
		}
		page, err := h.Menus.NearbyMenuZonities(r.Context(), actor, provider, offset, selected)
		if !writeOfferingError(w, r, err) {
			status(w, 200, page)
		}
		return
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	page, err := h.Menus.MenuZonities(foundation.WithOperatorAccount(r.Context(), account), actor, provider, query.Get("q"), offset)
	if !writeOfferingError(w, r, err) {
		status(w, 200, page)
	}
}

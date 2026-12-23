package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

type ListingStore interface {
	ListOfferings(context.Context, string, int) ([]commerce.Offering, error)
	ListProviderOfferings(context.Context, string, string, bool) ([]commerce.Offering, error)
	CreateOffering(context.Context, string, commerce.OfferingInput, bool) (commerce.Offering, error)
	GetOffering(context.Context, string, string, bool) (commerce.Offering, error)
	UpdateOffering(context.Context, string, string, commerce.OfferingInput, bool) (commerce.Offering, error)
	SetOfferingStatus(context.Context, string, string, string, bool) (commerce.Offering, error)
	ListCoverage(context.Context, string, string, bool) ([]commerce.Coverage, error)
	SetCoverage(context.Context, string, string, string, bool) (commerce.Coverage, error)
	DeleteCoverage(context.Context, string, string, string, bool) error
}
type OrderStore interface {
	CreateOrder(context.Context, string, commerce.CreateInput) (commerce.Order, error)
	GetOrder(context.Context, string, string) (commerce.Order, error)
	ProviderOrderStatistics(context.Context, string, string) ([]commerce.OfferingOrderStatistics, error)
}

func (h Handler) providerOrderStatistics(w http.ResponseWriter, r *http.Request) {
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	provider := strings.TrimSpace(r.URL.Query().Get("provider_id"))
	if provider == "" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "provider_id is required")
		return
	}
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	items := []commerce.OfferingOrderStatistics{}
	if h.Orders != nil {
		items, err = h.Orders.ProviderOrderStatistics(r.Context(), account, provider)
		if writeOfferingError(w, r, err) {
			return
		}
	}
	status(w, http.StatusOK, map[string]any{
		"commerce_enabled":    h.Orders != nil,
		"reporting_time_zone": "UTC",
		"offerings":           items,
	})
}

func (h Handler) offerings(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	geoZoneID := strings.TrimSpace(query.Get("geo_zone_id"))
	if err != nil || len(query["geo_zone_id"]) != 1 || geoZoneID == "" || len(geoZoneID) > 256 {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "geo_zone_id is required")
		return
	}
	if !h.admitCustomerZone(w, r, geoZoneID) {
		return
	}
	items, err := h.Listings.ListOfferings(r.Context(), geoZoneID, 100)
	if err != nil {
		writeOfferingError(w, r, err)
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}

func (h Handler) providerRoutes(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, err := userID(r)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering/offerings/"), "/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider offering not found")
		return
	}
	providerID := parts[0]
	operator := false
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			items, err := h.Listings.ListProviderOfferings(r.Context(), actor, providerID, operator)
			if !writeOfferingError(w, r, err) {
				status(w, http.StatusOK, map[string]any{"offerings": items})
			}
		case http.MethodPost:
			var input offeringInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			item, err := h.Listings.CreateOffering(r.Context(), actor, input.storeInput(providerID), operator)
			if !writeOfferingError(w, r, err) {
				status(w, http.StatusCreated, item)
			}
		default:
			w.Header().Set("Allow", "GET, POST")
			servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	offeringID := parts[1]
	current, lookupErr := h.Listings.GetOffering(r.Context(), actor, offeringID, false)
	if writeOfferingError(w, r, lookupErr) {
		return
	}
	if current.ProviderID != providerID {
		servicehealth.WriteHTTPProblem(w, r, 404, "provider offering not found")
		return
	}
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			status(w, http.StatusOK, current)
		case http.MethodPatch:
			var input offeringInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			item, err := h.Listings.UpdateOffering(r.Context(), actor, offeringID, input.storeInput(providerID), operator)
			if !writeOfferingError(w, r, err) {
				status(w, http.StatusOK, item)
			}
		default:
			w.Header().Set("Allow", "GET, PATCH")
			servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	if len(parts) == 3 && (parts[2] == "publish" || parts[2] == "archive" || parts[2] == "draft") {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
			return
		}
		item, err := h.Listings.SetOfferingStatus(r.Context(), actor, offeringID, map[string]string{"publish": "published", "archive": "archived", "draft": "draft"}[parts[2]], operator)
		if !writeOfferingError(w, r, err) {
			status(w, http.StatusOK, item)
		}
		return
	}
	if len(parts) >= 3 && parts[2] == "coverage" {
		if (len(parts) == 3 && r.Method != http.MethodGet) || (len(parts) == 4 && r.Method != http.MethodPut && r.Method != http.MethodDelete) {
			allow := "GET"
			if len(parts) == 4 {
				allow = "PUT, DELETE"
			}
			w.Header().Set("Allow", allow)
			servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
			return
		}
		if len(parts) == 3 && r.Method == http.MethodGet {
			items, err := h.Listings.ListCoverage(r.Context(), actor, offeringID, operator)
			if !writeOfferingError(w, r, err) {
				status(w, http.StatusOK, map[string]any{"coverage": items})
			}
			return
		}
		if len(parts) == 4 && (r.Method == http.MethodPut || r.Method == http.MethodDelete) {
			if r.Method == http.MethodPut {
				item, err := h.Listings.SetCoverage(r.Context(), actor, offeringID, parts[3], operator)
				if !writeOfferingError(w, r, err) {
					status(w, http.StatusOK, item)
				}
			} else {
				err := h.Listings.DeleteCoverage(r.Context(), actor, offeringID, parts[3], operator)
				if !writeOfferingError(w, r, err) {
					w.WriteHeader(http.StatusNoContent)
				}
			}
			return
		}
	}
	servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider offering route not found")
}

func (h Handler) orders(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := userID(r)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	var input struct {
		GeoZoneID string `json:"geo_zone_id"`
		Lines     []struct {
			OfferingID string `json:"offering_id"`
			Quantity   int    `json:"quantity"`
		} `json:"lines"`
	}
	if err := decodeJSON(w, r, &input, 32<<10); err != nil {
		return
	}
	input.GeoZoneID = strings.TrimSpace(input.GeoZoneID)
	if input.GeoZoneID == "" || len(input.GeoZoneID) > 256 {
		servicehealth.WriteHTTPProblem(w, r, 400, "geo_zone_id is required")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "Idempotency-Key is required")
		return
	}
	if !h.admitCustomerZone(w, r, input.GeoZoneID) {
		return
	}
	var lines []commerce.LineInput
	if input.Lines != nil {
		lines = make([]commerce.LineInput, 0, len(input.Lines))
		for _, line := range input.Lines {
			lines = append(lines, commerce.LineInput{OfferingID: line.OfferingID, Quantity: line.Quantity})
		}
	}
	created, err := h.Orders.CreateOrder(r.Context(), id, commerce.CreateInput{GeoZoneID: input.GeoZoneID, ChannelID: interactionHeader(r, "X-Appliance-Channel-Id", h.ChannelID), ConversationID: interactionHeader(r, "X-Appliance-Conversation-Id", ""), CorrelationID: interactionHeader(r, "X-Appliance-Correlation-Id", newCorrelation()), IdempotencyKey: key, Lines: lines})
	if err != nil {
		writeOfferingError(w, r, err)
		return
	}
	status(w, http.StatusCreated, created)
}

func (h Handler) order(w http.ResponseWriter, r *http.Request) {
	id, ok := customerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPatch {
		menuMethod(w, r, "GET, PATCH")
		return
	}
	orderID := strings.TrimPrefix(r.URL.Path, "/api/offering/v1/orders/")
	if orderID == "" || strings.Contains(orderID, "/") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "order not found")
		return
	}
	if r.Method == http.MethodPatch {
		if !h.menuEnabled(w, r) {
			return
		}
		var input struct {
			Status string `json:"status"`
		}
		if decodeJSON(w, r, &input, 4096) != nil {
			return
		}
		if input.Status != "cancelled" {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
		if !writeOfferingError(w, r, h.Menus.CancelChangedWaterOrder(r.Context(), id, orderID)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	item, err := h.Orders.GetOrder(r.Context(), id, orderID)
	if errors.Is(err, foundation.ErrNotFound) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		writeOfferingError(w, r, err)
		return
	}
	status(w, http.StatusOK, item)
}

func customerActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Header.Get("X-Appliance-Auth-Audience") != "customer" {
		servicehealth.WriteHTTPProblem(w, r, 403, "customer audience required")
		return "", false
	}
	id, err := userID(r)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, 401, "sign in required")
		return "", false
	}
	return id, true
}

// Operator restriction acts on existing legacy coverage; it is not a new
// coverage approval workflow. PUT explicitly releases the operator restriction.
func (h Handler) operatorCoverage(w http.ResponseWriter, r *http.Request) {
	actor, ok := operatorActor(w, r)
	if !ok {
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/operator/v1/offering-coverage/"), "/")
	if len(parts) == 1 && parts[0] != "" && r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
		return
	}
	if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodGet {
		items, err := h.Listings.ListCoverage(r.Context(), actor, parts[0], true)
		if !writeOfferingError(w, r, err) {
			status(w, 200, map[string]any{"coverage": items})
		}
		return
	}
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		servicehealth.WriteHTTPProblem(w, r, 404, "coverage route not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		item, err := h.Listings.SetCoverage(r.Context(), actor, parts[0], parts[1], true)
		if !writeOfferingError(w, r, err) {
			status(w, 200, item)
		}
	case http.MethodDelete:
		if err := h.Listings.DeleteCoverage(r.Context(), actor, parts[0], parts[1], true); !writeOfferingError(w, r, err) {
			w.WriteHeader(204)
		}
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
	}
}

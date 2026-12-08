package httpapi

import (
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
}

func (h Handler) offerings(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	geoZoneID := strings.TrimSpace(query.Get("geo_zone_id"))
	if err != nil || len(query["geo_zone_id"]) != 1 || geoZoneID == "" || len(geoZoneID) > 256 {
		status(w, http.StatusBadRequest, map[string]string{"error": "geo_zone_id is required"})
		return
	}
	if !h.admitCustomerZone(w, r, geoZoneID) {
		return
	}
	items, err := h.Listings.ListOfferings(r.Context(), geoZoneID, 100)
	if err != nil {
		writeOfferingError(w, err)
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}

func (h Handler) providerRoutes(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider") {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering/offerings/"), "/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		status(w, http.StatusNotFound, map[string]string{"error": "provider offering not found"})
		return
	}
	providerID := parts[0]
	operator := false
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			items, err := h.Listings.ListProviderOfferings(r.Context(), actor, providerID, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, map[string]any{"offerings": items})
			}
		case http.MethodPost:
			var input commerce.OfferingInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			input.ProviderID = providerID
			item, err := h.Listings.CreateOffering(r.Context(), actor, input, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusCreated, item)
			}
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	offeringID := parts[1]
	current, lookupErr := h.Listings.GetOffering(r.Context(), actor, offeringID, false)
	if writeOfferingError(w, lookupErr) {
		return
	}
	if current.ProviderID != providerID {
		status(w, 404, map[string]string{"error": "provider offering not found"})
		return
	}
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			status(w, http.StatusOK, current)
		case http.MethodPatch:
			var input commerce.OfferingInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			input.ProviderID = providerID
			item, err := h.Listings.UpdateOffering(r.Context(), actor, offeringID, input, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, item)
			}
		default:
			w.Header().Set("Allow", "GET, PATCH")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if len(parts) == 3 && (parts[2] == "publish" || parts[2] == "archive" || parts[2] == "draft") && r.Method == http.MethodPost {
		item, err := h.Listings.SetOfferingStatus(r.Context(), actor, offeringID, map[string]string{"publish": "published", "archive": "archived", "draft": "draft"}[parts[2]], operator)
		if !writeOfferingError(w, err) {
			status(w, http.StatusOK, item)
		}
		return
	}
	if len(parts) >= 3 && parts[2] == "coverage" {
		if len(parts) == 3 && r.Method == http.MethodGet {
			items, err := h.Listings.ListCoverage(r.Context(), actor, offeringID, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, map[string]any{"coverage": items})
			}
			return
		}
		if len(parts) == 4 && (r.Method == http.MethodPut || r.Method == http.MethodDelete) {
			if r.Method == http.MethodPut {
				item, err := h.Listings.SetCoverage(r.Context(), actor, offeringID, parts[3], operator)
				if !writeOfferingError(w, err) {
					status(w, http.StatusOK, item)
				}
			} else {
				err := h.Listings.DeleteCoverage(r.Context(), actor, offeringID, parts[3], operator)
				if !writeOfferingError(w, err) {
					w.WriteHeader(http.StatusNoContent)
				}
			}
			return
		}
	}
	status(w, http.StatusNotFound, map[string]string{"error": "provider offering route not found"})
}

func (h Handler) orders(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	var input struct {
		GeoZoneID string               `json:"geo_zone_id"`
		Lines     []commerce.LineInput `json:"lines"`
	}
	if err := decodeJSON(w, r, &input, 32<<10); err != nil {
		return
	}
	input.GeoZoneID = strings.TrimSpace(input.GeoZoneID)
	if input.GeoZoneID == "" || len(input.GeoZoneID) > 256 {
		status(w, 400, map[string]string{"error": "geo_zone_id is required"})
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		status(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key is required"})
		return
	}
	if !h.admitCustomerZone(w, r, input.GeoZoneID) {
		return
	}
	created, err := h.Orders.CreateOrder(r.Context(), id, commerce.CreateInput{GeoZoneID: input.GeoZoneID, ChannelID: interactionHeader(r, "X-Appliance-Channel-Id", h.ChannelID), ConversationID: interactionHeader(r, "X-Appliance-Conversation-Id", ""), CorrelationID: interactionHeader(r, "X-Appliance-Correlation-Id", newCorrelation()), IdempotencyKey: key, Lines: input.Lines})
	if err != nil {
		writeOfferingError(w, err)
		return
	}
	status(w, http.StatusCreated, created)
}

func (h Handler) order(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	orderID := strings.TrimPrefix(r.URL.Path, "/api/offering/v1/orders/")
	if orderID == "" || strings.Contains(orderID, "/") {
		status(w, http.StatusNotFound, map[string]string{"error": "order not found"})
		return
	}
	item, err := h.Orders.GetOrder(r.Context(), id, orderID)
	if errors.Is(err, foundation.ErrNotFound) {
		status(w, http.StatusNotFound, map[string]string{"error": "order not found"})
		return
	}
	if err != nil {
		writeOfferingError(w, err)
		return
	}
	status(w, http.StatusOK, item)
}

func customerActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Header.Get("X-Appliance-Auth-Audience") != "customer" {
		status(w, 403, map[string]string{"error": "customer audience required"})
		return "", false
	}
	id, err := userID(r)
	if err != nil {
		status(w, 401, map[string]string{"error": "sign in required"})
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
	if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodGet {
		items, err := h.Listings.ListCoverage(r.Context(), actor, parts[0], true)
		if !writeOfferingError(w, err) {
			status(w, 200, map[string]any{"coverage": items})
		}
		return
	}
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		status(w, 404, map[string]string{"error": "coverage route not found"})
		return
	}
	switch r.Method {
	case http.MethodPut:
		item, err := h.Listings.SetCoverage(r.Context(), actor, parts[0], parts[1], true)
		if !writeOfferingError(w, err) {
			status(w, 200, item)
		}
	case http.MethodDelete:
		if err := h.Listings.DeleteCoverage(r.Context(), actor, parts[0], parts[1], true); !writeOfferingError(w, err) {
			w.WriteHeader(204)
		}
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		status(w, 405, map[string]string{"error": "method not allowed"})
	}
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/offering"
)

var headerIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,256}$`)

type Handler struct {
	Store     offering.Store
	ChannelID string
	Ready     func(context.Context) error
}

func New(h Handler) (http.Handler, error) {
	if h.Store == nil || h.ChannelID == "" || !headerIDPattern.MatchString(h.ChannelID) {
		return nil, errors.New("invalid offering HTTP handler")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		status(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("/api/offering/v1/release", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		status(w, http.StatusOK, map[string]string{"service": "offering-svc", "public_api_version": "v1"})
	})
	mux.HandleFunc("/api/offering/v1/offerings", h.offerings)
	mux.HandleFunc("/api/offering/v1/orders", h.orders)
	mux.HandleFunc("/api/offering/v1/orders/", h.order)
	mux.HandleFunc("/api/provider/v1/offering/operator-offerings", h.providerOperatorOfferings)
	mux.HandleFunc("/api/provider/v1/offering/offerings/", h.providerRoutes)
	mux.HandleFunc("/api/operator/v1/offerings", h.operatorOfferings)
	return mux, nil
}

func userID(r *http.Request) (string, error) {
	id := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-User-ID"))
	if !headerIDPattern.MatchString(id) {
		return "", errors.New("authenticated user header is missing")
	}
	return id, nil
}

func (h Handler) offerings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	geoZoneID := strings.TrimSpace(r.URL.Query().Get("geo_zone_id"))
	if geoZoneID == "" {
		status(w, http.StatusBadRequest, map[string]string{"error": "geo_zone_id is required"})
		return
	}
	items, err := h.Store.ListOfferings(r.Context(), geoZoneID, 100)
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "offerings unavailable"})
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
	if len(parts) < 2 || parts[0] == "" || parts[1] != "offerings" {
		status(w, http.StatusNotFound, map[string]string{"error": "provider offering not found"})
		return
	}
	providerID := parts[0]
	operator := isOperator(r)
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			items, err := h.Store.ListProviderOfferings(r.Context(), actor, providerID, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, map[string]any{"offerings": items})
			}
		case http.MethodPost:
			var input offering.OfferingInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			input.ProviderID = providerID
			item, err := h.Store.CreateOffering(r.Context(), actor, input, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusCreated, item)
			}
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	offeringID := parts[2]
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			item, err := h.Store.GetOffering(r.Context(), actor, offeringID, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, item)
			}
		case http.MethodPatch:
			var input offering.OfferingInput
			if decodeJSON(w, r, &input, 64<<10) != nil {
				return
			}
			input.ProviderID = providerID
			item, err := h.Store.UpdateOffering(r.Context(), actor, offeringID, input, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, item)
			}
		default:
			w.Header().Set("Allow", "GET, PATCH")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if len(parts) == 4 && (parts[3] == "publish" || parts[3] == "archive" || parts[3] == "draft") && r.Method == http.MethodPost {
		item, err := h.Store.SetOfferingStatus(r.Context(), actor, offeringID, map[string]string{"publish": "published", "archive": "archived", "draft": "draft"}[parts[3]], operator)
		if !writeOfferingError(w, err) {
			status(w, http.StatusOK, item)
		}
		return
	}
	if len(parts) >= 4 && parts[3] == "coverage" {
		if len(parts) == 4 && r.Method == http.MethodGet {
			items, err := h.Store.ListCoverage(r.Context(), actor, offeringID, operator)
			if !writeOfferingError(w, err) {
				status(w, http.StatusOK, map[string]any{"coverage": items})
			}
			return
		}
		if len(parts) == 5 && (r.Method == http.MethodPut || r.Method == http.MethodDelete) {
			if r.Method == http.MethodPut {
				item, err := h.Store.SetCoverage(r.Context(), actor, offeringID, parts[4], operator)
				if !writeOfferingError(w, err) {
					status(w, http.StatusOK, item)
				}
			} else {
				err := h.Store.DeleteCoverage(r.Context(), actor, offeringID, parts[4], operator)
				if !writeOfferingError(w, err) {
					w.WriteHeader(http.StatusNoContent)
				}
			}
			return
		}
	}
	status(w, http.StatusNotFound, map[string]string{"error": "provider offering route not found"})
}

func (h Handler) providerOperatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider") {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	if _, err := userID(r); err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.Store.ListOperatorOfferings(r.Context())
	if writeOfferingError(w, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}

func (h Handler) operatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.Store.ListCatalog(r.Context(), actor, true)
		if writeOfferingError(w, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"offerings": items})
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Offerings []struct {
			Slug    string `json:"slug"`
			Enabled *bool  `json:"enabled"`
		} `json:"offerings"`
	}
	if err := decodeJSON(w, r, &input, 64<<10); err != nil {
		return
	}
	if len(input.Offerings) == 0 {
		status(w, http.StatusBadRequest, map[string]string{"error": "offerings are required"})
		return
	}
	updates := make([]offering.CatalogUpdate, 0, len(input.Offerings))
	for _, item := range input.Offerings {
		if item.Enabled == nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "each offering enabled state is required"})
			return
		}
		updates = append(updates, offering.CatalogUpdate{Slug: strings.TrimSpace(item.Slug), Enabled: *item.Enabled})
	}
	items, err := h.Store.SetCatalogEnabledBulk(r.Context(), actor, updates, true)
	if writeOfferingError(w, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}

func isOperator(r *http.Request) bool {
	return strings.Contains(","+r.Header.Get("X-Appliance-Scopes")+",", ",providers.manage,") || strings.Contains(","+r.Header.Get("X-Appliance-Roles")+",", ",administrator,")
}

func operatorAudience(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "operator")
}

func writeOfferingError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code := http.StatusServiceUnavailable
	message := "offering unavailable"
	switch {
	case errors.Is(err, offering.ErrForbidden):
		code, message = http.StatusForbidden, "offering access forbidden"
	case errors.Is(err, offering.ErrCatalogDisabled):
		code, message = http.StatusConflict, "offering catalog entry is disabled"
	case errors.Is(err, offering.ErrNotFound):
		code, message = http.StatusNotFound, "offering not found"
	default:
		if strings.Contains(err.Error(), "invalid") {
			code, message = http.StatusBadRequest, "invalid offering"
		}
	}
	status(w, code, map[string]string{"error": message})
	return true
}

func (h Handler) orders(w http.ResponseWriter, r *http.Request) {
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
		Lines     []offering.LineInput `json:"lines"`
	}
	if err := decodeJSON(w, r, &input, 32<<10); err != nil {
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		status(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key is required"})
		return
	}
	created, err := h.Store.CreateOrder(r.Context(), id, offering.CreateInput{GeoZoneID: input.GeoZoneID, ChannelID: interactionHeader(r, "X-Appliance-Channel-Id", h.ChannelID), ConversationID: interactionHeader(r, "X-Appliance-Conversation-Id", ""), CorrelationID: interactionHeader(r, "X-Appliance-Correlation-Id", newCorrelation()), IdempotencyKey: key, Lines: input.Lines})
	if err != nil {
		switch {
		case errors.Is(err, offering.ErrConflict):
			status(w, http.StatusConflict, map[string]string{"error": "idempotency key was reused with different content"})
		case errors.Is(err, offering.ErrNotFound):
			status(w, http.StatusNotFound, map[string]string{"error": "offering not found"})
		default:
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "order unavailable"})
		}
		return
	}
	status(w, http.StatusCreated, created)
}

func (h Handler) order(w http.ResponseWriter, r *http.Request) {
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
	item, err := h.Store.GetOrder(r.Context(), id, orderID)
	if errors.Is(err, offering.ErrNotFound) {
		status(w, http.StatusNotFound, map[string]string{"error": "order not found"})
		return
	}
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "order unavailable"})
		return
	}
	status(w, http.StatusOK, item)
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
	if r.Body == nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "JSON body is required"})
		return errors.New("missing body")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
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

package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
)

// AdvertisementStore is the offering-owned library and per-Zonity assignment API.
type AdvertisementStore interface {
	ListAdvertisements(context.Context) ([]commerce.Advertisement, error)
	GetAdvertisement(context.Context, string) (commerce.Advertisement, error)
	CreateAdvertisement(context.Context, commerce.AdvertisementInput) (commerce.Advertisement, error)
	UpdateAdvertisement(context.Context, string, commerce.AdvertisementUpdate) (commerce.Advertisement, error)
	DeleteAdvertisement(context.Context, string) error
	SaveAdvertisementImage(context.Context, string, []byte) (commerce.Advertisement, error)
	AdvertisementImage(context.Context, string) (commerce.AdvertisementImage, error)
	ListZonityAdvertisements(context.Context, string) (commerce.ZonityAdvertisementSet, error)
	SaveZonityAdvertisements(context.Context, string, commerce.ZonityAdvertisementChange) (commerce.ZonityAdvertisementSet, error)
	ListCustomerAdvertisements(context.Context, string) (commerce.CustomerAdvertisementPage, error)
	CustomerAdvertisementImage(context.Context, string, string) (commerce.AdvertisementImage, error)
}

func (h Handler) advertisementsReady(w http.ResponseWriter, r *http.Request) bool {
	if h.Advertisements == nil {
		writeOfferingError(w, r, foundation.ErrUnavailable)
		return false
	}
	return true
}

func advertisementZone(w http.ResponseWriter, r *http.Request) (string, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	zone := strings.TrimSpace(query.Get("geo_zone_id"))
	if err != nil || len(query["geo_zone_id"]) != 1 || zone == "" || len(zone) > 256 {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "geo_zone_id is required")
		return "", false
	}
	return zone, true
}

func writeAdvertisementImage(w http.ResponseWriter, image commerce.AdvertisementImage) {
	w.Header().Set("Content-Type", image.ContentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(image.Bytes)
}

func (h Handler) customerAdvertisements(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	zone, ok := advertisementZone(w, r)
	if !ok || !h.admitCustomerZone(w, r, zone) || !h.advertisementsReady(w, r) {
		return
	}
	page, err := h.Advertisements.ListCustomerAdvertisements(r.Context(), zone)
	if writeOfferingError(w, r, err) {
		return
	}
	status(w, http.StatusOK, page)
}

func (h Handler) customerAdvertisementImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := customerActor(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/offering/v1/advertisements/"), "/image")
	if id == "" || strings.Contains(id, "/") || !strings.HasSuffix(r.URL.Path, "/image") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "offering route not found")
		return
	}
	zone, ok := advertisementZone(w, r)
	if !ok || !h.admitCustomerZone(w, r, zone) || !h.advertisementsReady(w, r) {
		return
	}
	image, err := h.Advertisements.CustomerAdvertisementImage(r.Context(), id, zone)
	if writeOfferingError(w, r, err) {
		return
	}
	writeAdvertisementImage(w, image)
}

func (h Handler) operatorAdvertisements(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	if _, err := userID(r); err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if !h.advertisementsReady(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := h.Advertisements.ListAdvertisements(r.Context())
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"advertisements": items})
	case http.MethodPost:
		var in commerce.AdvertisementInput
		if err := decodeJSON(w, r, &in, 4096); err != nil {
			return
		}
		item, err := h.Advertisements.CreateAdvertisement(r.Context(), in)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h Handler) operatorAdvertisement(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	if _, err := userID(r); err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if !h.advertisementsReady(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/operator/v1/advertisements/")
	id, image := rest, false
	if strings.HasSuffix(rest, "/image") {
		id, image = strings.TrimSuffix(rest, "/image"), true
	}
	if id == "" || strings.Contains(id, "/") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "offering route not found")
		return
	}
	if image {
		h.operatorAdvertisementImage(w, r, id)
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, err := h.Advertisements.GetAdvertisement(r.Context(), id)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, item)
	case http.MethodPatch:
		var in commerce.AdvertisementUpdate
		if err := decodeJSON(w, r, &in, 4096); err != nil {
			return
		}
		item, err := h.Advertisements.UpdateAdvertisement(r.Context(), id, in)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, item)
	case http.MethodDelete:
		if err := h.Advertisements.DeleteAdvertisement(r.Context(), id); writeOfferingError(w, r, err) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PATCH, DELETE")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h Handler) operatorAdvertisementImage(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		image, err := h.Advertisements.AdvertisementImage(r.Context(), id)
		if writeOfferingError(w, r, err) {
			return
		}
		writeAdvertisementImage(w, image)
	case http.MethodPut:
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, commerce.MaxAdvertisementImage+1))
		if err != nil || len(body) == 0 || len(body) > commerce.MaxAdvertisementImage {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
		item, err := h.Advertisements.SaveAdvertisementImage(r.Context(), id, body)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, item)
	default:
		w.Header().Set("Allow", "GET, PUT")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h Handler) operatorZonityAdvertisements(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	if _, err := userID(r); err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if !h.advertisementsReady(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/operator/v1/zonities/")
	zone, ok := strings.CutSuffix(rest, "/advertisements")
	if !ok || zone == "" || strings.Contains(zone, "/") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "offering route not found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		set, err := h.Advertisements.ListZonityAdvertisements(r.Context(), zone)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, set)
	case http.MethodPut:
		var change commerce.ZonityAdvertisementChange
		if err := decodeJSON(w, r, &change, 8192); err != nil {
			return
		}
		set, err := h.Advertisements.SaveZonityAdvertisements(r.Context(), zone, change)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, set)
	default:
		w.Header().Set("Allow", "GET, PUT")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

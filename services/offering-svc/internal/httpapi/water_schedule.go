package httpapi

import (
	"net/http"

	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
)

func (h Handler) providerWaterSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		menuMethod(w, r, "GET, PUT")
		return
	}
	query := r.URL.Query()
	provider, zone := query.Get("provider_id"), query.Get("zonity_id")
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	ctx := foundation.WithOperatorAccount(r.Context(), account)
	var out commerce.WaterSchedule
	if r.Method == http.MethodGet {
		out, err = h.Menus.WaterSchedule(ctx, actor, provider, zone, query.Get("time_zone"))
	} else {
		var request struct {
			Version *int64 `json:"version"`
			// Accept this field from older editors. Zonity coverage controls ordering.
			LegacyEnabled *bool                          `json:"enabled"`
			TimeZone      string                         `json:"time_zone"`
			Weekly        *[]commerce.WaterWeeklyWindow  `json:"weekly"`
			Exceptions    *[]commerce.WaterDateException `json:"exceptions"`
		}
		if decodeJSON(w, r, &request, 128<<10) != nil {
			return
		}
		if request.Version == nil || request.Weekly == nil || request.Exceptions == nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
		out, err = h.Menus.SaveWaterSchedule(ctx, actor, provider, zone, commerce.WaterSchedule{
			Version: *request.Version, TimeZone: request.TimeZone, Weekly: *request.Weekly, Exceptions: *request.Exceptions,
		})
	}
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, out)
	}
}

func (h Handler) providerWaterDeliveryDay(w http.ResponseWriter, r *http.Request) {
	if !h.menuEnabled(w, r) {
		return
	}
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPatch {
		menuMethod(w, r, "GET, PATCH")
		return
	}
	query := r.URL.Query()
	provider := query.Get("provider_id")
	account, err := h.Catalog.ResolveProviderAccount(r.Context(), actor, provider)
	if writeOfferingError(w, r, err) {
		return
	}
	ctx := foundation.WithOperatorAccount(r.Context(), account)
	date := query.Get("date")
	if r.Method == http.MethodPatch {
		var request commerce.WaterDayWindowChange
		if decodeJSON(w, r, &request, 4<<10) != nil {
			return
		}
		if !writeOfferingError(w, r, h.Menus.ChangeWaterDayWindow(ctx, actor, provider, date, query.Get("time_zone"), request)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	out, err := h.Menus.WaterDeliveryDay(ctx, actor, provider, date, query.Get("time_zone"))
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, out)
	}
}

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
		out, err = h.Menus.WaterSchedule(ctx, actor, provider, zone)
	} else {
		var request struct {
			Version    *int64                         `json:"version"`
			Enabled    *bool                          `json:"enabled"`
			Weekly     *[]commerce.WaterWeeklyWindow  `json:"weekly"`
			Exceptions *[]commerce.WaterDateException `json:"exceptions"`
		}
		if decodeJSON(w, r, &request, 128<<10) != nil {
			return
		}
		if request.Version == nil || request.Enabled == nil || request.Weekly == nil || request.Exceptions == nil {
			writeOfferingError(w, r, foundation.ErrInvalid)
			return
		}
		out, err = h.Menus.SaveWaterSchedule(ctx, actor, provider, zone, commerce.WaterSchedule{
			Version: *request.Version, Enabled: *request.Enabled, Weekly: *request.Weekly, Exceptions: *request.Exceptions,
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
	out, err := h.Menus.WaterDeliveryDay(foundation.WithOperatorAccount(r.Context(), account), actor, provider, query.Get("date"))
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, out)
	}
}

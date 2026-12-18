package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
)

type ProviderAppPolicy interface {
	ResolveProviderAccess(context.Context, string, string) (foundation.ProviderAccess, error)
	Check(context.Context, string, string) error
}

type MemberRosterReader interface {
	MemberRoster(context.Context, string, string) (identityclient.MemberRoster, error)
}

type providerAppContext struct {
	App           string                       `json:"app"`
	Account       string                       `json:"account"`
	User          string                       `json:"user"`
	Provider      string                       `json:"provider"`
	Method        string                       `json:"method"`
	Name          string                       `json:"name"`
	ProviderType  string                       `json:"provider_type"`
	Role          string                       `json:"role"`
	Zonities      []foundation.ManagedZonity   `json:"zonities"`
	Participation string                       `json:"participation"`
	Roster        *identityclient.MemberRoster `json:"roster,omitempty"`
}

// ProviderAppContext is served on the private app context listener. The signed
// app grant selects the provider and the reviewed binding selects the offering.
// The platform rechecks access and participation before disclosing a roster.
func ProviderAppContext(policy ProviderAppPolicy, identity MemberRosterReader, key []byte, bindings zonappgrant.Bindings) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/v1/zonapps/provider-context", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		grant, valid := zonappgrant.VerifyProvider(key, token, time.Now())
		binding := bindings[grant.App]
		if !ok || !valid || !binding.Installed {
			servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Provider app grant required.")
			return
		}
		ctx := foundation.WithOperatorAccount(r.Context(), grant.Account)
		access, err := policy.ResolveProviderAccess(ctx, grant.User, grant.Provider)
		if err != nil && !errors.Is(err, foundation.ErrForbidden) && !errors.Is(err, foundation.ErrNotFound) {
			servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Provider verification unavailable.")
			return
		}
		if err != nil || !access.Active || access.Type() != binding.ProviderType ||
			access.OperatorAccountID != grant.Account || access.ProviderID != grant.Provider || !access.CanFulfill() {
			servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Provider access denied.")
			return
		}
		out := providerAppContext{
			App: grant.App, Account: grant.Account, User: grant.User, Provider: grant.Provider, Method: grant.Method,
			Name: access.Name, ProviderType: access.Type(), Role: access.Role,
			Zonities: append([]foundation.ManagedZonity{}, access.ManagedZonities...), Participation: "not_checked",
		}
		if grant.Method != http.MethodPatch && access.CanManage() {
			switch err := policy.Check(ctx, grant.Provider, binding.Offering); {
			case err == nil:
				out.Participation = "allowed"
			case errors.Is(err, foundation.ErrForbidden):
				out.Participation = "denied"
			default:
				out.Participation = "unavailable"
			}
		}
		if zones, requested := r.URL.Query()["roster_zonity_id"]; requested {
			if !binding.MemberRoster || !access.CanManage() || grant.Method == http.MethodPatch ||
				len(zones) != 1 || len(out.Zonities) != 1 || zones[0] != out.Zonities[0].ID {
				servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Member roster access denied.")
				return
			}
			if out.Participation == "unavailable" {
				servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Participation verification unavailable.")
				return
			}
			if out.Participation != "allowed" {
				servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Member roster access denied.")
				return
			}
			roster, err := identity.MemberRoster(ctx, grant.Account, zones[0])
			if err != nil {
				switch {
				case errors.Is(err, identityclient.ErrRosterZonityUnavailable):
					servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "Zonity unavailable.")
				case errors.Is(err, identityclient.ErrRosterTooLarge):
					servicehealth.WriteHTTPProblem(w, r, http.StatusConflict, "Member roster exceeds the supported size.")
				default:
					servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Member roster unavailable.")
				}
				return
			}
			out.Roster = &roster
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

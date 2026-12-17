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

type MonthlyBillsPolicy interface {
	ResolveProviderAccess(context.Context, string, string) (foundation.ProviderAccess, error)
	Check(context.Context, string, string) error
}

type BillingRosterReader interface {
	BillingRoster(context.Context, string, string) (identityclient.BillingRoster, error)
}

type monthlyBillsContext struct {
	Account     string                        `json:"account"`
	User        string                        `json:"user"`
	Provider    string                        `json:"provider"`
	Method      string                        `json:"method"`
	Name        string                        `json:"name"`
	Zonities    []foundation.ManagedZonity    `json:"zonities"`
	CanManage   bool                          `json:"can_manage"`
	CanIssue    bool                          `json:"can_issue"`
	CanRecord   bool                          `json:"can_record"`
	Roster      *identityclient.BillingRoster `json:"roster,omitempty"`
	RosterError string                        `json:"roster_error,omitempty"`
}

// MonthlyBillsContext serves the app on a dedicated listener. Only the
// forwarded request's grant can select the account, provider and operation.
func MonthlyBillsContext(policy MonthlyBillsPolicy, identity BillingRosterReader, key []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/v1/zonapps/monthly-fee/context", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		grant, valid := zonappgrant.VerifyMonthlyBills(key, token, time.Now())
		if !ok || !valid {
			servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Billing grant required.")
			return
		}
		ctx := foundation.WithOperatorAccount(r.Context(), grant.Account)
		access, err := policy.ResolveProviderAccess(ctx, grant.User, grant.Provider)
		if err != nil && !errors.Is(err, foundation.ErrForbidden) && !errors.Is(err, foundation.ErrNotFound) {
			servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Provider verification unavailable.")
			return
		}
		if err != nil || !access.Active || access.Type() != foundation.InternalProvider ||
			access.OperatorAccountID != grant.Account || access.ProviderID != grant.Provider || !access.CanFulfill() {
			servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "Provider access denied.")
			return
		}
		out := monthlyBillsContext{
			Account: grant.Account, User: grant.User, Provider: grant.Provider, Method: grant.Method,
			Name: access.Name, Zonities: append([]foundation.ManagedZonity{}, access.ManagedZonities...), CanManage: access.CanManage(), CanRecord: access.CanFulfill(),
		}
		if grant.Method != http.MethodPatch && out.CanManage && len(out.Zonities) == 1 {
			switch err := policy.Check(ctx, grant.Provider, "monthly-fee"); {
			case err == nil:
				out.CanIssue = true
				roster, err := identity.BillingRoster(ctx, grant.Account, out.Zonities[0].ID)
				switch {
				case err == nil:
					out.Roster = &roster
				case errors.Is(err, identityclient.ErrBillingZonityUnavailable):
					out.RosterError = "zonity"
				case errors.Is(err, identityclient.ErrRosterTooLarge):
					out.RosterError = "size"
				default:
					out.RosterError = "unavailable"
				}
			case errors.Is(err, foundation.ErrForbidden):
			default:
				out.CanIssue = true
				out.RosterError = "unavailable"
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

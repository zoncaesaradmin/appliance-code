package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/payments"
)

const paymentAppPrefix = "/internal/v1/zonapps/payments/"

type OfficePaymentAccess interface {
	OfficePaymentAccess(context.Context, string) (bool, error)
}

// PaymentAppContext accepts requests only from a reviewed app and a signed,
// short-lived, method-bound grant. The app owns the bill/balance lookup.
func PaymentAppContext(store *payments.Store, policy PaymentProviderPolicy, identity OfficePaymentAccess, key []byte, bindings zonappgrant.Bindings, other http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", other)
	mux.HandleFunc("/internal/v1/zonapps/payments/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			servicehealth.WriteHTTPProblem(w, r, 403, "App payment grant required.")
			return
		}
		grant, customer := zonappgrant.VerifyCustomer(key, token, time.Now())
		office := false
		operatorOffice := false
		provider := false
		if !customer {
			grant, office = zonappgrant.VerifyOffice(key, token, time.Now())
			if !office {
				grant, operatorOffice = zonappgrant.VerifyOperatorOffice(key, token, time.Now())
				office = operatorOffice
				if !office {
					grant, provider = zonappgrant.VerifyProvider(key, token, time.Now())
				}
			}
		}
		binding := bindings[grant.App]
		if !(customer || office || provider) || !binding.Installed || grant.Method != r.Method || (customer && !slices.Contains(binding.Audiences, "customer")) || (office && !binding.Office) || (operatorOffice && !binding.OperatorOffice) {
			servicehealth.WriteHTTPProblem(w, r, 403, "App payment grant required.")
			return
		}
		ctx := foundation.WithOperatorAccount(r.Context(), grant.Account)
		r = r.WithContext(ctx)
		scope := payments.Scope{Account: grant.Account, Payee: grant.Provider, Kind: "provider"}
		manage := false
		if office {
			scope.Kind = "office"
			if identity == nil {
				servicehealth.WriteHTTPProblem(w, r, 503, "Zonity collection unavailable.")
				return
			}
			var e error
			manage, e = identity.OfficePaymentAccess(ctx, token)
			if e != nil {
				servicehealth.WriteHTTPProblem(w, r, 403, "Zonity collection access denied.")
				return
			}
		}
		if provider {
			access, e := policy.ResolveProviderAccess(ctx, grant.User, grant.Provider)
			if e != nil || !access.CanFulfill() || access.OperatorAccountID != grant.Account || access.Type() != binding.ProviderType {
				servicehealth.WriteHTTPProblem(w, r, 403, "Provider collection access denied.")
				return
			}
			manage = access.CanManage()
		}
		path := strings.TrimPrefix(r.URL.Path, paymentAppPrefix)
		if path == "open" && (r.Method == http.MethodPost || (!customer && r.Method == http.MethodPatch)) {
			var p payments.Payable
			if decodeJSON(w, r, &p, 8192) != nil {
				servicehealth.WriteHTTPProblem(w, r, 400, "Invalid payable context.")
				return
			}
			if customer {
				p.Account = grant.Account
				p.Customer = grant.User
				if p.Kind != "provider" && (p.Kind != "office" || !binding.Office) {
					servicehealth.WriteHTTPProblem(w, r, 403, "Payment recipient denied.")
					return
				}
			} else {
				p.Scope = scope
			}
			p.App = binding.Offering
			payments.HTTP{Store: store}.Open(w, r, p)
			return
		}
		if path == "effects" && r.Method == http.MethodGet {
			var target *payments.Scope
			if !customer {
				target = &scope
			}
			out, e := store.AppReceipts(ctx, grant.Account, binding.Offering, grant.User, target, r.URL.Query()["business_ref"])
			if e != nil {
				servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
				return
			}
			status(w, 200, out)
			return
		}
		if path == "resolve" && r.Method == http.MethodGet {
			p := payments.Payable{Scope: scope, App: binding.Offering, Reference: r.URL.Query().Get("business_ref"), Customer: r.URL.Query().Get("customer_id")}
			if customer {
				p.Customer = grant.User
				p.Kind = r.URL.Query().Get("payee_kind")
				p.Payee = r.URL.Query().Get("payee_id")
			}
			c, e := store.Resolve(ctx, p)
			if errors.Is(e, payments.ErrNotFound) {
				status(w, 200, map[string]any{"receipts": []payments.Receipt{}})
				return
			}
			if e != nil {
				servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
				return
			}
			view, e := store.View(ctx, c, !customer)
			if e != nil {
				servicehealth.WriteHTTPProblem(w, r, 503, "Payments unavailable.")
				return
			}
			status(w, 200, view)
			return
		}
		if customer || !strings.HasPrefix(path, "provider/") {
			servicehealth.WriteHTTPProblem(w, r, 403, "App payment operation denied.")
			return
		}
		payments.HTTP{Store: store}.Provider(w, r, scope, grant.User, manage, binding.Offering, strings.TrimPrefix(path, "provider/"))
	})
	return mux
}

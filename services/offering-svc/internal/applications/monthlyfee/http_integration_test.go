//go:build integration

package monthlyfee

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	account          = "operator-a"
	provider         = "22222222222222222222222222222222"
	staff            = "33333333333333333333333333333333"
	viewer           = "44444444444444444444444444444444"
	otherProvider    = "55555555555555555555555555555555"
	payer            = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	excluded         = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	another          = "cccccccccccccccccccccccccccccccc"
	customerPath     = "/api/customer/v1/applications/monthly-fee/bills"
	providerPath     = "/api/provider/v1/applications/monthly-fee/bills?provider_id=" + provider
	externalProvider = "66666666666666666666666666666666"
)

type fixturePolicy struct {
	offeringEnabled bool
	availabilityErr error
	managed         []foundation.ManagedZonity
}

func (p *fixturePolicy) ResolveProviderAccess(ctx context.Context, who, id string) (foundation.ProviderAccess, error) {
	if foundation.OperatorAccount(ctx) != account {
		return foundation.ProviderAccess{}, foundation.ErrForbidden
	}
	var role string
	switch {
	case id == provider && who == provider, id == otherProvider && who == otherProvider, id == externalProvider && who == externalProvider:
		role = "provider-admin"
	case id == provider && who == staff:
		role = "provider-operator"
	case id == provider && who == viewer:
		role = "provider-viewer"
	default:
		return foundation.ProviderAccess{}, foundation.ErrForbidden
	}
	a := foundation.ProviderAccess{ProviderID: id, OperatorAccountID: account, Name: "Local Services", Role: role, Active: true}
	a.ProviderType = foundation.InternalProvider
	switch id {
	case provider:
		a.ManagedZonities = p.managed
	case otherProvider:
		a.ManagedZonities = []foundation.ManagedZonity{{ID: "other-zone", Name: "Other Court"}}
	default:
		a.ProviderType = foundation.ExternalProvider
	}
	return a, nil
}
func (p *fixturePolicy) Check(context.Context, string, string) error {
	if p.availabilityErr != nil {
		return p.availabilityErr
	}
	if !p.offeringEnabled {
		return foundation.ErrForbidden
	}
	return nil
}
func (p *fixturePolicy) CheckTx(ctx context.Context, _ *sql.Tx, provider, slug string) error {
	return p.Check(ctx, provider, slug)
}

type fixtureRoster struct {
	name    string
	members []identityclient.BillingMember
	err     error
}

func (r *fixtureRoster) BillingRoster(context.Context, string, string) (identityclient.BillingRoster, error) {
	return identityclient.BillingRoster{ZonityName: r.name, Members: r.members}, r.err
}

func TestMonthlyFeeWorkflow(t *testing.T) {
	db := testdb.Start(t).Open(t, "")
	roster := &fixtureRoster{name: "Test Court", members: []identityclient.BillingMember{{ID: payer, PhoneSuffix: "0101"}, {ID: excluded, PhoneSuffix: "0202"}}}
	policy := &fixturePolicy{managed: []foundation.ManagedZonity{{ID: "test-zone", Name: "Test Court"}}}
	component := New(db, policy, roster).Component()
	if component.Handlers["/api/operator/v1/applications/monthly-fee/zonities"] != nil {
		t.Fatal("monthly billing exposed an operator route")
	}
	if err := component.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(foundation.WithOperatorAccount(r.Context(), r.Header.Get("X-Appliance-Operator-Account-ID")))
		component.Handlers[r.URL.Path].ServeHTTP(w, r)
	})
	call := func(method, path, audience, user, operator string, in any, want int, out any) {
		t.Helper()
		var body []byte
		if in != nil {
			body, _ = json.Marshal(in)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("X-Appliance-Auth-Audience", audience)
		req.Header.Set("X-Appliance-Operator-User-ID", user)
		req.Header.Set("X-Appliance-Operator-Account-ID", operator)
		req.Header.Set("Content-Type", "application/json")
		res := testdb.TraceHTTP(t, handler, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, want, res.Body)
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var work providerView
	var member customerView
	call("GET", "/api/provider/v1/applications/monthly-fee/bills?provider_id="+externalProvider,
		"provider", externalProvider, account, nil, 403, nil)
	call("GET", providerPath, "provider", provider, account, nil, 200, &work)
	if len(work.Zonities) != 1 || work.Zonities[0].ID != "test-zone" || !work.Zonities[0].Active {
		t.Fatalf("billing Zonities must come from verified provider links: %+v", work)
	}
	call("GET", providerPath+"&zonity_id=unlinked-zone&month=2026-12", "provider", provider, account, nil, 404, nil)

	period := providerPath + "&month=2026-12"
	call("GET", period, "customer", payer, account, nil, 403, nil)
	call("GET", period, "provider", provider, "other-account", nil, 403, nil)
	call("GET", period, "provider", provider, account, nil, 200, &work)
	if work.CanIssue {
		t.Fatal("offering disabled by platform policy still allows issuance")
	}
	policy.offeringEnabled = true
	call("GET", period, "provider", viewer, account, nil, 200, &work)
	if work.CanIssue || work.CanRecord || len(work.Recipients) != 0 {
		t.Fatalf("viewer received billing privileges: %+v", work)
	}
	call("GET", period, "provider", provider, account, nil, 200, &work)
	if len(work.Recipients) != 2 || !work.CanIssue || work.Revision == "" {
		t.Fatalf("preview: %+v", work)
	}
	input := IssueInput{Month: "2026-12", DueDate: "2026-12-31", Amount: 12500, Description: "Monthly service fee", Revision: work.Revision, Excluded: []string{excluded}}
	call("POST", providerPath, "provider", staff, account, input, 403, nil)
	wrongMonth := input
	wrongMonth.Month, wrongMonth.DueDate = "2027-01", "2027-01-31"
	call("POST", providerPath, "provider", provider, account, wrongMonth, 409, nil)
	invalid := input
	invalid.Description = "Monthly service\x00fee"
	call("POST", providerPath, "provider", provider, account, invalid, 400, nil)
	roster.members = append(roster.members, identityclient.BillingMember{ID: another, PhoneSuffix: "0303"})
	call("POST", providerPath, "provider", provider, account, input, 409, nil)
	roster.members = roster.members[:2]
	roster.name = "Renamed Court"
	outside := input
	outside.Zonity = "unlinked-zone"
	call("POST", providerPath, "provider", provider, account, outside, 403, nil)
	call("POST", providerPath, "provider", provider, account, input, 204, nil)
	explicit := input
	explicit.Zonity = "test-zone"
	call("POST", providerPath, "provider", provider, account, explicit, 409, nil)
	call("GET", customerPath, "provider", provider, account, nil, 403, nil)
	call("GET", customerPath, "customer", excluded, account, nil, 200, &member)
	if len(member.Bills) != 0 {
		t.Fatal("excluded member received a bill")
	}
	call("GET", customerPath, "customer", payer, "other-account", nil, 200, &member)
	if len(member.Bills) != 0 {
		t.Fatal("bill crossed operator accounts")
	}
	call("GET", customerPath+"?cursor=2147483648", "customer", payer, account, nil, 200, &member)
	if len(member.Bills) != 1 || member.Due != 1 || member.Bills[0].Amount != 12500 || member.Bills[0].PhoneSuffix != "" ||
		member.Bills[0].Zonity != "Renamed Court" || member.Bills[0].Provider != "Local Services" {
		t.Fatalf("issued bill: %+v", member)
	}
	record := map[string]any{"bill_id": member.Bills[0].ID, "payment_reference": "Receipt 123"}
	call("PATCH", providerPath, "provider", staff, account,
		map[string]any{"bill_id": member.Bills[0].ID, "payment_reference": "Receipt\x00123"}, 400, nil)
	call("PATCH", providerPath, "customer", payer, account, record, 403, nil)
	call("PATCH", providerPath, "provider", viewer, account, record, 403, nil)
	call("PATCH", "/api/provider/v1/applications/monthly-fee/bills?provider_id="+otherProvider, "provider", otherProvider, account, record, 409, nil)
	call("PATCH", providerPath, "provider", staff, account, record, 204, nil)
	call("PATCH", providerPath, "provider", staff, account, record, 204, nil)
	call("PATCH", providerPath, "provider", staff, account,
		map[string]any{"bill_id": member.Bills[0].ID, "payment_reference": "Different receipt"}, 409, nil)
	call("GET", customerPath, "customer", payer, account, nil, 200, &member)
	if len(member.Bills) != 1 || member.Due != 0 || member.Bills[0].PaidAt == nil ||
		member.Bills[0].Reference == nil || *member.Bills[0].Reference != "Receipt 123" {
		t.Fatalf("payment missing: %+v", member)
	}
	nextPeriod := providerPath + "&month=2027-01"
	call("GET", nextPeriod, "provider", provider, account, nil, 200, &work)
	if len(work.Recipients) != 2 || !work.Recipients[1].Excluded {
		t.Fatalf("exclusion did not carry forward: %+v", work)
	}
	wrongMonth.Revision = work.Revision
	roster.err = identityclient.ErrBillingZonityUnavailable
	call("POST", providerPath, "provider", provider, account, input, 409, nil)
	call("POST", providerPath, "provider", provider, account, wrongMonth, 404, nil)
	call("GET", nextPeriod, "provider", provider, account, nil, 404, nil)
	call("GET", period, "provider", provider, account, nil, 200, &work)
	if len(work.Bills) != 1 {
		t.Fatalf("deleting the Zonity hid issued bills: %+v", work)
	}
	call("PATCH", providerPath, "provider", staff, account, record, 204, nil)
	roster.err = nil
	wrongMonth.Excluded = nil
	call("POST", providerPath, "provider", provider, account, wrongMonth, 400, nil)
	call("GET", nextPeriod, "provider", provider, account, nil, 200, &work)
	if len(work.Bills) != 0 || len(work.Recipients) != 2 || !work.Recipients[1].Excluded {
		t.Fatalf("invalid request changed the batch or exclusions: %+v", work)
	}
	roster.name = "Court Gardens"
	wrongMonth.Excluded = []string{excluded}
	call("POST", providerPath, "provider", provider, account, wrongMonth, 204, nil)
	call("GET", customerPath, "customer", payer, account, nil, 200, &member)
	if len(member.Bills) != 2 || member.Bills[0].Zonity != "Court Gardens" || member.Bills[1].Zonity != "Renamed Court" {
		t.Fatalf("bills did not preserve the Zonity name at issuance: %+v", member)
	}
	const unissuedMonth = "2027-02"
	unissuedPeriod := providerPath + "&month=" + unissuedMonth
	call("GET", unissuedPeriod, "provider", provider, account, nil, 200, &work)
	if !work.CanIssue || work.Revision == "" {
		t.Fatalf("expected a valid preview before participation was disabled: %+v", work)
	}
	pendingIssue := IssueInput{Month: unissuedMonth, DueDate: "2027-02-28", Amount: 12500, Description: "Monthly service fee", Revision: work.Revision, Excluded: []string{excluded}}
	policy.offeringEnabled = false
	call("POST", providerPath, "provider", provider, account, pendingIssue, 403, nil)
	call("GET", unissuedPeriod, "provider", provider, account, nil, 200, &work)
	if work.CanIssue || len(work.Bills) != 0 {
		t.Fatalf("disabled participation still allows new issuance: %+v", work)
	}
	call("GET", nextPeriod, "provider", staff, account, nil, 200, &work)
	if len(work.Bills) != 1 || !work.CanRecord {
		t.Fatalf("disabled participation blocked work on an existing bill: %+v", work)
	}
	call("PATCH", providerPath, "provider", staff, account, map[string]any{
		"bill_id": work.Bills[0].ID, "payment_reference": "Receipt 456",
	}, 204, nil)
	call("GET", customerPath, "customer", payer, account, nil, 200, &member)
	if len(member.Bills) != 2 || member.Due != 0 || member.Bills[0].PaidAt == nil {
		t.Fatalf("disabled participation hid historical bills or payment: %+v", member)
	}
	policy.offeringEnabled = true
	policy.availabilityErr = foundation.ErrUnavailable
	call("GET", period, "provider", provider, account, nil, 200, &work)
	if len(work.Bills) != 1 || work.CanIssue {
		t.Fatalf("issued bills depended on new-issuance eligibility: %+v", work)
	}
	policy.availabilityErr = nil
	policy.managed = nil
	call("POST", providerPath, "provider", provider, account, input, 403, nil)
	call("GET", period, "provider", staff, account, nil, 200, &work)
	if len(work.Bills) != 1 || work.CanIssue {
		t.Fatalf("historical bills should survive removing the managed Zonity link: %+v", work)
	}
	call("GET", period+"&zonity_id=test-zone", "provider", staff, account, nil, 200, &work)
	if len(work.Bills) != 1 || work.CanIssue {
		t.Fatalf("explicit historical billing query should remain available: %+v", work)
	}
}

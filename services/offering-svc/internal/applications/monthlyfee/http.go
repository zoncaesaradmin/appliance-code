package monthlyfee

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/application"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
)

type Policy interface {
	ResolveProviderAccess(context.Context, string, string) (foundation.ProviderAccess, error)
	Check(context.Context, string, string) error
	CheckTx(context.Context, *sql.Tx, string, string) error
}

type Roster interface {
	BillingRoster(context.Context, string, string) ([]identityclient.BillingMember, error)
}

type Service struct {
	db     *sql.DB
	policy Policy
	roster Roster
}

func New(db *sql.DB, policy Policy, roster Roster) *Service {
	return &Service{db: db, policy: policy, roster: roster}
}

func (s *Service) Component() application.Component {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/customer/v1/applications/monthly-fee/bills", s.customer)
	mux.HandleFunc("/api/provider/v1/applications/monthly-fee/bills", s.provider)
	d := application.MonthlyFeeDescriptor()
	routes := make(map[string]http.Handler, len(d.RoutePrefixes))
	for _, path := range d.RoutePrefixes {
		routes[path] = mux
	}
	return application.Component{Descriptor: d, Handlers: routes,
		Initialize: func(ctx context.Context) error { _, err := s.db.ExecContext(ctx, schema); return err },
		Ready:      s.db.PingContext,
	}
}

func problem(w http.ResponseWriter, r *http.Request, err error) {
	status, message := 503, "Monthly billing is unavailable. Try again."
	switch {
	case errors.Is(err, foundation.ErrInvalid):
		status, message = 400, "Check the billing details and recipients."
	case errors.Is(err, foundation.ErrForbidden):
		status, message = 403, "You do not have access to this billing operation."
	case errors.Is(err, foundation.ErrNotFound):
		status, message = 404, "The billing resource was not found."
	case errors.Is(err, identityclient.ErrBillingZonityUnavailable):
		status, message = 404, "This Zonity is no longer available for new bills."
	case errors.Is(err, foundation.ErrConflict):
		status, message = 409, "Billing records changed or already exist. Refresh before trying again."
	case errors.Is(err, identityclient.ErrRosterTooLarge):
		status, message = 409, "This Zonity has more than 2,000 active members."
	}
	servicehealth.WriteHTTPProblem(w, r, status, message)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func readJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		servicehealth.WriteHTTPProblem(w, r, 415, "Send JSON content.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		servicehealth.WriteHTTPProblem(w, r, 413, "Billing request is too large.")
	} else {
		problem(w, r, foundation.ErrInvalid)
	}
	return false
}

var actorID = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,256}$`)

func actor(w http.ResponseWriter, r *http.Request, audience string) (string, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Header.Get("X-Appliance-Auth-Audience") != audience {
		problem(w, r, foundation.ErrForbidden)
		return "", false
	}
	id := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-User-ID"))
	if !actorID.MatchString(id) {
		servicehealth.WriteHTTPProblem(w, r, 401, "Sign in first.")
		return "", false
	}
	return id, true
}

func methodNotAllowed(w http.ResponseWriter, r *http.Request, allow string) {
	w.Header().Set("Allow", allow)
	servicehealth.WriteHTTPProblem(w, r, 405, "Method not allowed.")
}

type providerView struct {
	Zonities  []Zonity `json:"zonities"`
	CanRecord bool     `json:"can_record"`
	Preview
}

func (s *Service) provider(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r, "provider")
	if !ok {
		return
	}
	ctx := r.Context()
	provider := r.URL.Query().Get("provider_id")
	access, err := s.policy.ResolveProviderAccess(ctx, user, provider)
	if err != nil {
		problem(w, r, err)
		return
	}
	if access.Type() != foundation.InternalProvider {
		problem(w, r, foundation.ErrForbidden)
		return
	}
	scope := Scope{Account: access.OperatorAccountID, Provider: access.ProviderID, ManagedZonities: access.ManagedZonities}
	ctx = foundation.WithOperatorAccount(ctx, scope.Account)
	switch r.Method {
	case http.MethodGet:
		zones, err := s.zonities(ctx, scope)
		if err != nil {
			problem(w, r, err)
			return
		}
		out := providerView{Zonities: zones, CanRecord: access.CanFulfill(), Preview: Preview{Recipients: []Recipient{}, Bills: []Bill{}}}
		zone, month := r.URL.Query().Get("zonity_id"), r.URL.Query().Get("month")
		if zone != "" || month != "" {
			out.Preview, err = s.Preview(ctx, scope, zone, month, access.CanManage())
			if err != nil {
				problem(w, r, err)
				return
			}
		}
		writeJSON(w, out)
	case http.MethodPost:
		if !access.CanManage() {
			problem(w, r, foundation.ErrForbidden)
			return
		}
		var in IssueInput
		if !readJSON(w, r, &in) {
			return
		}
		if err := s.Issue(ctx, scope, user, access.Name, in); err != nil {
			problem(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPatch:
		if !access.CanFulfill() {
			problem(w, r, foundation.ErrForbidden)
			return
		}
		var in struct {
			ID        int64  `json:"bill_id"`
			Reference string `json:"payment_reference"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		if err := s.RecordPayment(ctx, scope, user, in.ID, in.Reference); err != nil {
			problem(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w, r, "GET, POST, PATCH")
	}
}

type customerView struct {
	Bills []Bill `json:"bills"`
	Next  int64  `json:"next_cursor,omitempty"`
	Due   int    `json:"due_count"`
}

func (s *Service) customer(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r, "customer")
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w, r, "GET")
		return
	}
	ctx := r.Context()
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		problem(w, r, foundation.ErrForbidden)
		return
	}
	var cursor int64
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 1 {
			problem(w, r, foundation.ErrInvalid)
			return
		}
		cursor = value
	}
	out := customerView{}
	var err error
	out.Bills, err = s.bills(ctx, `WHERE r.account_id=$1 AND r.user_id=$2 AND ($3::bigint=0 OR r.id<$3) ORDER BY r.id DESC LIMIT 31`, false, account, user, cursor)
	if err != nil {
		problem(w, r, err)
		return
	}
	if len(out.Bills) > 30 {
		out.Bills = out.Bills[:30]
		out.Next = out.Bills[29].ID
	}
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM monthly_fee_bills WHERE account_id=$1 AND user_id=$2 AND paid_at IS NULL`, account, user).Scan(&out.Due)
	if err != nil {
		problem(w, r, err)
		return
	}
	writeJSON(w, out)
}

//go:build integration

package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type overviewDirectory struct {
	calls, lookups int
	err            error
	wrongAccount   bool
}

func (d *overviewDirectory) Resolve(_ context.Context, _ string, id string) (foundation.ProviderAccess, error) {
	d.lookups++
	return foundation.ProviderAccess{ProviderID: id, OperatorAccountID: "operator-a", Name: "Fixture", Active: true}, nil
}
func (d *overviewDirectory) Statistics(_ context.Context, account string) (foundation.ProviderStatistics, error) {
	d.calls++
	if d.wrongAccount {
		account = "operator-b"
	}
	return foundation.ProviderStatistics{OperatorAccountID: account, ProviderCount: 23}, d.err
}

type ownerQueryTrace struct {
	mu            sync.Mutex
	selects, rows int
}

func (q *ownerQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(data.SQL)), "SELECT") {
		q.selects++
	}
	return ctx
}
func (q *ownerQueryTrace) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if data.CommandTag.Select() {
		q.rows += int(data.CommandTag.RowsAffected())
	}
}
func tracedOwnerDB(t *testing.T, db *sql.DB) (*sql.DB, *ownerQueryTrace) {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var config *pgx.ConnConfig
	err = conn.Raw(func(raw any) error { config = raw.(*stdlib.Conn).Conn().Config(); return nil })
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	trace := &ownerQueryTrace{}
	config.Tracer = trace
	traced := stdlib.OpenDB(*config)
	t.Cleanup(func() { _ = traced.Close() })
	return traced, trace
}

func TestOperatorOverviewOwnerQueryBudget(t *testing.T) {
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("required Postgres tool %s: %v", name, err)
		}
	}
	cluster := testdb.Start(t)
	for _, size := range []int{0, 3, 257} {
		t.Run(fmt.Sprintf("pending-%d", size), func(t *testing.T) {
			db := cluster.Open(t, "")
			if err := foundation.EnsureSchema(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,provider_type,enabled) VALUES('operator-a','water-can','external',true),('operator-a','common-fund','external',false),('operator-b','common-fund','external',true),('operator-b','monthly-fee','internal',true)`); err != nil {
				t.Fatal(err)
			}
			// Other-account rows, decided requests and old history must not enter counts.
			for _, account := range []string{"operator-a", "operator-b"} {
				n := size
				if account == "operator-b" {
					n = 19
				}
				if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_access_requests(id,provider_id,operator_account_id,catalog_slug,requested_by,requested_at)
    SELECT md5('request:'||$1||':'||i),md5('provider:'||$1||':'||i),$1,'water-can',$3,'2026-12-01'::timestamptz+i*interval '1 second' FROM generate_series(1,$2::integer) i`, account, n, contractActor); err != nil {
					t.Fatal(err)
				}
				if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_participations(provider_id,operator_account_id,catalog_slug,current_request_id) SELECT provider_id,operator_account_id,catalog_slug,id FROM offering_access_requests WHERE operator_account_id=$1`, account); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_access_requests(id,provider_id,operator_account_id,catalog_slug,requested_by,status) VALUES(md5('history'),md5('old-provider'),'operator-a','common-fund',$1,'rejected'),(md5('approved'),md5('approved-provider'),'operator-a','common-fund',$1,'approved')`, contractActor); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_participations(provider_id,operator_account_id,catalog_slug,current_request_id,enabled) VALUES(md5('approved-provider'),'operator-a','common-fund',md5('approved'),true)`); err != nil {
				t.Fatal(err)
			}
			traced, trace := tracedOwnerDB(t, db)
			directory := &overviewDirectory{}
			store, err := foundation.NewPostgresStore(traced, directory, nil)
			if err != nil {
				t.Fatal(err)
			}
			h, err := NewFoundation(Handler{Catalog: store, Participation: store})
			if err != nil {
				t.Fatal(err)
			}
			request := func(account, audience, actor, method string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "/api/operator/v1/overview?operator_account_id=operator-b&limit=100", nil)
				r.Header.Set("X-Appliance-Operator-Account-ID", account)
				r.Header.Set("X-Appliance-Auth-Audience", audience)
				r.Header.Set("X-Appliance-Operator-User-ID", actor)
				r.Header.Set("X-Appliance-Scopes", "providers.manage")
				if method != "GET" {
					w := httptest.NewRecorder()
					h.ServeHTTP(w, r)
					return w
				}
				return testdb.TraceHTTP(t, h, r)
			}
			cursor, pages, payload, scanned := "", 0, 0, 0
			for {
				r := httptest.NewRequest("GET", "/api/operator/v1/offering-access-requests?status=pending&limit=100&cursor="+url.QueryEscape(cursor), nil)
				r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
				r.Header.Set("X-Appliance-Auth-Audience", "operator")
				r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
				r.Header.Set("X-Appliance-Scopes", "providers.manage")
				w := testdb.TraceHTTP(t, h, r)
				if w.Code != 200 {
					t.Fatalf("legacy pages: %d %s", w.Code, w.Body)
				}
				var page foundation.RequestPage
				if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				pages++
				payload += w.Body.Len()
				scanned += len(page.Requests)
				cursor = page.NextCursor
				if cursor == "" {
					break
				}
			}
			if scanned != size || directory.lookups != size {
				t.Fatalf("legacy scope/budget: rows=%d lookups=%d", scanned, directory.lookups)
			}
			t.Logf("legacy scan pending=%d pages=%d SQL selects=%d returned rows=%d provider lookups=%d payload bytes=%d", size, pages, trace.selects, trace.rows, directory.lookups, payload)
			trace.selects, trace.rows, directory.lookups = 0, 0, 0
			w := request("operator-a", "operator", contractActor, "GET")
			if w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			var result foundation.OperatorOverview
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			expected := min(size, foundation.RecentPendingLimit)
			if result.PendingRequestCount != int64(size) || result.EnabledOfferingCount != 1 || len(result.RecentPendingRequests) != expected || !result.ProviderStatisticsAvailable || result.ProviderCount == nil || *result.ProviderCount != 23 {
				t.Fatalf("projection: %+v", result)
			}
			if trace.selects != 2 || trace.rows != 1+expected || directory.calls != 1 || directory.lookups != 0 {
				t.Fatalf("budget: selects=%d rows=%d stats=%d lookups=%d", trace.selects, trace.rows, directory.calls, directory.lookups)
			}
			if w.Body.Len() > 24<<10 {
				t.Fatalf("unbounded payload: %d", w.Body.Len())
			}
			for i, item := range result.RecentPendingRequests {
				if item.OperatorAccountID != "operator-a" || item.Status != "pending" || !item.Current || item.ProviderName != "" || len(item.AuthorizedActions) != 0 {
					t.Fatal(item)
				}
				if i > 0 && !result.RecentPendingRequests[i-1].RequestedAt.After(item.RequestedAt) {
					t.Fatal("recent work not descending")
				}
			}
			t.Logf("pending=%d SQL selects=2 returned rows=%d provider calls=1 payload bytes=%d", size, trace.rows, w.Body.Len())
			// Independent owner failure and mismatched owner data remain explicitly unknown.
			directory.err = errors.New("private dependency error")
			w = request("operator-a", "operator", contractActor, "GET")
			if w.Code != 200 || strings.Contains(w.Body.String(), "private dependency") {
				t.Fatal(w)
			}
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.ProviderStatisticsAvailable || result.ProviderCount != nil || result.PendingRequestCount != int64(size) {
				t.Fatal(result)
			}
			directory.err = nil
			directory.wrongAccount = true
			w = request("operator-a", "operator", contractActor, "GET")
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.ProviderStatisticsAvailable || result.ProviderCount != nil {
				t.Fatal("cross-account statistics accepted")
			}
			directory.wrongAccount = false
			w = request("operator-b", "operator", contractActor, "GET")
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.PendingRequestCount != 19 || result.EnabledOfferingCount != 2 {
				t.Fatal("account isolation", result)
			}
			before := trace.selects
			for _, tt := range []struct {
				name, account, audience, actor, method string
				status                                 int
			}{{"missing account", "", "operator", contractActor, "GET", 403}, {"wrong audience", "operator-a", "provider", contractActor, "GET", 403}, {"missing actor", "operator-a", "operator", "", "GET", 401}, {"wrong method", "operator-a", "operator", contractActor, "POST", 405}} {
				t.Run(tt.name, func(t *testing.T) {
					w := request(tt.account, tt.audience, tt.actor, tt.method)
					if w.Code != tt.status {
						t.Fatalf("%d %s", w.Code, w.Body)
					}
				})
			}
			if trace.selects != before {
				t.Fatal("denied request reached SQL")
			}
			if _, err = db.ExecContext(t.Context(), `DROP TABLE offering_operator_catalog`); err != nil {
				t.Fatal(err)
			}
			if w = request("operator-a", "operator", contractActor, "GET"); w.Code != 503 {
				t.Fatal("foundation failure reported success", w)
			}
		})
	}
}

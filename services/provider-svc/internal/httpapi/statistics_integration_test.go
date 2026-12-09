//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/provider-svc/internal/provider"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type statisticsQueryTrace struct{ selects atomic.Int64 }

func (q *statisticsQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(data.SQL)), "SELECT") {
		q.selects.Add(1)
	}
	return ctx
}
func (*statisticsQueryTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestProviderStatisticsOwnerCount(t *testing.T) {
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("required Postgres tool %s: %v", name, err)
		}
	}
	cluster := testdb.Start(t)
	for _, size := range []int{0, 3, 257} {
		t.Run(fmt.Sprintf("providers-%d", size), func(t *testing.T) {
			db := cluster.Open(t, "")
			if err := provider.EnsureSchema(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), `INSERT INTO provider_providers(id,operator_account_id,name) SELECT md5('provider:'||i),'operator-a','Fixture' FROM generate_series(1,$1::integer) i`, size); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), `INSERT INTO provider_providers(id,operator_account_id,name,active) VALUES(md5('inactive'),'operator-a','Inactive',false),(md5('other'),'operator-b','Other account',true)`); err != nil {
				t.Fatal(err)
			}
			conn, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var config *pgx.ConnConfig
			if err = conn.Raw(func(raw any) error { config = raw.(*stdlib.Conn).Conn().Config(); return nil }); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			trace := &statisticsQueryTrace{}
			config.Tracer = trace
			traced := stdlib.OpenDB(*config)
			t.Cleanup(func() { _ = traced.Close() })
			store, err := provider.NewPostgresStore(traced)
			if err != nil {
				t.Fatal(err)
			}
			secret := strings.Repeat("s", 48)
			h, err := New(Handler{Store: store, InternalAuth: secret})
			if err != nil {
				t.Fatal(err)
			}
			request := func(method, query, auth string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "/internal/v1/provider-statistics"+query, nil)
				r.Header.Set("X-Appliance-Internal-Auth", auth)
				r.Header.Set("X-Appliance-Auth-Audience", "operator")
				r.Header.Set("X-Appliance-Scopes", "providers.manage")
				r.Header.Set("X-Appliance-Operator-Account-ID", "operator-b")
				if method != "GET" {
					w := httptest.NewRecorder()
					h.ServeHTTP(w, r)
					return w
				}
				return testdb.TraceHTTP(t, h, r)
			}
			w := request("GET", "?operator_account_id=operator-a", secret)
			if w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			var result provider.Statistics
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.ProviderCount != int64(size) || result.OperatorAccountID != "operator-a" || trace.selects.Load() != 1 {
				t.Fatalf("result=%+v queries=%d", result, trace.selects.Load())
			}
			if w.Body.Len() > 128 {
				t.Fatal("unbounded statistics payload")
			}
			t.Logf("providers=%d SQL selects=1 returned rows=1 payload bytes=%d", size, w.Body.Len())
			w = request("GET", "?operator_account_id=operator-b", secret)
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || result.ProviderCount != 1 {
				t.Fatal(result, w)
			}
			before := trace.selects.Load()
			for _, tt := range []struct {
				name, method, query, auth string
				want                      int
			}{{"no credential", "GET", "?operator_account_id=operator-a", "", 403}, {"wrong credential", "GET", "?operator_account_id=operator-a", strings.Repeat("x", 48), 403}, {"method", "POST", "?operator_account_id=operator-a", secret, 405}, {"absent account", "GET", "", secret, 400}, {"invalid account", "GET", "?operator_account_id=invalid/account", secret, 403}, {"repeated account", "GET", "?operator_account_id=operator-a&operator_account_id=operator-b", secret, 400}} {
				t.Run(tt.name, func(t *testing.T) {
					if w := request(tt.method, tt.query, tt.auth); w.Code != tt.want {
						t.Fatalf("%d %s", w.Code, w.Body)
					}
				})
			}
			if trace.selects.Load() != before {
				t.Fatal("unauthorized or invalid count reached SQL")
			}
			if _, err = db.ExecContext(t.Context(), `DROP TABLE provider_providers CASCADE`); err != nil {
				t.Fatal(err)
			}
			if w = request("GET", "?operator_account_id=operator-a", secret); w.Code != 503 || strings.Contains(w.Body.String(), "provider_providers") {
				t.Fatal(w)
			}
		})
	}
}

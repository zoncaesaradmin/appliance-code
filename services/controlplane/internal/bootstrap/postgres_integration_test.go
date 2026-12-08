//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/authz"
	"appliance-code/services/controlplane/internal/bootstrap"
	"appliance-code/services/controlplane/internal/httpapi"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
)

func TestPostgresBootstrapAndOperatorHTTPBoundary(t *testing.T) {
	raw := testdb.Start(t).Open(t, "")
	var socket, schema string
	if err := raw.QueryRow(`SELECT current_setting('unix_socket_directories'),current_schema()`).Scan(&socket, &schema); err != nil {
		t.Fatal(err)
	}
	db, err := sqlstore.OpenPostgres(t.Context(), "host="+socket+" user=postgres dbname=postgres sslmode=disable search_path="+schema, 8, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.EnsureSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	users := sqlstore.NewOperatorUserStore(db)
	accounts := sqlstore.NewOperatorAccountStore(db)
	roleStore := sqlstore.NewRoleStore(db)
	if err := roles.Seed(t.Context(), roleStore); err != nil {
		t.Fatal(err)
	}
	material, err := keys.LoadOrGenerate(filepath.Join(t.TempDir(), "keys"))
	if err != nil {
		t.Fatal(err)
	}
	recorder := audit.NewRecorder(sqlstore.NewAuditStore(db))
	sessionsStore := sqlstore.NewSessionStore(db)
	throttle := sqlstore.NewThrottleStore(db)
	ops := operators.NewService(db, users, accounts, roleStore, sqlstore.NewTokenStore(db), sessionsStore, throttle, recorder, material)
	sessions := authn.NewSessionService(db, users, sessionsStore, throttle, recorder, material, "https://fixture.local", "appliance-api")
	const password = "fixture-bootstrap-password-123"
	admin, err := bootstrap.Init(t.Context(), db, users, accounts, roleStore, ops, "admin", password, "Admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.GetForUser(t.Context(), admin.AdminUserID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatal("bootstrap administrator gained operator membership", err)
	}
	if _, err := bootstrap.Init(t.Context(), db, users, accounts, roleStore, ops, "another", password, "Another"); !errors.Is(err, bootstrap.ErrAlreadyInitialized) {
		t.Fatal("bootstrap did not refuse replay", err)
	}
	account, err := accounts.Get(t.Context(), storage.DefaultOperatorAccountID)
	if err != nil || account.CreatedByUserID != admin.AdminUserID {
		t.Fatal("missing default account/creator", err)
	}
	roleService := roles.NewService(db, roleStore, users, recorder)
	auth := &httpapi.AuthHandlers{Sessions: sessions, Operators: ops, Roles: roleService, OperatorUserStore: users, OperatorAccountStore: accounts}
	authDeps := httpapi.AuthDeps{Sessions: sessions, Authz: authz.NewService(roleStore), Operators: ops, Roles: roleService, OperatorAccounts: accounts}
	operatorHTTP := &httpapi.OperatorHandlers{Operators: ops, Roles: roleService}
	// Owner-handler tests: these are production handlers and middleware,
	// not a replacement for the production router or installed ingress checks.
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/login", auth.Login)
	mux.HandleFunc("POST /api/v1/operator/auth/login", auth.OperatorLogin)
	mux.Handle("POST /api/v1/operators", httpapi.RequireAuth(authDeps)(httpapi.RequirePermission(roles.PermOperatorsCreate)(http.HandlerFunc(operatorHTTP.Create))))
	mux.Handle("GET /api/v1/auth/session", httpapi.RequireAuth(authDeps)(http.HandlerFunc(auth.Session)))
	call := func(method, path, token, body string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := testdb.TraceHTTP(t, mux, req).Result()
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, res.StatusCode, want, data)
		}
		var result map[string]any
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	login := `{"username":"admin","password":"` + password + `"}`
	call("POST", "/api/v1/operator/auth/login", "", login, 401)
	adminLogin := call("POST", "/api/v1/auth/login", "", login, 200)
	token := adminLogin["accessToken"].(string)
	call("POST", "/api/v1/operators", "", `{"username":"op1","password":"`+password+`"}`, 401)
	created := call("POST", "/api/v1/operators", token, `{"username":"op1","password":"`+password+`"}`, 201)
	member, err := accounts.GetForUser(t.Context(), created["id"].(string))
	if err != nil || member.ID != account.ID {
		t.Fatal("operator not linked to bootstrapped account", err)
	}
	operatorLogin := call("POST", "/api/v1/operator/auth/login", "", `{"username":"op1","password":"`+password+`"}`, 200)
	call("GET", "/api/v1/auth/session", operatorLogin["accessToken"].(string), "", 200)
	call("POST", "/api/v1/operators", operatorLogin["accessToken"].(string), `{"username":"forbidden","password":"`+password+`"}`, 403)
	plain, err := ops.Create(t.Context(), systemActor(), "plain", "Plain", password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.GetForUser(t.Context(), plain.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatal("ordinary user became operator", err)
	}
	call("POST", "/api/v1/operator/auth/login", "", `{"username":"plain","password":"`+password+`"}`, 401)
}

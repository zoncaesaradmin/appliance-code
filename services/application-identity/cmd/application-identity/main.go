// application-identity exposes application onboarding and domain APIs. Its
// authentication routes are a thin proxy to the configured Auth Service.
package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/services/application-identity/internal/identity"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var buildVersion = "development"

const schemaSQL = `
CREATE TABLE IF NOT EXISTS identity_channel_subjects (id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), channel_id text NOT NULL REFERENCES identity_channels (id), external_subject_key bytea NOT NULL CHECK (octet_length(external_subject_key) = 32), user_id text REFERENCES identity_users (id), status text NOT NULL CHECK (status IN ('pending', 'linked', 'blocked')), created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, UNIQUE (channel_id, external_subject_key));
CREATE INDEX IF NOT EXISTS identity_channel_subjects_user_idx ON identity_channel_subjects (user_id);
CREATE TABLE IF NOT EXISTS identity_zones (id text PRIMARY KEY, operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), zone_type text NOT NULL DEFAULT 'residential' CHECK (zone_type IN ('residential', 'commercial')), join_radius_m integer NOT NULL DEFAULT 1000 CHECK (join_radius_m BETWEEN 1 AND 10000), created_at timestamptz NOT NULL);
CREATE INDEX IF NOT EXISTS identity_zones_operator_account_idx ON identity_zones (operator_account_id);
CREATE TABLE IF NOT EXISTS identity_discovery_links (token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32), user_id text NOT NULL REFERENCES identity_users (id), operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), channel_id text NOT NULL REFERENCES identity_channels (id), audience text NOT NULL, expires_at timestamptz NOT NULL, used_at timestamptz, created_at timestamptz NOT NULL);
CREATE INDEX IF NOT EXISTS identity_discovery_links_expiry_idx ON identity_discovery_links (expires_at);
CREATE TABLE IF NOT EXISTS identity_zone_join_requests (user_id text NOT NULL REFERENCES identity_users (id), operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), zone_id text NOT NULL REFERENCES identity_zones (id), status text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')), approval_mode text NOT NULL CHECK (approval_mode IN ('admin_review', 'auto_no_admin')), approved_at timestamptz, approved_by_user_id text REFERENCES identity_users (id), requested_at timestamptz NOT NULL, PRIMARY KEY (user_id, operator_account_id, zone_id));
CREATE INDEX IF NOT EXISTS identity_zone_join_requests_operator_account_status_idx ON identity_zone_join_requests (operator_account_id, status);
ALTER TABLE identity_zone_join_requests
    ADD COLUMN IF NOT EXISTS join_latitude double precision CHECK (join_latitude BETWEEN -90 AND 90),
    ADD COLUMN IF NOT EXISTS join_longitude double precision CHECK (join_longitude BETWEEN -180 AND 180),
    ADD COLUMN IF NOT EXISTS membership_type text CHECK (membership_type IN ('resident', 'non_resident'));
CREATE TABLE IF NOT EXISTS identity_zone_admins (user_id text NOT NULL REFERENCES identity_users (id), operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), zone_id text NOT NULL REFERENCES identity_zones (id), status text NOT NULL CHECK (status IN ('active', 'revoked')), assigned_at timestamptz NOT NULL, PRIMARY KEY (user_id, operator_account_id, zone_id));
CREATE INDEX IF NOT EXISTS identity_zone_admins_zone_status_idx ON identity_zone_admins (zone_id, status);
CREATE TABLE IF NOT EXISTS identity_zone_memberships (user_id text NOT NULL REFERENCES identity_users (id), operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), zone_id text NOT NULL REFERENCES identity_zones (id), status text NOT NULL CHECK (status IN ('active', 'revoked')), joined_at timestamptz NOT NULL, PRIMARY KEY (user_id, operator_account_id, zone_id));
CREATE INDEX IF NOT EXISTS identity_zone_memberships_zone_status_idx ON identity_zone_memberships (zone_id, status);
ALTER TABLE identity_zone_memberships
    ADD COLUMN IF NOT EXISTS membership_type text CHECK (membership_type IN ('resident', 'non_resident'));
CREATE UNIQUE INDEX IF NOT EXISTS identity_zone_memberships_active_type_idx
    ON identity_zone_memberships (user_id, membership_type)
    WHERE status = 'active' AND membership_type IN ('resident', 'non_resident');
CREATE UNIQUE INDEX IF NOT EXISTS identity_zone_memberships_active_typed_zone_idx
    ON identity_zone_memberships (user_id, zone_id)
    WHERE status = 'active' AND membership_type IS NOT NULL;
ALTER TABLE identity_zone_memberships ADD COLUMN IF NOT EXISTS unit_id text;
CREATE TABLE IF NOT EXISTS identity_unit_directories (
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts(id),
    zone_id text NOT NULL REFERENCES identity_zones(id), directory jsonb NOT NULL,
    PRIMARY KEY (operator_account_id, zone_id)
);
CREATE TABLE IF NOT EXISTS identity_unit_directory_audit (
    operator_account_id text NOT NULL, zone_id text NOT NULL, revision bigint NOT NULL,
    audience text NOT NULL, actor_id text NOT NULL, changed_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (operator_account_id, zone_id, revision),
    FOREIGN KEY (operator_account_id, zone_id) REFERENCES identity_unit_directories(operator_account_id, zone_id)
);
CREATE TABLE IF NOT EXISTS identity_unit_reports (
    id text PRIMARY KEY,
    operator_account_id text NOT NULL, zone_id text NOT NULL,
    user_id text NOT NULL REFERENCES identity_users(id),
    prefix text NOT NULL, suffix text NOT NULL,
    prefix_key text NOT NULL, suffix_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(), resolved_at timestamptz,
    resolved_by text, resolved_revision bigint,
    UNIQUE (operator_account_id,zone_id,user_id,prefix_key,suffix_key),
    FOREIGN KEY (operator_account_id,zone_id) REFERENCES identity_unit_directories(operator_account_id,zone_id)
);
CREATE INDEX IF NOT EXISTS identity_unit_reports_pending_idx ON identity_unit_reports(operator_account_id,zone_id) WHERE resolved_at IS NULL;
CREATE TABLE IF NOT EXISTS identity_zone_creation_requests (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id text NOT NULL REFERENCES identity_users (id), operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), requested_name text NOT NULL CHECK (char_length(requested_name) BETWEEN 2 AND 100), status text NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected')), requested_at timestamptz NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS identity_zone_creation_requests_user_name_idx ON identity_zone_creation_requests (user_id, operator_account_id, requested_name);
CREATE INDEX IF NOT EXISTS identity_zone_creation_requests_operator_account_status_idx ON identity_zone_creation_requests (operator_account_id, status);
CREATE TABLE IF NOT EXISTS identity_request_attempts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, bucket_key bytea NOT NULL CHECK (octet_length(bucket_key) = 32), created_at timestamptz NOT NULL);
CREATE INDEX IF NOT EXISTS identity_request_attempts_bucket_time_idx ON identity_request_attempts (bucket_key, created_at);
CREATE INDEX IF NOT EXISTS identity_request_attempts_time_idx ON identity_request_attempts (created_at);
CREATE TABLE IF NOT EXISTS identity_channel_contexts (operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id), channel_id text NOT NULL REFERENCES identity_channels (id), subject_id text NOT NULL REFERENCES identity_channel_subjects (id), user_id text NOT NULL REFERENCES identity_users (id), state text NOT NULL, latitude double precision, longitude double precision, candidate_zone_ids jsonb NOT NULL DEFAULT '[]'::jsonb, expires_at timestamptz NOT NULL, last_event_id text NOT NULL DEFAULT '', created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, PRIMARY KEY (operator_account_id, channel_id, subject_id));
CREATE INDEX IF NOT EXISTS identity_channel_contexts_expiry_idx ON identity_channel_contexts (expires_at);
ALTER TABLE identity_channel_contexts ADD COLUMN IF NOT EXISTS selected_zone_id text;
CREATE TABLE IF NOT EXISTS identity_channel_interactions (channel_id text NOT NULL REFERENCES identity_channels (id), event_id text NOT NULL, response jsonb NOT NULL, created_at timestamptz NOT NULL, PRIMARY KEY (channel_id, event_id));
INSERT INTO identity_operator_accounts (id, display_name, status, created_at) VALUES ('default-operator-account', 'Default operator account', 'active', CURRENT_TIMESTAMP) ON CONFLICT (id) DO NOTHING;
`

type config struct {
	environment, address, databaseURL, origin, providerOrigin, authServiceURL, geoServiceURL string
	providerInternalKey                                                                      string
	rateKey, internalKey                                                                     []byte
	proxies                                                                                  []netip.Prefix
	providerApps                                                                             zonappgrant.Bindings
}

func loadConfig(get func(string) string) (config, error) {
	c := config{environment: get("APPLICATION_IDENTITY_ENV"), address: get("APPLICATION_IDENTITY_LISTEN_ADDR"), databaseURL: get("APPLICATION_IDENTITY_DATABASE_URL"), origin: get("APPLICATION_IDENTITY_ORIGIN"), providerOrigin: strings.TrimSpace(get("APPLICATION_IDENTITY_PROVIDER_ORIGIN")), authServiceURL: strings.TrimSpace(get("APPLICATION_IDENTITY_AUTH_SERVICE_URL")), geoServiceURL: strings.TrimSpace(get("APPLICATION_IDENTITY_GEO_URL"))}
	bindings, err := zonappgrant.ParseBindings(get("ZONAPP_PROVIDER_BINDINGS"))
	if err != nil {
		return config{}, err
	}
	c.providerApps = bindings
	if c.environment == "" {
		c.environment = "local"
	}
	if c.environment != "local" && c.environment != "test" && c.environment != "production" {
		return config{}, errors.New("APPLICATION_IDENTITY_ENV must be local, test, or production")
	}
	if c.address == "" {
		c.address = ":8080"
	}
	if c.authServiceURL == "" {
		return config{}, errors.New("APPLICATION_IDENTITY_AUTH_SERVICE_URL is required")
	}
	authURL, err := url.Parse(c.authServiceURL)
	if err != nil || (authURL.Scheme != "http" && authURL.Scheme != "https") || authURL.Host == "" || authURL.User != nil || authURL.Path != "" || authURL.RawQuery != "" || authURL.Fragment != "" {
		return config{}, errors.New("APPLICATION_IDENTITY_AUTH_SERVICE_URL must be an HTTP(S) origin without a path")
	}
	if c.databaseURL == "" {
		return config{}, errors.New("APPLICATION_IDENTITY_DATABASE_URL is required")
	}
	if c.geoServiceURL != "" {
		geoURL, err := url.Parse(c.geoServiceURL)
		if err != nil || (geoURL.Scheme != "http" && geoURL.Scheme != "https") || geoURL.Host == "" || geoURL.User != nil || geoURL.Path != "" || geoURL.RawQuery != "" || geoURL.Fragment != "" {
			return config{}, errors.New("APPLICATION_IDENTITY_GEO_URL must be an HTTP(S) origin without a path")
		}
	}
	u, err := url.Parse(c.origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return config{}, errors.New("APPLICATION_IDENTITY_ORIGIN must be an HTTPS origin without a path")
	}
	if c.providerOrigin != "" {
		provider, err := url.Parse(c.providerOrigin)
		if err != nil || provider.Scheme != "https" || provider.Host == "" || provider.User != nil || provider.Path != "" || provider.RawQuery != "" || provider.Fragment != "" {
			return config{}, errors.New("APPLICATION_IDENTITY_PROVIDER_ORIGIN must be an HTTPS origin without a path")
		}
	}
	entries := []struct {
		name string
		dst  *[]byte
	}{{"APPLICATION_IDENTITY_RATE_KEY", &c.rateKey}, {"APPLICATION_IDENTITY_INTERNAL_KEY", &c.internalKey}}
	for _, entry := range entries {
		decoded, err := base64.StdEncoding.DecodeString(get(entry.name))
		if err != nil || len(decoded) < 32 {
			return config{}, fmt.Errorf("%s must be base64-encoded and at least 32 bytes", entry.name)
		}
		*entry.dst = decoded
	}
	c.providerInternalKey = get("APPLICATION_IDENTITY_PROVIDER_INTERNAL_KEY")
	if c.providerInternalKey != "" && len(c.providerInternalKey) < 32 {
		return config{}, errors.New("APPLICATION_IDENTITY_PROVIDER_INTERNAL_KEY must be at least 32 bytes")
	}
	if subtle.ConstantTimeCompare(c.rateKey, c.internalKey) == 1 {
		return config{}, errors.New("identity internal key must be distinct from the rate key")
	}
	for _, raw := range strings.Split(get("APPLICATION_IDENTITY_TRUSTED_PROXIES"), ",") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || prefix.Bits() == 0 {
			return config{}, errors.New("APPLICATION_IDENTITY_TRUSTED_PROXIES contains an invalid or universal prefix")
		}
		c.proxies = append(c.proxies, prefix.Masked())
	}
	return c, nil
}

func main() {
	c, err := loadConfig(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	policy, err := approval.LoadFile(os.Getenv("ZON_APPROVAL_POLICY_PATH"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid approval policy configuration")
		os.Exit(1)
	}
	db, err := sql.Open("pgx", c.databaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open identity database")
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var initialized atomic.Bool
	router := newInitializingHandler()
	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if !initialized.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(checkCtx); err != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/", router)
	listener, err := net.Listen("tcp", c.address)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot bind HTTP listener")
		os.Exit(1)
	}
	server := &http.Server{Addr: c.address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	errCh := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()
	fmt.Fprintf(os.Stdout, "{\"level\":\"info\",\"service\":\"identity\",\"event\":\"service_started\",\"version\":%q,\"address\":%q,\"environment\":%q}\n", buildVersion, c.address, c.environment)
	if err := waitForSchema(ctx, db); err != nil {
		_ = server.Shutdown(context.Background())
		return
	}
	store, err := identity.NewPostgresStoreWithPolicy(db, c.rateKey, policy)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	authClient := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("auth service redirect rejected") }}
	service := identity.NewOnboardingService(store, c.origin, identity.HTTPPrincipalResolver{URL: c.authServiceURL, Client: authClient})
	service.SetWorkOrigin(c.providerOrigin)
	if c.geoServiceURL != "" {
		geoReader, geoErr := identity.NewHTTPGeoZoneReader(c.geoServiceURL, c.internalKey, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("Geo service redirect rejected") }})
		if geoErr != nil {
			fmt.Fprintln(os.Stderr, geoErr)
			os.Exit(1)
		}
		service.SetGeoZoneReader(geoReader)
	}
	limiter, err := identity.NewPostgresRequestLimiter(db, c.rateKey, 10*time.Minute, map[string]int{"/api/app/v1/auth/otp/challenges": 20, "/api/app/v1/auth/otp/verify": 50, "/api/app/v1/onboarding/nearby": 60, "/api/app/v1/onboarding/join": 20, "/api/app/v1/onboarding/zone-requests": 10})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	clientKey, err := identity.TrustedClientKey(c.proxies)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	auth := identity.HTTPHandler{Service: service, Limiter: limiter, ClientKey: clientKey, AllowedOrigin: c.origin, ProviderAllowedOrigin: c.providerOrigin, InternalKey: c.internalKey, ProviderInternalKey: c.providerInternalKey, ProviderApps: c.providerApps, AuthServiceURL: c.authServiceURL, AuthClient: authClient}
	router.Set(auth)
	initialized.Store(true)
	fmt.Fprintln(os.Stdout, "{\"level\":\"info\",\"service\":\"identity\",\"event\":\"database_ready\",\"message\":\"identity database ready\"}")
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	case err := <-errCh:
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func ensureSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:identity-schema', 0));`+"\n"+schemaSQL+identity.WorkSchema)
	return err
}

func waitForSchema(ctx context.Context, db *sql.DB) error {
	return (servicehealth.RetryPolicy{
		InitialDelay:   time.Second,
		MaxDelay:       30 * time.Second,
		AttemptTimeout: 5 * time.Second,
	}).Wait(ctx, func(ctx context.Context) error {
		return ensureSchema(ctx, db)
	}, func(err error, retryIn time.Duration) {
		fmt.Fprintf(os.Stderr, "{\"level\":\"warn\",\"service\":\"identity\",\"event\":\"database_unavailable\",\"retry_in\":%q,\"error\":%q}\n", retryIn.String(), err.Error())
	})
}

type initializingHandler struct{ current atomic.Value }

func newInitializingHandler() *initializingHandler {
	h := &initializingHandler{}
	h.current.Store(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
	}))
	return h
}

func (h *initializingHandler) Set(next http.Handler) {
	h.current.Store(http.HandlerFunc(next.ServeHTTP))
}

func (h *initializingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.current.Load().(http.HandlerFunc).ServeHTTP(w, r)
}

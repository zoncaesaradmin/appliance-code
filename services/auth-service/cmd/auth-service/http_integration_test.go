//go:build integration

package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
)

func TestPrivatePostgresHTTPAuthentication(t *testing.T) {
	cluster := testdb.Start(t)
	for _, flow := range []authFlow{{PathPrefix: "/api/provider/v1/auth/", ChannelID: providerChannelID, Audience: "provider", CookieName: providerSessionCookieName, Origin: "https://provider.fixture"}, {PathPrefix: "/api/app/v1/auth/", ChannelID: appChannelID, Audience: "customer", CookieName: appSessionCookieName, Origin: "https://app.fixture"}} {
		t.Run(flow.Audience, func(t *testing.T) {
			db := cluster.Open(t, "")
			// Two replicas may initialize on a fresh database at the same time.
			startup := make(chan error, 2)
			for i := 0; i < 2; i++ {
				go func() { startup <- waitAuthSchema(t.Context(), db) }()
			}
			for i := 0; i < 2; i++ {
				if err := <-startup; err != nil {
					t.Fatal(err)
				}
			}
			inbox := newLocalInbox()
			ready := new(atomic.Bool)
			ready.Store(true)
			h := authHandler{store: newAuthStore(db, []byte(strings.Repeat("r", 32))), sender: localSender{inbox: inbox}, otpKey: []byte(strings.Repeat("o", 32)), origin: "https://app.fixture", providerOrigin: "https://provider.fixture", ready: ready, inbox: inbox, deliveryChannels: []string{"whatsapp"}, providerDeliveryChannels: []string{"whatsapp"}}
			call := func(method, path, origin, body string, cookie *http.Cookie, want int) (*http.Response, []byte) {
				t.Helper()
				req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(t.Context())
				req.Header.Set("Origin", origin)
				req.Header.Set("Content-Type", "application/json")
				if cookie != nil {
					req.AddCookie(cookie)
				}
				res := testdb.TraceHTTP(t, h, req).Result()
				defer res.Body.Close()
				data, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatal(err)
				}
				if res.StatusCode != want {
					t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, res.StatusCode, want, data)
				}
				return res, data
			}
			prefix := flow.PathPrefix
			call("GET", prefix+"capabilities", "", "", nil, 200)
			call("GET", prefix+"session", "", "", nil, 401)
			call("GET", "/internal/v1/auth/principal", "", "", nil, 401)
			call("POST", prefix+"otp/challenges", "https://wrong.fixture", `{"phone":"+19999990001"}`, nil, 403)
			_, data := call("POST", prefix+"otp/challenges", flow.Origin, `{"phone":"+19999990001"}`, nil, 201)
			var challenge struct {
				ID string `json:"challenge_id"`
			}
			if err := json.Unmarshal(data, &challenge); err != nil {
				t.Fatal(err)
			}
			code, err := inbox.take("+19999990001")
			if err != nil {
				t.Fatal(err)
			}
			payload := `{"challenge_id":"` + challenge.ID + `","code":"` + code + `"}`
			// Simulate loss of the issuing replica: the other HTTP handler gets
			// only the shared database and keys, without its local OTP inbox.
			h.store = newAuthStore(db, []byte(strings.Repeat("r", 32)))
			h.inbox = newLocalInbox()
			h.sender = localSender{inbox: h.inbox}
			other := appFlow(h)
			if flow.Audience == "customer" {
				other = providerFlow(h)
			}
			call("POST", other.PathPrefix+"otp/verify", other.Origin, payload, nil, 401)
			res, _ := call("POST", prefix+"otp/verify", flow.Origin, payload, nil, 200)
			var session *http.Cookie
			for _, c := range res.Cookies() {
				if c.Name == flow.CookieName {
					session = c
				}
			}
			if session == nil || !session.Secure || !session.HttpOnly {
				t.Fatal("missing protected provider cookie")
			}
			call("POST", prefix+"otp/verify", flow.Origin, payload, nil, 401)
			call("GET", prefix+"session", "", "", session, 200)
			_, principalData := call("GET", "/internal/v1/auth/principal", "", "", session, 200)
			var principal struct {
				Audience  string `json:"audience"`
				ChannelID string `json:"channel_id"`
			}
			if err := json.Unmarshal(principalData, &principal); err != nil {
				t.Fatal(err)
			}
			if principal.Audience != flow.Audience || principal.ChannelID != flow.ChannelID {
				t.Fatal("wrong persisted principal scope", principal)
			}
			var users, sessions int
			if err := db.QueryRow(`SELECT COUNT(*) FROM identity_users`).Scan(&users); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM identity_sessions`).Scan(&sessions); err != nil {
				t.Fatal(err)
			}
			if users != 1 || sessions != 1 {
				t.Fatalf("OTP replay/wrong audience created extra data users=%d sessions=%d", users, sessions)
			}
			call("POST", prefix+"logout", "https://wrong.fixture", `{}`, session, 403)
			call("GET", prefix+"session", "", "", session, 200)
			call("POST", prefix+"logout", flow.Origin, `{}`, session, 200)
			call("GET", prefix+"session", "", "", session, 401)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			call("POST", prefix+"otp/challenges", flow.Origin, `{"phone":"+19999990002"}`, nil, 503)
			call("GET", prefix+"session", "", "", session, 503)
			call("GET", "/internal/v1/auth/principal", "", "", session, 503)
		})
	}
}

func TestVerifiedMobileSharesApplicationUserAcrossAudiences(t *testing.T) {
	db := testdb.Start(t).Open(t, authSchemaSQL)
	store := newAuthStore(db, []byte(strings.Repeat("r", 32)))
	now := time.Now()
	var userID, account string
	for _, flow := range []authFlow{appFlow(authHandler{}), providerFlow(authHandler{})} {
		id, err := newChallengeID()
		if err != nil {
			t.Fatal(err)
		}
		digest := createChallenge([]byte("fixture-key"), id, "123456")
		if err := store.createChallenge(t.Context(), id, "+19999990003", digest, now.Add(time.Minute), "fixture-client", flow.ChannelID, flow.Audience); err != nil {
			t.Fatal(err)
		}
		token, err := store.verify(t.Context(), id, digest, now, now.Add(time.Hour), flow.ChannelID, flow.Audience)
		if err != nil {
			t.Fatal(err)
		}
		principal, err := store.resolveSession(t.Context(), token, now)
		if err != nil || principal.UserID == "" || principal.OperatorAccountID == "" || !principal.matches(flow.ChannelID, flow.Audience) {
			t.Fatalf("unexpected %s session: %+v (%v)", flow.Audience, principal, err)
		}
		if userID != "" && (principal.UserID != userID || principal.OperatorAccountID != account) {
			t.Fatal("the same verified mobile resolved to a different application identity")
		}
		userID, account = principal.UserID, principal.OperatorAccountID
	}
}

func TestPrivatePostgresHTTPAudienceIsolation(t *testing.T) {
	cluster := testdb.Start(t)
	for _, tc := range []struct{ name, channel, audience, path, cookie string }{
		{"provider cannot become customer", providerChannelID, "provider", "/api/app/v1/auth/session", appSessionCookieName},
		{"customer cannot become provider", appChannelID, "customer", "/api/provider/v1/auth/session", providerSessionCookieName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := cluster.Open(t, authSchemaSQL)
			store := newAuthStore(db, []byte(strings.Repeat("r", 32)))
			id, err := newChallengeID()
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			digest := createChallenge([]byte("fixture-key"), id, "123456")
			if err := store.createChallenge(t.Context(), id, "+19999990003", digest, now.Add(time.Minute), "fixture-client", tc.channel, tc.audience); err != nil {
				t.Fatal(err)
			}
			token, err := store.verify(t.Context(), id, digest, now, now.Add(time.Hour), tc.channel, tc.audience)
			if err != nil {
				t.Fatal(err)
			}
			h := authHandler{store: store}
			wrongFlow := appFlow(h)
			ownFlow := providerFlow(h)
			if tc.audience == "customer" {
				wrongFlow = providerFlow(h)
				ownFlow = appFlow(h)
			}
			check := func(method, path, cookie, origin string, bearer bool, want int) []byte {
				t.Helper()
				r := httptest.NewRequest(method, path, nil)
				r.Header.Set("Origin", origin)
				r.Header.Set("X-Appliance-Auth-Audience", wrongFlow.Audience)
				r.Header.Set("X-Appliance-Operator-Account-ID", "forged-account")
				if cookie != "" {
					r.AddCookie(&http.Cookie{Name: cookie, Value: token})
				}
				if bearer {
					r.Header.Set("Authorization", "Bearer "+token)
				}
				response := testdb.TraceHTTP(t, h, r)
				if response.Code != want {
					t.Fatalf("%s %s audience=%s status=%d want=%d", method, path, tc.audience, response.Code, want)
				}
				return response.Body.Bytes()
			}
			for range 2 {
				check("GET", tc.path, tc.cookie, "", false, 401)
				check("GET", "/internal/v1/auth/principal", tc.cookie, "", false, 401)
			}
			principal := check("GET", "/internal/v1/auth/principal", "", "", true, 200)
			var scope struct {
				Audience  string `json:"audience"`
				ChannelID string `json:"channel_id"`
				Account   string `json:"operator_account_id"`
			}
			if err := json.Unmarshal(principal, &scope); err != nil {
				t.Fatal(err)
			}
			if scope.Audience != tc.audience || scope.ChannelID != tc.channel || scope.Account != "default-operator-account" {
				t.Fatal("bearer principal accepted forged scope", scope)
			}
			// A relabeled token cannot sign the real owner out. The normal logout
			// response remains idempotent and expires only its own cookie name.
			wrongFlow.Origin = "https://wrong-flow.fixture"
			ownFlow.Origin = "https://own-flow.fixture"
			h.origin = ownFlow.Origin
			h.providerOrigin = wrongFlow.Origin
			if tc.audience == "provider" {
				h.providerOrigin = ownFlow.Origin
				h.origin = wrongFlow.Origin
			}
			check("POST", wrongFlow.PathPrefix+"logout", tc.cookie, wrongFlow.Origin, false, 200)
			check("GET", ownFlow.PathPrefix+"session", ownFlow.CookieName, "", false, 200)
			check("POST", ownFlow.PathPrefix+"logout", ownFlow.CookieName, ownFlow.Origin, false, 200)
			for range 2 {
				check("GET", ownFlow.PathPrefix+"session", ownFlow.CookieName, "", false, 401)
				check("GET", "/internal/v1/auth/principal", "", "", true, 401)
			}
		})
	}
}

func TestPrivatePostgresSessionRegistration(t *testing.T) {
	cluster := testdb.Start(t)
	for _, tc := range []struct{ name, mutation string }{
		{"revoked", `UPDATE identity_sessions SET revoked_at=CURRENT_TIMESTAMP`},
		{"expired", `UPDATE identity_sessions SET expires_at=CURRENT_TIMESTAMP-interval '1 second',created_at=CURRENT_TIMESTAMP-interval '1 hour'`},
		{"wrong registered audience", `UPDATE identity_sessions SET audience='customer'`},
		{"wrong registered channel", `UPDATE identity_sessions SET channel_id='customer-web'`},
		{"channel disabled", `UPDATE identity_channels SET enabled=false WHERE id='provider-web'`},
		{"account suspended", `UPDATE identity_operator_accounts SET status='suspended'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := cluster.Open(t, authSchemaSQL)
			store := newAuthStore(db, []byte(strings.Repeat("r", 32)))
			id, err := newChallengeID()
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			digest := createChallenge([]byte("fixture-key"), id, "123456")
			if err := store.createChallenge(t.Context(), id, "+19999990004", digest, now.Add(time.Minute), "fixture-client", providerChannelID, "provider"); err != nil {
				t.Fatal(err)
			}
			token, err := store.verify(t.Context(), id, digest, now, now.Add(time.Hour), providerChannelID, "provider")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.resolveSession(t.Context(), token, now); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(t.Context(), tc.mutation); err != nil {
				t.Fatal(err)
			}
			if _, err := store.resolveSession(t.Context(), token, time.Now()); !errors.Is(err, errInvalidChallenge) {
				t.Fatalf("invalid persisted session accepted: %v", err)
			}
		})
	}
}

func TestPrivatePostgresHTTPChannelIsolation(t *testing.T) {
	db := testdb.Start(t).Open(t, authSchemaSQL)
	if _, err := db.ExecContext(t.Context(), `INSERT INTO identity_channels(id,operator_account_id,audience,created_at,updated_at) VALUES('provider-fixture','default-operator-account','provider',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	store := newAuthStore(db, []byte(strings.Repeat("r", 32)))
	id, err := newChallengeID()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	digest := createChallenge([]byte("fixture-key"), id, "123456")
	if err := store.createChallenge(t.Context(), id, "+19999990005", digest, now.Add(time.Minute), "fixture-client", "provider-fixture", "provider"); err != nil {
		t.Fatal(err)
	}
	token, err := store.verify(t.Context(), id, digest, now, now.Add(time.Hour), "provider-fixture", "provider")
	if err != nil {
		t.Fatal(err)
	}
	h := authHandler{store: store}
	for _, path := range []string{"/api/provider/v1/auth/session", "/internal/v1/auth/principal"} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: providerSessionCookieName, Value: token})
		if w := testdb.TraceHTTP(t, h, r); w.Code != 401 {
			t.Fatalf("nonbrowser channel accepted browser cookie: %d", w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/internal/v1/auth/principal", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := testdb.TraceHTTP(t, h, r)
	if w.Code != 200 {
		t.Fatal("valid registered channel rejected by private bearer resolution", w.Code)
	}
	var principal struct {
		ChannelID string `json:"channel_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &principal); err != nil {
		t.Fatal(err)
	}
	if principal.ChannelID != "provider-fixture" {
		t.Fatal("private principal reinterpreted channel", principal)
	}
}

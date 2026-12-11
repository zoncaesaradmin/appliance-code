//go:build integration

package foundation

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	fixtureActor    = "11111111111111111111111111111111"
	fixtureProvider = "22222222222222222222222222222222"
	fixtureAccount  = "33333333333333333333333333333333"
	fixtureReviewer = "44444444444444444444444444444444"
)

type foundationDirectory struct {
	providerType string
	role         string
	err          error
}

func (d *foundationDirectory) Resolve(_ context.Context, _, provider string) (ProviderAccess, error) {
	return ProviderAccess{ProviderID: provider, OperatorAccountID: fixtureAccount, Name: "Fixture", ProviderType: d.providerType, Role: d.role, Active: true}, d.err
}

func TestPostgresFoundation(t *testing.T) {
	cluster := testdb.Start(t)
	fixture := func(t *testing.T) (*PostgresStore, *foundationDirectory, context.Context) {
		t.Helper()
		db := cluster.Open(t, schemaSQL)
		d := &foundationDirectory{role: "provider-admin"}
		policy := approval.Policy{Workflows: map[string]approval.Mode{offeringParticipationKind: approval.ModeManual}}
		s, err := NewPostgresStoreWithPolicy(db, d, nil, policy)
		if err != nil {
			t.Fatal(err)
		}
		ctx := WithOperatorAccount(t.Context(), fixtureAccount)
		foundationExec(t, db, `INSERT INTO offering_catalog(slug,name) VALUES('fixture-app','Fixture'),('fixture-other','Other fixture')`)
		foundationExec(t, db, `INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled) SELECT $1,slug,true FROM offering_catalog`, fixtureAccount)
		return s, d, ctx
	}
	request := func(t *testing.T, s *PostgresStore, ctx context.Context) AccessRequest {
		t.Helper()
		item, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", "")
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	t.Run("type policy separates visibility, availability and participation", func(t *testing.T) {
		s, directory, ctx := fixture(t)
		foundationExec(t, s.db, `UPDATE offering_catalog SET provider_types=ARRAY['external','internal'] WHERE slug='fixture-app'`)
		foundationExec(t, s.db, `UPDATE offering_catalog SET provider_types=ARRAY['internal'] WHERE slug='fixture-other'`)
		all, err := s.ListCatalog(ctx, fixtureReviewer, true)
		if err != nil || len(all) != 3 {
			t.Fatalf("catalog pairs: %+v, %v", all, err)
		}
		first, err := s.ListCatalogPage(ctx, fixtureReviewer, true, PageQuery{Limit: 1})
		if err != nil || len(first.Offerings) != 1 || first.NextCursor == "" {
			t.Fatalf("first pair: %+v, %v", first, err)
		}
		second, err := s.ListCatalogPage(ctx, fixtureReviewer, true, PageQuery{Limit: 1, Cursor: first.NextCursor})
		if err != nil || len(second.Offerings) != 1 || second.Offerings[0].Slug != first.Offerings[0].Slug ||
			second.Offerings[0].ProviderType == first.Offerings[0].ProviderType {
			t.Fatalf("pagination skipped or repeated a provider type: %+v, %v", second, err)
		}
		updates := make([]CatalogUpdate, 0, len(all))
		for _, row := range all {
			updates = append(updates, CatalogUpdate{Slug: row.Slug, ProviderType: row.ProviderType,
				Enabled: row.ProviderType == InternalProvider, Version: row.Version})
		}
		if _, err := s.SetCatalogEnabledBulk(ctx, fixtureReviewer, updates, true); err != nil {
			t.Fatal(err)
		}
		external, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{})
		if err != nil || len(external.Offerings) != 1 || external.Offerings[0].Enabled {
			t.Fatalf("external catalog: %+v, %v", external, err)
		}
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-other", ""); !errors.Is(err, ErrForbidden) {
			t.Fatalf("external provider requested an internal offering: %v", err)
		}
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", ""); !errors.Is(err, ErrCatalogDisabled) {
			t.Fatalf("internal availability was shared with external providers: %v", err)
		}
		directory.providerType = InternalProvider
		internal, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{})
		if err != nil || len(internal.Offerings) != 2 || !internal.Offerings[0].Enabled || !internal.Offerings[1].Enabled {
			t.Fatalf("internal catalog: %+v, %v", internal, err)
		}
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-other", ""); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("foundation initializes without commerce", func(t *testing.T) {
		s, _, ctx := fixture(t)
		if err := EnsureSchema(ctx, s.db); err != nil {
			t.Fatal(err)
		}
		var absent bool
		if err := s.db.QueryRowContext(ctx, `SELECT to_regclass('offering_orders') IS NULL AND to_regclass('offering_offerings') IS NULL`).Scan(&absent); err != nil {
			t.Fatal(err)
		}
		if !absent {
			t.Fatal("foundation created commerce tables")
		}
		items, err := s.ListCatalog(ctx, fixtureActor, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			if item.Runnable {
				t.Fatalf("definition-only application runnable: %+v", item)
			}
		}
	})
	t.Run("approval enablement and exact replay", func(t *testing.T) {
		s, _, ctx := fixture(t)
		pending := request(t, s, ctx)
		if pending.Status != approval.Pending || pending.Enabled {
			t.Fatalf("request: %+v", pending)
		}
		decision := approval.Decision{Status: approval.Approved, Version: pending.Version, Reason: "Reviewed"}
		approved, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision)
		if err != nil {
			t.Fatal(err)
		}
		if approved.Enabled || approved.Status != approval.Approved {
			t.Fatalf("approval changed preference: %+v", approved)
		}
		enabled, err := s.SetOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", true)
		if err != nil {
			t.Fatal(err)
		}
		if !enabled.Enabled || enabled.Status != approval.Approved || enabled.Version != approved.Version {
			t.Fatalf("enablement changed approval: %+v", enabled)
		}
		replayed, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision)
		if err != nil {
			t.Fatal(err)
		}
		if !replayed.Enabled || replayed.Version != approved.Version || replayed.ReviewedBy != fixtureReviewer {
			t.Fatalf("review replay: %+v", replayed)
		}
		var decisions int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM offering_audit_events WHERE action='participation.decided'`).Scan(&decisions); err != nil {
			t.Fatal(err)
		}
		if decisions != 1 {
			t.Fatalf("decision audit count=%d", decisions)
		}
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Rejected, Version: approved.Version}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("conflicting review: %v", err)
		}
		other, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-other", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, other.ID, approval.Decision{Status: approval.Approved, Version: other.Version + 1}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("stale version: %v", err)
		}
	})
	t.Run("auto approval policy", func(t *testing.T) {
		db := cluster.Open(t, schemaSQL)
		d := &foundationDirectory{role: "provider-admin"}
		// The default store policy is the product's current low-friction mode.
		s, err := NewPostgresStore(db, d, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx := WithOperatorAccount(t.Context(), fixtureAccount)
		foundationExec(t, db, `INSERT INTO offering_catalog(slug,name) VALUES('auto-app','Automatic fixture')`)
		foundationExec(t, db, `INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled) VALUES($1,'auto-app',true)`, fixtureAccount)
		item, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "auto-app", "")
		if err != nil {
			t.Fatal(err)
		}
		if item.Status != approval.Approved || item.Version != 2 || item.ReviewedBy != autoApprovalActor || !item.Enabled || !reflect.DeepEqual(item.AuthorizedActions, []string{"disable"}) {
			t.Fatalf("automatic decision: %+v", item)
		}
		var decisions int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM offering_audit_events WHERE action='participation.decided'`).Scan(&decisions); err != nil {
			t.Fatal(err)
		}
		if decisions != 1 {
			t.Fatalf("automatic decision audit count=%d", decisions)
		}
		var enabled bool
		if err := db.QueryRowContext(ctx, `SELECT enabled FROM offering_participations WHERE provider_id=$1 AND catalog_slug='auto-app'`, fixtureProvider).Scan(&enabled); err != nil {
			t.Fatal(err)
		}
		if !enabled {
			t.Fatal("automatic approval did not enable participation")
		}
	})
	t.Run("rejection resubmission preserves history", func(t *testing.T) {
		s, _, ctx := fixture(t)
		pending := request(t, s, ctx)
		old, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Rejected, Version: pending.Version, Reason: "Needs revision"})
		if err != nil {
			t.Fatal(err)
		}
		next := request(t, s, ctx)
		if next.ID == old.ID || next.Status != approval.Pending || next.Enabled {
			t.Fatalf("resubmission: %+v", next)
		}
		var previous, status, reason string
		var count int
		if err := s.db.QueryRowContext(ctx, `SELECT previous_request_id FROM offering_access_requests WHERE id=$1`, next.ID).Scan(&previous); err != nil {
			t.Fatal(err)
		}
		if previous != old.ID {
			t.Fatalf("previous request=%s", previous)
		}
		if err := s.db.QueryRowContext(ctx, `SELECT status,review_reason FROM offering_access_requests WHERE id=$1`, old.ID).Scan(&status, &reason); err != nil {
			t.Fatal(err)
		}
		if status != "rejected" || reason != "Needs revision" {
			t.Fatalf("history changed: %s %s", status, reason)
		}
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM offering_access_requests`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 2 {
			t.Fatalf("request history count=%d", count)
		}
	})
	t.Run("roles scopes and dependency failures", func(t *testing.T) {
		s, d, ctx := fixture(t)
		if err := s.AuthorizeProvider(t.Context(), fixtureReviewer, fixtureProvider, true, false); !errors.Is(err, ErrForbidden) {
			t.Fatalf("operator without authenticated scope authorized: %v", err)
		}
		d.role = "provider-staff"
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", ""); !errors.Is(err, ErrForbidden) {
			t.Fatalf("staff request: %v", err)
		}
		d.role = "provider-admin"
		pending := request(t, s, ctx)
		otherCtx := WithOperatorAccount(ctx, "other-operator")
		if _, err := s.RequestOfferingAccess(otherCtx, fixtureActor, fixtureProvider, "fixture-app", ""); !errors.Is(err, ErrForbidden) {
			t.Fatalf("other operator request: %v", err)
		}
		if _, err := s.ReviewOfferingAccess(otherCtx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Approved, Version: pending.Version}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("other operator review: %v", err)
		}
		items, err := s.ListAccessRequests(otherCtx, fixtureReviewer, PageQuery{})
		if err != nil || len(items.Requests) != 0 {
			t.Fatalf("cross-operator list: %+v %v", items, err)
		}
		d.role = "provider-staff"
		if _, err := s.SetOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", true); !errors.Is(err, ErrForbidden) {
			t.Fatalf("staff enable: %v", err)
		}
		d.err = ErrUnavailable
		if err := s.Check(ctx, fixtureProvider, "fixture-app"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("authority failure masked: %v", err)
		}
	})
	t.Run("catalog replacement versions and unknown definitions", func(t *testing.T) {
		s, _, ctx := fixture(t)
		updates := []CatalogUpdate{{Slug: "fixture-app", Enabled: true, Version: 1}, {Slug: "fixture-other", Enabled: false, Version: 1}}
		saved, err := s.SetCatalogEnabledBulk(ctx, fixtureReviewer, updates, true)
		if err != nil {
			t.Fatal(err)
		}
		if saved[0].Version != 2 || saved[1].Version != 2 {
			t.Fatalf("replacement versions: %+v", saved)
		}
		if _, err := s.SetCatalogEnabledBulk(ctx, fixtureReviewer, updates, true); !errors.Is(err, ErrConflict) {
			t.Fatalf("stale catalog: %v", err)
		}
		unknown := []CatalogUpdate{{Slug: "fixture-app", Enabled: false, Version: 2}, {Slug: "unknown-app", Enabled: true, Version: 0}}
		if _, err := s.SetCatalogEnabledBulk(ctx, fixtureReviewer, unknown, true); err == nil {
			t.Fatal("unknown definition accepted")
		}
		got, err := s.ListCatalog(ctx, fixtureReviewer, true)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, saved) {
			t.Fatalf("failed replacement mutated catalog: %+v", got)
		}
	})
	t.Run("audit failure rolls review back", func(t *testing.T) {
		s, _, ctx := fixture(t)
		pending := request(t, s, ctx)
		foundationExec(t, s.db, `ALTER TABLE offering_audit_events ADD CONSTRAINT fail_review_audit CHECK(action<>'participation.decided')`)
		decision := approval.Decision{Status: approval.Approved, Version: pending.Version, Reason: "Reviewed"}
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision); err == nil {
			t.Fatal("audit failure accepted")
		}
		var status string
		var version int64
		var reviewer sql.NullString
		if err := s.db.QueryRowContext(ctx, `SELECT status,version,reviewed_by FROM offering_access_requests WHERE id=$1`, pending.ID).Scan(&status, &version, &reviewer); err != nil {
			t.Fatal(err)
		}
		if status != "pending" || version != pending.Version || reviewer.Valid {
			t.Fatalf("partial decision: %s %d %+v", status, version, reviewer)
		}
		foundationExec(t, s.db, `ALTER TABLE offering_audit_events DROP CONSTRAINT fail_review_audit`)
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision); err != nil {
			t.Fatalf("retry after rollback: %v", err)
		}
	})
	t.Run("transaction admission holds local eligibility", func(t *testing.T) {
		s, _, ctx := fixture(t)
		pending := request(t, s, ctx)
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Approved, Version: pending.Version}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", true); err != nil {
			t.Fatal(err)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := s.CheckTx(ctx, tx, fixtureProvider, "fixture-app"); err != nil {
			t.Fatal(err)
		}
		for _, query := range []string{`UPDATE offering_participations SET suspended=true`, `UPDATE offering_access_requests SET status='rejected'`, `UPDATE offering_operator_catalog SET enabled=false`} {
			other, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = other.ExecContext(ctx, `SET LOCAL lock_timeout='100ms'`); err != nil {
				other.Rollback()
				t.Fatal(err)
			}
			_, err = other.ExecContext(ctx, query)
			other.Rollback()
			var state interface{ SQLState() string }
			if !errors.As(err, &state) || state.SQLState() != "55P03" {
				t.Fatalf("admission did not hold eligibility row: %v", err)
			}
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		foundationExec(t, s.db, `UPDATE offering_participations SET suspended=true`)
		if err := s.Check(ctx, fixtureProvider, "fixture-app"); !errors.Is(err, ErrForbidden) {
			t.Fatalf("suspended eligibility: %v", err)
		}
	})
	t.Run("provider scope catalog paging actions and history", func(t *testing.T) {
		s, d, ctx := fixture(t)
		pending, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", "  Submitted intent  ")
		if err != nil {
			t.Fatal(err)
		}
		if pending.RequestReason != "Submitted intent" || pending.ProviderName != "Fixture" || !pending.Current {
			t.Fatalf("request metadata: %+v", pending)
		}
		s.db.SetMaxOpenConns(1)
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", "Submitted intent"); err != nil {
			t.Fatalf("single-connection retry: %v", err)
		}
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", "Different intent"); !errors.Is(err, ErrConflict) {
			t.Fatalf("reason reuse: %v", err)
		}
		page, err := s.ListProviderCatalog(t.Context(), fixtureActor, fixtureProvider, PageQuery{Limit: 1})
		if err != nil || len(page.Offerings) != 1 || page.NextCursor == "" {
			t.Fatalf("catalog page: %+v %v", page, err)
		}
		if page.Offerings[0].Participation == nil || page.Offerings[0].Participation.ID != pending.ID {
			t.Fatal("catalog did not join selected provider")
		}
		second, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{Limit: 1, Cursor: page.NextCursor})
		if err != nil || len(second.Offerings) != 1 || second.Offerings[0].Slug == page.Offerings[0].Slug {
			t.Fatalf("next catalog page: %+v %v", second, err)
		}
		wrong := WithOperatorAccount(ctx, "other-account")
		if _, err := s.ListProviderCatalog(wrong, fixtureActor, fixtureProvider, PageQuery{}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("wrong selected account: %v", err)
		}
		d.role = "provider-viewer"
		read, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range read.Offerings {
			if len(item.AuthorizedActions) != 0 {
				t.Fatalf("viewer management action: %+v", item)
			}
		}
		d.role = "provider-admin"
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Rejected, Version: pending.Version}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.RequestOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", "Revised"); err != nil {
			t.Fatal(err)
		}
		history, err := s.ListOfferingAccess(ctx, fixtureActor, fixtureProvider, PageQuery{Limit: 1})
		if err != nil || len(history.Requests) != 1 || history.NextCursor == "" {
			t.Fatalf("history page: %+v %v", history, err)
		}
		next, err := s.ListOfferingAccess(ctx, fixtureActor, fixtureProvider, PageQuery{Limit: 1, Cursor: history.NextCursor})
		if err != nil || len(next.Requests) != 1 || next.Requests[0].ID == history.Requests[0].ID {
			t.Fatalf("history continuation: %+v %v", next, err)
		}
		if history.Requests[0].Current == next.Requests[0].Current {
			t.Fatal("current/history identity lost")
		}
		if _, err := s.ListOfferingAccess(ctx, fixtureActor, fixtureProvider, PageQuery{Status: "pending", Cursor: history.NextCursor}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("cursor reused with another filter: %v", err)
		}
	})
	t.Run("availability failures stay unavailable and exact reviews survive disablement", func(t *testing.T) {
		s, _, ctx := fixture(t)
		pending := request(t, s, ctx)
		decision := approval.Decision{Status: approval.Approved, Version: pending.Version}
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision); err != nil {
			t.Fatal(err)
		}
		foundationExec(t, s.db, `UPDATE offering_operator_catalog SET enabled=false`)
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, decision); err != nil {
			t.Fatalf("historical review replay: %v", err)
		}
		if _, err := s.SetOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", true); !errors.Is(err, ErrCatalogDisabled) {
			t.Fatalf("disabled activation: %v", err)
		}
		foundationExec(t, s.db, `ALTER TABLE offering_operator_catalog RENAME TO unavailable_catalog`)
		if err := s.requireEnabledCatalog(ctx, "fixture-app", ExternalProvider); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("database failure hidden: %v", err)
		}
	})

	t.Run("provider staff can fulfill but viewers cannot", func(t *testing.T) {
		s, d, ctx := fixture(t)
		for _, role := range []string{"provider-admin", "provider-operator"} {
			d.role = role
			if err := s.AuthorizeFulfillment(ctx, fixtureActor, fixtureProvider); err != nil {
				t.Fatalf("%s: %v", role, err)
			}
		}
		d.role = "provider-viewer"
		if err := s.AuthorizeFulfillment(ctx, fixtureActor, fixtureProvider); !errors.Is(err, ErrForbidden) {
			t.Fatalf("viewer: %v", err)
		}
	})

	t.Run("module entry supports read roles and declared audience", func(t *testing.T) {
		s, d, ctx := fixture(t)
		pending := request(t, s, ctx)
		if _, err := s.ReviewOfferingAccess(ctx, fixtureReviewer, pending.ID, approval.Decision{Status: approval.Approved, Version: pending.Version}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetOfferingAccess(ctx, fixtureActor, fixtureProvider, "fixture-app", true); err != nil {
			t.Fatal(err)
		}
		s.modules = &ModuleRegistry{implemented: map[string][]string{"fixture-app": {"provider"}}}
		for _, role := range []string{"provider-operator", "provider-viewer"} {
			d.role = role
			page, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(page.Offerings[0].AuthorizedActions, []string{"open"}) {
				t.Fatalf("read module entry denied: %+v", page.Offerings[0])
			}
		}
		s.modules = &ModuleRegistry{implemented: map[string][]string{"fixture-app": {"customer"}}}
		page, err := s.ListProviderCatalog(ctx, fixtureActor, fixtureProvider, PageQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Offerings[0].AuthorizedActions) != 0 {
			t.Fatal("customer-only module offered provider entry")
		}
		if _, err := NewPostgresStore(s.db, d, s.modules); err == nil {
			t.Fatal("unknown module accepted by real catalog composition")
		}
	})

}

func foundationExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

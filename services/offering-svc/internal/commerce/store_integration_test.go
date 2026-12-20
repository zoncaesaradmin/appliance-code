//go:build integration

package commerce

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/foundation"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	commerceUser     = "11111111111111111111111111111111"
	commerceProvider = "22222222222222222222222222222222"
	commerceFirst    = "33333333333333333333333333333333"
	commerceSecond   = "44444444444444444444444444444444"
	commerceAccount  = "55555555555555555555555555555555"
)

type commerceDirectory struct {
	access foundation.ProviderAccess
	err    error
}

func (d *commerceDirectory) Resolve(_ context.Context, actor, provider string) (foundation.ProviderAccess, error) {
	if (actor != "" && actor != commerceUser) || provider != commerceProvider {
		return foundation.ProviderAccess{}, fmt.Errorf("unexpected provider lookup: actor=%q provider=%q", actor, provider)
	}
	return d.access, d.err
}

// This suite starts a real, isolated local PostgreSQL server. It never connects
// to an appliance, a configured database URL, or a developer's running server.
func TestPostgresCommerce(t *testing.T) {
	cluster := testdb.Start(t)
	fixture := func(t *testing.T) (*PostgresStore, *commerceDirectory, context.Context) {
		t.Helper()
		db := cluster.Open(t, "")
		if err := foundation.EnsureSchema(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		if err := EnsureSchema(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		directory := &commerceDirectory{access: foundation.ProviderAccess{ProviderID: commerceProvider, OperatorAccountID: commerceAccount, Active: true}}
		policy, err := foundation.NewPostgresStore(db, directory, nil)
		if err != nil {
			t.Fatal(err)
		}
		store, err := NewPostgresStore(db, policy, commerceZones{})
		if err != nil {
			t.Fatal(err)
		}
		ctx := foundation.WithOperatorAccount(t.Context(), commerceAccount)
		commerceExec(t, db, `INSERT INTO offering_provider_refs(provider_id) VALUES($1)`, commerceProvider)
		commerceExec(t, db, `INSERT INTO offering_catalog(slug,name,menu_enabled) VALUES('commerce-test','Commerce fixture',true)`)
		commerceExec(t, db, `INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled) VALUES($1,'commerce-test',true)`, commerceAccount)
		commerceExec(t, db, `INSERT INTO offering_access_requests(id,provider_id,catalog_slug,operator_account_id,status,requested_by) VALUES('66666666666666666666666666666666',$1,'commerce-test',$2,'approved',$3)`, commerceProvider, commerceAccount, commerceUser)
		commerceExec(t, db, `INSERT INTO offering_participations(provider_id,catalog_slug,operator_account_id,current_request_id,enabled,suspended) VALUES($1,'commerce-test',$2,'66666666666666666666666666666666',true,false)`, commerceProvider, commerceAccount)
		for i, id := range []string{commerceFirst, commerceSecond} {
			commerceExec(t, db, `INSERT INTO offering_offerings(id,provider_id,catalog_slug,name,description,price_minor,currency,status,version,capabilities,availability) VALUES($1,$2,'commerce-test',$3,'Fixture description',$4,'INR','published',7,'["fixture"]','{"available":true}')`, id, commerceProvider, fmt.Sprintf("Fixture %d", i+1), 125+i*150)
			commerceExec(t, db, `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id) VALUES($1,'zone-a')`, id)
		}
		return store, directory, ctx
	}

	t.Run("discovery projection", func(t *testing.T) {
		s, _, ctx := fixture(t)
		items, err := s.ListOfferings(ctx, "zone-a", 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 2 {
			t.Fatalf("offerings = %d, want 2", len(items))
		}
		item := items[0]
		if item.ID != commerceFirst || item.ProviderID != commerceProvider || item.CatalogSlug != "commerce-test" || item.Name != "Fixture 1" || item.Description != "Fixture description" || item.PriceMinor != 125 || item.Currency != "INR" || !item.Active || item.Status != "published" || item.Version != 7 || !reflect.DeepEqual(item.Capabilities, []string{"fixture"}) || item.Availability["available"] != true || item.CreatedAt.IsZero() || item.UpdatedAt.IsZero() {
			t.Fatalf("incorrect projection: %+v", item)
		}
	})

	t.Run("immediate foreign key and snapshots", func(t *testing.T) {
		s, _, ctx := fixture(t)
		var deferred bool
		if err := s.db.QueryRowContext(ctx, `SELECT condeferrable FROM pg_constraint WHERE conrelid='offering_order_lines'::regclass AND confrelid='offering_orders'::regclass`).Scan(&deferred); err != nil {
			t.Fatal(err)
		}
		if deferred {
			t.Fatal("test requires an immediate parent foreign key")
		}
		order, err := s.CreateOrder(ctx, commerceUser, commerceInput())
		if err != nil {
			t.Fatal(err)
		}
		want := []OrderLine{
			{LineNumber: 1, OfferingID: commerceFirst, OfferingName: "Fixture 1", UnitPriceMinor: 125, Quantity: 2, LineTotalMinor: 250},
			{LineNumber: 2, OfferingID: commerceSecond, OfferingName: "Fixture 2", UnitPriceMinor: 275, Quantity: 3, LineTotalMinor: 825},
		}
		if order.TotalMinor != 1075 || order.ProviderID != commerceProvider || order.Currency != "INR" || order.Status != "submitted" || !reflect.DeepEqual(order.Lines, want) {
			t.Fatalf("order = %+v", order)
		}
		commerceCounts(t, s.db, 1, 2, 1)
		if _, err := s.GetOrder(ctx, "77777777777777777777777777777777", order.ID); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("other user read: %v", err)
		}
	})

	t.Run("billing-only catalog blocks generic sales and keeps order history", func(t *testing.T) {
		s, directory, ctx := fixture(t)
		directory.access.Role = "provider-admin"
		prior := commerceInput()
		previousOrder, err := s.CreateOrder(ctx, commerceUser, prior)
		if err != nil {
			t.Fatal(err)
		}
		commerceExec(t, s.db, `UPDATE offering_catalog SET menu_enabled=false WHERE slug='commerce-test'`)
		if _, err := s.CreateOffering(ctx, commerceUser, OfferingInput{
			ProviderID: commerceProvider, CatalogSlug: "commerce-test", Name: "New listing", Currency: "INR",
		}, false); !errors.Is(err, foundation.ErrForbidden) {
			t.Fatalf("create billing-only listing: %v", err)
		}
		if _, err := s.SetOfferingStatus(ctx, commerceUser, commerceFirst, "published", false); !errors.Is(err, foundation.ErrForbidden) {
			t.Fatalf("publish billing-only listing: %v", err)
		}
		if items, err := s.ListOfferings(ctx, "zone-a", 10); err != nil || len(items) != 0 {
			t.Fatalf("billing-only listings: %+v, %v", items, err)
		}
		next := commerceInput()
		next.IdempotencyKey = "another-order"
		if _, err := s.CreateOrder(ctx, commerceUser, next); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("order billing-only listing: %v", err)
		}
		if order, err := s.GetOrder(ctx, commerceUser, previousOrder.ID); err != nil || order.ID != previousOrder.ID {
			t.Fatalf("historical order: %+v, %v", order, err)
		}
		if order, err := s.CreateOrder(ctx, commerceUser, prior); err != nil || order.ID != previousOrder.ID {
			t.Fatalf("historical order replay: %+v, %v", order, err)
		}
		commerceCounts(t, s.db, 1, 2, 1)
	})

	t.Run("discovery fills limit after ineligible candidates", func(t *testing.T) {
		s, _, ctx := fixture(t)
		commerceExec(t, s.db, `INSERT INTO offering_catalog(slug,name) VALUES('unavailable-fixture','Unavailable fixture')`)
		commerceExec(t, s.db, `UPDATE offering_offerings SET catalog_slug='unavailable-fixture' WHERE id=$1`, commerceFirst)
		s.db.SetMaxOpenConns(1)
		items, err := s.ListOfferings(ctx, "zone-a", 1)
		if err != nil || len(items) != 1 || items[0].ID != commerceSecond {
			t.Fatalf("discovery page: %+v, %v", items, err)
		}
	})

	t.Run("normalized retry ignores transport metadata", func(t *testing.T) {
		s, _, ctx := fixture(t)
		input := commerceInput()
		input.GeoZoneID = "  zone-a\n"
		input.Lines[0].OfferingID = " " + commerceFirst + " "
		before := append([]LineInput(nil), input.Lines...)
		first, err := s.CreateOrder(ctx, commerceUser, input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(input.Lines, before) {
			t.Fatal("caller lines mutated")
		}
		commerceExec(t, s.db, `UPDATE offering_offerings SET name='Changed',price_minor=999`)
		retries := []struct {
			name   string
			change func(*CreateInput)
		}{
			{"correlation", func(in *CreateInput) { in.CorrelationID = "trace-retry" }},
			{"channel", func(in *CreateInput) { in.ChannelID = "channel-retry" }},
			{"conversation", func(in *CreateInput) { in.ConversationID = "conversation-retry" }},
			{"no conversation", func(in *CreateInput) { in.ConversationID = "" }},
		}
		for _, retry := range retries {
			t.Run(retry.name, func(t *testing.T) {
				in := commerceInput()
				retry.change(&in)
				got, err := s.CreateOrder(ctx, commerceUser, in)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, first) {
					t.Fatalf("replay changed persisted order: %+v", got)
				}
			})
		}
		commerceCounts(t, s.db, 1, 2, 1)
	})
	t.Run("transport identifier validation matches schema limits", func(t *testing.T) {
		for _, field := range []string{"channel", "correlation"} {
			t.Run(field, func(t *testing.T) {
				s, _, ctx := fixture(t)
				input := commerceInput()
				if field == "channel" {
					input.ChannelID = strings.Repeat("a", 129)
				} else {
					input.CorrelationID = strings.Repeat("a", 129)
				}
				if _, err := s.CreateOrder(ctx, commerceUser, input); !errors.Is(err, foundation.ErrInvalid) {
					t.Fatalf("oversized %s must be rejected before SQL: %v", field, err)
				}
				commerceCounts(t, s.db, 0, 0, 0)
			})
		}
	})

	t.Run("conflicting business reuse", func(t *testing.T) {
		s, _, ctx := fixture(t)
		if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			name   string
			change func(*CreateInput)
		}{
			{"geo", func(in *CreateInput) { in.GeoZoneID = "zone-b" }},
			{"quantity", func(in *CreateInput) { in.Lines[0].Quantity++ }},
			{"offering", func(in *CreateInput) { in.Lines[0].OfferingID = commerceSecond }},
			{"removed line", func(in *CreateInput) { in.Lines = in.Lines[:1] }},
			{"added line", func(in *CreateInput) { in.Lines = append(in.Lines, in.Lines[0]) }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				in := commerceInput()
				tc.change(&in)
				if _, err := s.CreateOrder(ctx, commerceUser, in); !errors.Is(err, foundation.ErrConflict) {
					t.Fatalf("conflict = %v", err)
				}
			})
		}
		commerceCounts(t, s.db, 1, 2, 1)
		in := commerceInput()
		in.IdempotencyKey = "different-key"
		if _, err := s.CreateOrder(ctx, commerceUser, in); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateOrder(ctx, "77777777777777777777777777777777", commerceInput()); err != nil {
			t.Fatal(err)
		}
		commerceCounts(t, s.db, 3, 6, 3)
	})

	t.Run("history and replay retain immutable operator ownership", func(t *testing.T) {
		s, directory, ctx := fixture(t)
		first, err := s.CreateOrder(ctx, commerceUser, commerceInput())
		if err != nil {
			t.Fatal(err)
		}
		directory.access.Active = false
		directory.err = foundation.ErrUnavailable
		commerceExec(t, s.db, `UPDATE offering_participations SET enabled=false`)
		got, err := s.GetOrder(ctx, commerceUser, first.ID)
		if err != nil || !reflect.DeepEqual(got, first) {
			t.Fatalf("history after disablement: %+v, %v", got, err)
		}
		got, err = s.CreateOrder(ctx, commerceUser, commerceInput())
		if err != nil || !reflect.DeepEqual(got, first) {
			t.Fatalf("historical retry: %+v, %v", got, err)
		}
		other := foundation.WithOperatorAccount(ctx, "other-operator")
		if _, err := s.GetOrder(other, commerceUser, first.ID); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("cross-operator history: %v", err)
		}
		if _, err := s.CreateOrder(other, commerceUser, commerceInput()); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("cross-operator replay: %v", err)
		}
		commerceCounts(t, s.db, 1, 2, 1)
	})

	t.Run("line failure rolls back parent lines and key", func(t *testing.T) {
		s, _, ctx := fixture(t)
		commerceExec(t, s.db, `ALTER TABLE offering_order_lines ADD CONSTRAINT test_fail_second CHECK(line_number<2)`)
		if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); err == nil || !strings.Contains(err.Error(), "insert order line") {
			t.Fatalf("line failure = %v", err)
		}
		commerceCounts(t, s.db, 0, 0, 0)
		commerceExec(t, s.db, `ALTER TABLE offering_order_lines DROP CONSTRAINT test_fail_second`)
		if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); err != nil {
			t.Fatalf("retry after rollback: %v", err)
		}
		commerceCounts(t, s.db, 1, 2, 1)
	})

	t.Run("validation and totals roll back", func(t *testing.T) {
		cases := []struct {
			name    string
			prepare func(*testing.T, *sql.DB, *CreateInput)
		}{
			{"invalid quantity", func(_ *testing.T, _ *sql.DB, in *CreateInput) { in.Lines[1].Quantity = 0 }},
			{"missing offering", func(_ *testing.T, _ *sql.DB, in *CreateInput) {
				in.Lines[1].OfferingID = "99999999999999999999999999999999"
			}},
			{"mixed currency", func(t *testing.T, db *sql.DB, _ *CreateInput) {
				commerceExec(t, db, `UPDATE offering_offerings SET currency='USD' WHERE id=$1`, commerceSecond)
			}},
			{"multiply overflow", func(t *testing.T, db *sql.DB, _ *CreateInput) {
				commerceExec(t, db, `UPDATE offering_offerings SET price_minor=$1 WHERE id=$2`, int64(math.MaxInt64), commerceFirst)
			}},
			{"sum overflow", func(t *testing.T, db *sql.DB, in *CreateInput) {
				in.Lines[0].Quantity = 1
				in.Lines[1].Quantity = 1
				commerceExec(t, db, `UPDATE offering_offerings SET price_minor=$1`, int64(math.MaxInt64/2+1))
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				s, _, ctx := fixture(t)
				in := commerceInput()
				tc.prepare(t, s.db, &in)
				if _, err := s.CreateOrder(ctx, commerceUser, in); err == nil {
					t.Fatal("expected failure")
				}
				commerceCounts(t, s.db, 0, 0, 0)
			})
		}
	})

	t.Run("concurrent retries create one order", func(t *testing.T) {
		s, _, ctx := fixture(t)
		type result struct {
			order Order
			err   error
		}
		results := make(chan result, 8)
		start := make(chan struct{})
		for i := range 8 {
			go func() {
				<-start
				in := commerceInput()
				in.CorrelationID = fmt.Sprintf("concurrent-%d", i)
				order, err := s.CreateOrder(ctx, commerceUser, in)
				results <- result{order, err}
			}()
		}
		close(start)
		var first Order
		for range 8 {
			got := <-results
			if got.err != nil {
				t.Error(got.err)
				continue
			}
			if first.ID == "" {
				first = got.order
			}
			if !reflect.DeepEqual(got.order, first) {
				t.Errorf("different concurrent replay: %+v", got.order)
			}
		}
		commerceCounts(t, s.db, 1, 2, 1)
	})

	t.Run("eligibility gates discovery and admission", func(t *testing.T) {
		cases := []struct{ name, sql string }{
			{"operator disabled", `UPDATE offering_operator_catalog SET enabled=false`},
			{"participation disabled", `UPDATE offering_participations SET enabled=false`},
			{"participation suspended", `UPDATE offering_participations SET suspended=true`},
			{"approval pending", `UPDATE offering_access_requests SET status='pending'`},
			{"other operator", `UPDATE offering_operator_catalog SET operator_account_id='77777777777777777777777777777777'`},
			{"draft", `UPDATE offering_offerings SET status='draft'`},
			{"no coverage", `DELETE FROM offering_zonity_coverage`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				s, _, ctx := fixture(t)
				commerceExec(t, s.db, tc.sql)
				items, err := s.ListOfferings(ctx, "zone-a", 10)
				if err != nil || len(items) != 0 {
					t.Fatalf("discovery = %+v, %v", items, err)
				}
				if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); !errors.Is(err, foundation.ErrNotFound) {
					t.Fatalf("admission = %v", err)
				}
				commerceCounts(t, s.db, 0, 0, 0)
			})
		}
	})

	t.Run("provider authority fails closed", func(t *testing.T) {
		for _, name := range []string{"inactive", "wrong account", "wrong provider", "unavailable", "missing scope"} {
			t.Run(name, func(t *testing.T) {
				s, d, ctx := fixture(t)
				switch name {
				case "inactive":
					d.access.Active = false
				case "wrong account":
					d.access.OperatorAccountID = "other-account"
				case "wrong provider":
					d.access.ProviderID = commerceUser
				case "unavailable":
					d.err = foundation.ErrUnavailable
				case "missing scope":
					ctx = t.Context()
				}
				items, err := s.ListOfferings(ctx, "zone-a", 10)
				if len(items) != 0 {
					t.Fatalf("ineligible discovery: %+v", items)
				}
				if (name == "unavailable" || name == "missing scope") && err == nil {
					t.Fatal("expected discovery error")
				}
				if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); err == nil {
					t.Fatal("ineligible order succeeded")
				}
				commerceCounts(t, s.db, 0, 0, 0)
			})
		}
	})
	t.Run("retained coverage validates owner and preserves operator restriction", func(t *testing.T) {
		s, d, ctx := fixture(t)
		d.access.Role = "provider-admin"
		if err := s.DeleteCoverage(ctx, commerceUser, commerceFirst, "zone-a", true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetCoverage(ctx, commerceUser, commerceFirst, "zone-a", false); !errors.Is(err, foundation.ErrForbidden) {
			t.Fatalf("provider undid operator restriction: %v", err)
		}
		visible, err := s.ListOfferings(ctx, "zone-a", 10)
		if err != nil || len(visible) != 1 || visible[0].ID != commerceSecond {
			t.Fatalf("restricted discovery: %+v %v", visible, err)
		}
		if _, err := s.CreateOrder(ctx, commerceUser, commerceInput()); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("restricted admission: %v", err)
		}
		if err := s.DeleteCoverage(ctx, commerceUser, commerceFirst, "zone-a", false); err != nil {
			t.Fatal(err)
		}
		released, err := s.SetCoverage(ctx, commerceUser, commerceFirst, "zone-a", true)
		if err != nil || released.Active || released.Restricted {
			t.Fatalf("operator overwrote provider preference: %+v %v", released, err)
		}
		if _, err := s.SetCoverage(ctx, commerceUser, commerceFirst, "zone-a", false); err != nil {
			t.Fatal(err)
		}
		zones := &checkedZones{err: foundation.ErrNotFound}
		s.zones = zones
		if _, err := s.SetCoverage(ctx, commerceUser, commerceFirst, "unknown-zone", false); !errors.Is(err, foundation.ErrNotFound) {
			t.Fatalf("unverified owner zone accepted: %v", err)
		}
		if zones.account != commerceAccount {
			t.Fatalf("owner validation scope=%s", zones.account)
		}
		zones.err = foundation.ErrUnavailable
		if _, err := s.SetCoverage(ctx, commerceUser, commerceFirst, "new-zone", false); !errors.Is(err, foundation.ErrUnavailable) {
			t.Fatalf("owner outage hidden: %v", err)
		}
		commerceExec(t, s.db, `UPDATE offering_participations SET enabled=false`)
		if err := s.DeleteCoverage(ctx, commerceUser, commerceFirst, "zone-a", false); err != nil {
			t.Fatalf("deactivation required enabled participation: %v", err)
		}
		d.access.Role = "provider-viewer"
		if err := s.DeleteCoverage(ctx, commerceUser, commerceFirst, "zone-a", false); !errors.Is(err, foundation.ErrForbidden) {
			t.Fatalf("viewer wrote coverage: %v", err)
		}
	})

}

func commerceInput() CreateInput {
	return CreateInput{GeoZoneID: "zone-a", ChannelID: "web", ConversationID: "conversation-first", CorrelationID: "trace-first", IdempotencyKey: "commerce-key", Lines: []LineInput{{commerceFirst, 2}, {commerceSecond, 3}}}
}

func commerceExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("fixture SQL: %v", err)
	}
}

func commerceCounts(t *testing.T, db *sql.DB, orders, lines, keys int) {
	t.Helper()
	var gotOrders, gotLines, gotKeys int
	if err := db.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM offering_orders),(SELECT count(*) FROM offering_order_lines),(SELECT count(*) FROM offering_idempotency_keys)`).Scan(&gotOrders, &gotLines, &gotKeys); err != nil {
		t.Fatal(err)
	}
	if gotOrders != orders || gotLines != lines || gotKeys != keys {
		t.Fatalf("counts orders/lines/keys = %d/%d/%d, want %d/%d/%d", gotOrders, gotLines, gotKeys, orders, lines, keys)
	}
}

type commerceZones struct{}

func (commerceZones) Validate(context.Context, string, string) error { return nil }

type checkedZones struct {
	account string
	err     error
}

func (z *checkedZones) Validate(_ context.Context, account, zone string) error {
	z.account = account
	return z.err
}

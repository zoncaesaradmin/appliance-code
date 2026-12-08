//go:build integration

package provider

import (
	"appliance-code/sdk/golang/testdb"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	"testing"
)

func TestProviderBoundaries(t *testing.T) {
	cluster := testdb.Start(t)
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	const admin = "11111111111111111111111111111111"
	const other = "22222222222222222222222222222222"
	const viewer = "33333333333333333333333333333333"
	setup := func(t *testing.T) (*PostgresStore, Provider, Provider) {
		db := cluster.Open(t, string(schema))
		s, err := NewPostgresStore(db)
		if err != nil {
			t.Fatal(err)
		}
		a, err := s.Create(t.Context(), admin, CreateInput{Name: "First", OperatorAccountID: "operator-a"})
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.Create(t.Context(), other, CreateInput{Name: "Second", OperatorAccountID: "operator-b"})
		if err != nil {
			t.Fatal(err)
		}
		return s, a, b
	}
	t.Run("scope and authoritative membership", func(t *testing.T) {
		s, a, b := setup(t)
		list, err := s.ListOperator(t.Context(), "operator-a")
		if err != nil || len(list) != 1 || list[0].ID != a.ID {
			t.Fatal(list, err)
		}
		if _, err = s.ResolveAccess(t.Context(), b.ID, admin); !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
		access, err := s.ResolveAccess(t.Context(), a.ID, admin)
		if err != nil || access.Role != "provider-admin" || access.OperatorAccountID != "operator-a" {
			t.Fatal(access, err)
		}
		if _, err = s.Create(t.Context(), admin, CreateInput{Name: "Duplicate", OperatorAccountID: "operator-a"}); !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
	})
	t.Run("readers cannot mutate", func(t *testing.T) {
		s, a, _ := setup(t)
		if _, err := s.AddMember(t.Context(), admin, a.ID, AddMemberInput{UserID: viewer, Role: "provider-viewer"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Get(t.Context(), viewer, a.ID); err != nil {
			t.Fatal(err)
		}
		name := "Changed"
		if _, err := s.Update(t.Context(), viewer, a.ID, UpdateInput{Name: &name}); !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
		if _, err := s.SetTool(t.Context(), viewer, a.ID, "service-planning", ToolInput{Enabled: true}); !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
		if _, err := s.AddMember(t.Context(), viewer, a.ID, AddMemberInput{UserID: other, Role: "provider-admin"}); !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
	})
	t.Run("provider cannot lose its last administrator", func(t *testing.T) {
		s, a, _ := setup(t)
		if _, err := s.AddMember(t.Context(), admin, a.ID, AddMemberInput{UserID: admin, Role: "provider-viewer"}); err == nil {
			t.Fatal("last administrator was demoted, orphaning provider management")
		}
		access, err := s.ResolveAccess(t.Context(), a.ID, admin)
		if err != nil || access.Role != "provider-admin" {
			t.Fatal("rejected demotion changed membership", access, err)
		}
		if _, err := s.AddMember(t.Context(), admin, a.ID, AddMemberInput{UserID: viewer, Role: "provider-admin"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddMember(t.Context(), admin, a.ID, AddMemberInput{UserID: admin, Role: "provider-viewer"}); err != nil {
			t.Fatal("another administrator should permit demotion", err)
		}
	})
	t.Run("concurrent self demotions retain an administrator", func(t *testing.T) {
		s, a, _ := setup(t)
		if _, err := s.AddMember(t.Context(), admin, a.ID, AddMemberInput{UserID: viewer, Role: "provider-admin"}); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, actor := range []string{admin, viewer} {
			go func() {
				<-start
				_, err := s.AddMember(t.Context(), actor, a.ID, AddMemberInput{UserID: actor, Role: "provider-viewer"})
				results <- err
			}()
		}
		close(start)
		failures := 0
		for range 2 {
			if err := <-results; err != nil {
				if !errors.Is(err, ErrLastAdministrator) {
					t.Fatal("unexpected concurrent mutation failure", err)
				}
				failures++
			}
		}
		var administrators int
		if err := s.db.QueryRow(`SELECT count(*) FROM provider_memberships WHERE provider_id=$1 AND active AND role='provider-admin'`, a.ID).Scan(&administrators); err != nil || administrators != 1 || failures != 1 {
			t.Fatal("concurrent demotions must preserve one administrator", administrators, failures, err)
		}
	})
	t.Run("explicit multi-provider context", func(t *testing.T) {
		s, a, b := setup(t)
		if _, err := s.AddMember(t.Context(), other, b.ID, AddMemberInput{UserID: admin, Role: "provider-viewer"}); err != nil {
			t.Fatal(err)
		}
		c, err := s.Context(t.Context(), admin, "")
		if err != nil || c.SelectedProviderID != "" || c.Role != "" || len(c.Providers) != 2 {
			t.Fatal(c, err)
		}
		c, err = s.Context(t.Context(), admin, b.ID)
		if err != nil || c.SelectedProviderID != b.ID || c.Role != "provider-viewer" {
			t.Fatal(c, err)
		}
		c, err = s.Context(t.Context(), admin, a.ID)
		if err != nil || c.Role != "provider-admin" {
			t.Fatal(c, err)
		}
	})
	t.Run("audit failure rolls back provider preference", func(t *testing.T) {
		s, a, _ := setup(t)
		if _, err := s.db.Exec(`ALTER TABLE provider_audit_events ADD CONSTRAINT deny_tool_audit CHECK(action<>'provider.tool.updated')`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetTool(t.Context(), admin, a.ID, "service-planning", ToolInput{Enabled: true}); err == nil {
			t.Fatal("expected failed audit")
		}
		var count int
		if err := s.db.QueryRow(`SELECT count(*) FROM provider_tools`).Scan(&count); err != nil || count != 0 {
			t.Fatal(count, err)
		}
	})
	t.Run("inactive providers do not grant staff access", func(t *testing.T) {
		s, a, _ := setup(t)
		// Active state is an authoritative lifecycle fixture, not profile input.
		if _, err := s.db.Exec(`UPDATE provider_providers SET active=false WHERE id=$1`, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ResolveAccess(t.Context(), a.ID, admin); !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
		info, err := s.ResolveAccess(t.Context(), a.ID, "")
		if err != nil || info.Active {
			t.Fatal(info, err)
		}
	})
}

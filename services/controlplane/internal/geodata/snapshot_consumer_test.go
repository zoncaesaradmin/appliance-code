package geodata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
)

type fixtureSnapshotReplica struct {
	calls       int
	zones       []geosnapshot.Zone
	publication *publishedSnapshot
}

func (r *fixtureSnapshotReplica) restorePublished(_ context.Context, _ string, zones []geosnapshot.Zone, p *publishedSnapshot) error {
	r.calls++
	r.zones = zones
	r.publication = p
	return nil
}
func (r *fixtureSnapshotReplica) publishedStatus(context.Context, string, string) (SnapshotStatus, error) {
	status := SnapshotStatus{Consumer: true}
	if r.publication != nil {
		status.SnapshotID = r.publication.Manifest.SnapshotID
	}
	return status, nil
}

func TestSnapshotConsumerVerifiesPublishedDatasetBeforeApplying(t *testing.T) {
	const prefix = "geo/published/production"
	const content = `{"type":"FeatureCollection","features":[{"type":"Feature","id":"11111111-1111-4111-8111-111111111111","properties":{"name":"Garden","operator_account_id":"default-operator-account","access_scope":"platform_shared"},"geometry":{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}}]}`
	objects := &fakeSnapshotStore{}
	replica := &fixtureSnapshotReplica{}
	consumer, err := NewSnapshotConsumer(replica, objects, prefix, "bucket/"+prefix, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.Apply(t.Context(), DefaultOperatorAccountID, ""); err == nil || replica.calls != 0 {
		t.Fatal("missing publication reached the importer")
	}
	manifest, err := geosnapshot.WriteForAccount(t.Context(), objects, prefix, []byte(content), time.Now(), DefaultOperatorAccountID)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := consumer.Apply(t.Context(), DefaultOperatorAccountID, ""); err != nil || result.SnapshotID != manifest.SnapshotID || replica.calls != 1 || len(replica.zones) != 1 || !replica.publication.Latest {
		t.Fatalf("publication not applied: %+v %v", result, err)
	}
	if _, err := consumer.Apply(t.Context(), "another-account", manifest.SnapshotID); !errors.Is(err, geosnapshot.ErrSnapshotNotFound) || replica.calls != 1 {
		t.Fatalf("foreign publication accepted: %v", err)
	}
	objects.objects[manifest.ContentKey] = []byte("corrupt")
	if _, err := consumer.Apply(t.Context(), DefaultOperatorAccountID, manifest.SnapshotID); err == nil || replica.calls != 1 {
		t.Fatal("invalid content reached importer")
	}
	status, err := consumer.Status(t.Context(), DefaultOperatorAccountID)
	if err != nil || status.SnapshotID != manifest.SnapshotID || status.LastError == "" {
		t.Fatalf("last known status missing: %+v %v", status, err)
	}
}

func TestSnapshotConsumerHTTPDisablesAuthoring(t *testing.T) {
	objects := &fakeSnapshotStore{}
	replica := &fixtureSnapshotReplica{}
	consumer, err := NewSnapshotConsumer(replica, objects, "geo/published", "bucket/geo/published", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandlerWithSnapshotConsumer(&fakeStore{}, "proxy", objects, "geo/published", "", consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/geo/zones"},
		{http.MethodPut, "/api/v1/geo/zones/11111111-1111-4111-8111-111111111111"},
		{http.MethodDelete, "/api/v1/geo/zones/11111111-1111-4111-8111-111111111111"},
		{http.MethodPost, "/api/v1/geo/snapshots"},
		{http.MethodDelete, "/api/v1/geo/snapshots/20261222T120000Z-bbbbbbbbbbbbbbbb"},
	} {
		request := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
		request.Header.Set(InternalAuthHeader, "proxy")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("consumer mutation %s %s returned %d", route.method, route.path, response.Code)
		}
	}
}

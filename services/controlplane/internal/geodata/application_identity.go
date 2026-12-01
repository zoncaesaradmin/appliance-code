package geodata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const applicationIdentityKeyHeader = "X-Application-Identity-Key"

// ApplicationIdentityProjector keeps the application onboarding projection in
// step with the Geo source of truth. The client is intentionally small and
// idempotent so startup reconciliation and write-time updates share the same
// contract.
type ApplicationIdentityProjector struct {
	baseURL string
	key     string
	client  *http.Client
}

// storedZone is the Geo API's persisted row shape. The Geo editor exposes
// center_latitude/center_longitude, while the application-identity projection
// contract uses latitude/longitude. Keep this translation explicit so startup
// reconciliation cannot silently publish zero coordinates.
type storedZone struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	CenterLatitude  *float64 `json:"center_latitude"`
	CenterLongitude *float64 `json:"center_longitude"`
}

func (z storedZone) projection() (SavedZone, error) {
	latitude := z.Latitude
	if z.CenterLatitude != nil {
		latitude = z.CenterLatitude
	}
	longitude := z.Longitude
	if z.CenterLongitude != nil {
		longitude = z.CenterLongitude
	}
	if latitude == nil || longitude == nil {
		return SavedZone{}, fmt.Errorf("zone %s has no center coordinates", z.ID)
	}
	return SavedZone{ID: z.ID, Name: z.Name, Latitude: *latitude, Longitude: *longitude}, nil
}

func NewApplicationIdentityProjector(baseURL, key string, client *http.Client) (*ApplicationIdentityProjector, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("application identity URL must be an HTTP(S) origin")
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("application identity key is required")
	}
	if client == nil {
		client = &http.Client{}
	}
	return &ApplicationIdentityProjector{baseURL: baseURL, key: strings.TrimSpace(key), client: client}, nil
}

func (p *ApplicationIdentityProjector) Upsert(ctx context.Context, zone SavedZone) error {
	return p.do(ctx, http.MethodPost, "/internal/v1/geodata/zones", zone)
}

func (p *ApplicationIdentityProjector) Deactivate(ctx context.Context, zoneID string) error {
	return p.do(ctx, http.MethodDelete, "/internal/v1/geodata/zones/"+url.PathEscape(zoneID), nil)
}

func (p *ApplicationIdentityProjector) do(ctx context.Context, method, path string, body any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode application zone projection: %w", err)
		}
		reader = strings.NewReader(string(payload))
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("create application zone projection request: %w", err)
	}
	req.Header.Set(applicationIdentityKeyHeader, p.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("send application zone projection request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("application zone projection returned HTTP %d", response.StatusCode)
	}
	return nil
}

// SynchronizeZones backfills or repairs the identity projection from the
// current Geo database. It is safe to run repeatedly after interrupted writes.
func SynchronizeZones(ctx context.Context, store Store, projector ZoneProjector) error {
	if projector == nil {
		return nil
	}
	payload, err := store.List(ctx)
	if err != nil {
		return fmt.Errorf("list zones for application discovery sync: %w", err)
	}
	var storedZones []storedZone
	if err := json.Unmarshal(payload, &storedZones); err != nil {
		return fmt.Errorf("decode zones for application discovery sync: %w", err)
	}
	zones := make([]SavedZone, 0, len(storedZones))
	for _, stored := range storedZones {
		zone, err := stored.projection()
		if err != nil {
			return fmt.Errorf("map zone for application discovery sync: %w", err)
		}
		zones = append(zones, zone)
	}
	for _, zone := range zones {
		if err := projector.Upsert(ctx, zone); err != nil {
			return fmt.Errorf("sync Geo zone %s to application discovery: %w", zone.ID, err)
		}
	}
	return nil
}

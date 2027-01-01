package identity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// GeoZoneReader reads the authoritative zone catalog. Identity owns user and
// membership state, but it does not own zone geometry or coordinates.
type GeoZoneReader interface {
	NearbyZones(context.Context, string, float64, float64, float64, int, int) ([]Zone, error)
	GetZone(context.Context, string, string) (Zone, error)
}

var ErrGeoZoneNotFound = errors.New("Geo zone not found")

type HTTPGeoZoneReader struct {
	baseURL string
	key     []byte
	client  *http.Client
}

func NewHTTPGeoZoneReader(baseURL string, key []byte, client *http.Client) (*HTTPGeoZoneReader, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("Geo service URL must be an HTTP(S) origin")
	}
	if len(key) < 32 {
		return nil, errors.New("Geo service key must be at least 32 bytes")
	}
	if client == nil {
		client = &http.Client{}
	}
	return &HTTPGeoZoneReader{baseURL: baseURL, key: append([]byte(nil), key...), client: client}, nil
}

func (c *HTTPGeoZoneReader) NearbyZones(ctx context.Context, operatorAccountID string, latitude, longitude, radiusKM float64, limit, offset int) ([]Zone, error) {
	query := url.Values{"view": {"summary"}}
	query.Set("latitude", strconv.FormatFloat(latitude, 'f', -1, 64))
	query.Set("longitude", strconv.FormatFloat(longitude, 'f', -1, 64))
	query.Set("radius_km", strconv.FormatFloat(radiusKM, 'f', -1, 64))
	query.Set("limit", strconv.Itoa(limit))
	if offset > 0 {
		query.Set("offset", strconv.Itoa(offset))
	}
	response, err := c.get(ctx, operatorAccountID, "/api/v1/geo/zones?"+query.Encode())
	if err != nil {
		return nil, fmt.Errorf("request Geo nearby zones: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("Geo nearby request returned HTTP %d", response.StatusCode)
	}
	var page struct {
		Zones []Zone `json:"zones"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&page); err != nil {
		return nil, fmt.Errorf("decode Geo nearby response: %w", err)
	}
	if page.Zones == nil {
		return nil, errors.New("Geo nearby response is missing zones")
	}
	for _, zone := range page.Zones {
		if strings.TrimSpace(zone.ID) == "" || strings.TrimSpace(zone.Name) == "" || !zone.ZoneType.Valid() || !validCoordinates(zone.Latitude, zone.Longitude) || !zoneVisibleToOperatorAccount(zone, operatorAccountID) {
			return nil, errors.New("Geo nearby response contains an invalid zone")
		}
	}
	return page.Zones, nil
}

func (c *HTTPGeoZoneReader) GetZone(ctx context.Context, operatorAccountID, zoneID string) (Zone, error) {
	zoneID = strings.TrimSpace(zoneID)
	if zoneID == "" || strings.Contains(zoneID, "/") {
		return Zone{}, ErrInvalidZone
	}
	response, err := c.get(ctx, operatorAccountID, "/api/v1/geo/zones/"+url.PathEscape(zoneID)+"?view=summary")
	if err != nil {
		return Zone{}, fmt.Errorf("request Geo zone: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return Zone{}, ErrGeoZoneNotFound
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return Zone{}, fmt.Errorf("Geo zone request returned HTTP %d", response.StatusCode)
	}
	var zone Zone
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&zone); err != nil {
		return Zone{}, fmt.Errorf("decode Geo zone response: %w", err)
	}
	if strings.TrimSpace(zone.ID) == "" || strings.TrimSpace(zone.Name) == "" || !zone.ZoneType.Valid() || !validCoordinates(zone.Latitude, zone.Longitude) || !zoneVisibleToOperatorAccount(zone, operatorAccountID) {
		return Zone{}, errors.New("Geo zone response is invalid")
	}
	return zone, nil
}

func zoneVisibleToOperatorAccount(zone Zone, operatorAccountID string) bool {
	return strings.TrimSpace(zone.OperatorAccountID) == strings.TrimSpace(operatorAccountID) || zone.AccessScope == "platform_shared"
}

func (c *HTTPGeoZoneReader) searchOwnedZonities(ctx context.Context, account string, query url.Values, offset int) (providerZonityPage, error) {
	const pageSize = 25
	query.Set("limit", strconv.Itoa(pageSize))
	query.Set("offset", strconv.Itoa(offset))
	query.Set("owned_only", "true")
	query.Set("view", "summary")
	response, err := c.get(ctx, account, "/api/v1/geo/zones?"+query.Encode())
	if err != nil {
		return providerZonityPage{}, fmt.Errorf("search Geo provider Zonities: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return providerZonityPage{}, fmt.Errorf("Geo provider search returned HTTP %d", response.StatusCode)
	}
	var result struct {
		Zonities []managedZonity `json:"zones"`
		Total    int             `json:"total"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return providerZonityPage{}, fmt.Errorf("decode Geo provider search: %w", err)
	}
	if result.Zonities == nil || result.Total < len(result.Zonities) || len(result.Zonities) > pageSize {
		return providerZonityPage{}, errors.New("invalid Geo provider search page")
	}
	for _, zone := range result.Zonities {
		if !zonityIDPattern.MatchString(zone.ID) || strings.TrimSpace(zone.Name) == "" {
			return providerZonityPage{}, errors.New("invalid Zonity in Geo provider search")
		}
	}
	page := providerZonityPage{Zonities: result.Zonities}
	if offset > 0 {
		previous := max(0, offset-pageSize)
		page.PreviousOffset = &previous
	}
	if offset < result.Total && len(result.Zonities) < result.Total-offset {
		next := offset + pageSize
		page.NextOffset = &next
	}
	return page, nil
}

func (c *HTTPGeoZoneReader) get(ctx context.Context, operatorAccountID, path string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString(c.key))
	request.Header.Set("X-Application-Operator-Account-ID", operatorAccountID)
	return c.client.Do(request)
}

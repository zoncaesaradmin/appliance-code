package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	onboardingRadiusKM = 10.0
	maxNearbyResults   = 5
)

var (
	ErrInvalidLocation  = errors.New("invalid location")
	ErrInvalidZone      = errors.New("invalid zone")
	ErrInvalidZoneName  = errors.New("invalid zone name")
	ErrJoinTooFar       = errors.New("join location is outside zone radius")
	ErrJoinExists       = errors.New("join request already exists")
	ErrAlreadyMember    = errors.New("already an active zonity member")
	ErrJoinInactive     = errors.New("zonity membership is no longer active")
	ErrMembershipType   = errors.New("invalid membership type")
	ErrMembershipLimit  = errors.New("active membership type limit reached")
	ErrMembershipLinked = errors.New("a membership already links this user to the zonity")
)

type Zone struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	OperatorAccountID string   `json:"operator_account_id"`
	AccessScope       string   `json:"access_scope"`
	ZoneType          ZoneType `json:"zone_type"`
	Latitude          float64  `json:"latitude"`
	Longitude         float64  `json:"longitude"`
	Distance          float64  `json:"distance_km"`
	InsideBoundary    bool     `json:"inside_boundary"`
}

type ActiveMembership struct {
	OperatorAccountID string         `json:"operator_account_id"`
	ZoneID            string         `json:"zone_id"`
	ZoneType          ZoneType       `json:"zone_type"`
	Name              string         `json:"name"`
	MembershipType    MembershipType `json:"membership_type,omitempty"`
	HasUnitDirectory  bool           `json:"has_unit_directory,omitempty"`
	UnitName          string         `json:"unit_name,omitempty"`
}

type JoinRequest struct {
	ZoneID         string         `json:"zone_id"`
	ZoneType       ZoneType       `json:"zone_type"`
	Status         string         `json:"status"`
	ApprovalMode   string         `json:"approval_mode"`
	DistanceKM     float64        `json:"distance_km"`
	MembershipType MembershipType `json:"membership_type,omitempty"`
	Workflows      []WorkflowView `json:"workflows,omitempty"`
}

type ZoneCreationRequest struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type OnboardingStore interface {
	CreateDiscoveryLink(context.Context, [32]byte, Principal, time.Time) error
	LookupDiscoveryPrincipal(context.Context, [32]byte, time.Time) (Principal, error)
	ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error)
	EnsureZoneReference(context.Context, string, string, string) error
	CreateZoneJoinRequest(ctx context.Context, userID, operatorAccountID, zoneID string, membershipType MembershipType, latitude, longitude float64, requestedAt time.Time) (JoinRequest, error)
	CreateZoneCreationRequest(context.Context, string, string, string, time.Time) (ZoneCreationRequest, error)
}

func (s *Service) ActiveMemberships(ctx context.Context, sessionToken string) ([]ActiveMembership, Principal, error) {
	principal, err := s.Principal(ctx, sessionToken)
	if err != nil {
		return nil, Principal{}, err
	}
	store, ok := s.store.(OnboardingStore)
	if !ok {
		return nil, Principal{}, errors.New("onboarding is unavailable")
	}
	memberships, err := store.ListActiveMemberships(ctx, principal.ApplicationUserID, principal.OperatorAccountID)
	if err != nil {
		return memberships, principal, err
	}
	if s.geoZoneReader == nil {
		return nil, Principal{}, errors.New("Geo zone catalog is unavailable")
	}
	active := memberships[:0]
	for _, membership := range memberships {
		zone, zoneErr := s.geoZoneReader.GetZone(ctx, membership.OperatorAccountID, membership.ZoneID)
		if errors.Is(zoneErr, ErrGeoZoneNotFound) {
			continue
		}
		if zoneErr != nil {
			return nil, Principal{}, zoneErr
		}
		membership.Name = zone.Name
		membership.ZoneType = zone.ZoneType
		active = append(active, membership)
	}
	memberships = active
	return memberships, principal, err
}

func (s *Service) ResolveChannelDiscovery(ctx context.Context, request ChannelSessionRequest) (string, Principal, string, error) {
	token, principal, err := s.ResolveChannelSession(ctx, request)
	if err != nil {
		return "", Principal{}, "", err
	}
	store, ok := s.store.(OnboardingStore)
	if !ok {
		return token, principal, "", nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", Principal{}, "", fmt.Errorf("generate discovery token: %w", err)
	}
	discoveryToken := base64.RawURLEncoding.EncodeToString(raw)
	expires := s.now().Add(15 * time.Minute)
	if err := store.CreateDiscoveryLink(ctx, sha256.Sum256([]byte(discoveryToken)), principal, expires); err != nil {
		return "", Principal{}, "", err
	}
	if s.origin == "" {
		return token, principal, "", nil
	}
	return token, principal, s.origin + "/app/discover?token=" + discoveryToken, nil
}

func (s *Service) Nearby(ctx context.Context, sessionToken, discoveryToken string, latitude, longitude, radiusKM float64) ([]Zone, Principal, error) {
	return s.nearby(ctx, sessionToken, discoveryToken, latitude, longitude, radiusKM, maxNearbyResults, 0)
}

func (s *Service) nearby(ctx context.Context, sessionToken, discoveryToken string, latitude, longitude, radiusKM float64, limit, offset int) ([]Zone, Principal, error) {
	if !validCoordinates(latitude, longitude) || radiusKM <= 0 || radiusKM > onboardingRadiusKM || offset < 0 || offset > 100000 {
		return nil, Principal{}, ErrInvalidLocation
	}
	principal, err := s.principalForOnboarding(ctx, sessionToken, discoveryToken)
	if err != nil {
		return nil, Principal{}, err
	}
	if s.geoZoneReader == nil {
		return nil, Principal{}, errors.New("Geo zone discovery is unavailable")
	}
	zones, err := s.geoZoneReader.NearbyZones(ctx, principal.OperatorAccountID, latitude, longitude, radiusKM, limit, offset)
	return zones, principal, err
}

func (s *Service) RequestJoin(ctx context.Context, sessionToken, zoneID string, membershipType MembershipType, latitude, longitude float64) (JoinRequest, Principal, error) {
	return s.requestJoinSelection(ctx, sessionToken, zoneID, membershipType, latitude, longitude, nil)
}

func (s *Service) requestJoinSelection(ctx context.Context, sessionToken, zoneID string, membershipType MembershipType, latitude, longitude float64, selection *AssociationSelection) (JoinRequest, Principal, error) {
	zoneID = strings.TrimSpace(zoneID)
	if zoneID == "" || len(zoneID) > 128 || !validCoordinates(latitude, longitude) {
		return JoinRequest{}, Principal{}, ErrInvalidZone
	}
	if selection != nil {
		derived, err := selection.membershipType()
		if err != nil {
			return JoinRequest{}, Principal{}, ErrMembershipType
		}
		if membershipType != "" && membershipType != derived {
			return JoinRequest{}, Principal{}, ErrMembershipType
		}
		membershipType = derived
	}
	if !membershipType.Valid() {
		return JoinRequest{}, Principal{}, ErrMembershipType
	}
	principal, err := s.Principal(ctx, sessionToken)
	if err != nil {
		return JoinRequest{}, Principal{}, err
	}
	store, ok := s.store.(OnboardingStore)
	if !ok {
		return JoinRequest{}, Principal{}, errors.New("onboarding is unavailable")
	}
	if s.geoZoneReader == nil {
		return JoinRequest{}, Principal{}, errors.New("Geo zone catalog is unavailable")
	}
	zone, zoneErr := s.geoZoneReader.GetZone(ctx, principal.OperatorAccountID, zoneID)
	if errors.Is(zoneErr, ErrGeoZoneNotFound) {
		return JoinRequest{}, Principal{}, ErrInvalidZone
	}
	if zoneErr != nil {
		return JoinRequest{}, Principal{}, zoneErr
	}
	if zone.ID != zoneID {
		return JoinRequest{}, Principal{}, ErrInvalidZone
	}
	// Match Geo discovery's center-distance calculation at the same location.
	// The Geo lookup above independently rechecks visibility and the current center.
	distance := haversineKM(latitude, longitude, zone.Latitude, zone.Longitude)
	if distance > onboardingRadiusKM {
		return JoinRequest{}, Principal{}, ErrJoinTooFar
	}
	if err := store.EnsureZoneReference(ctx, zone.OperatorAccountID, zoneID, string(zone.ZoneType)); err != nil {
		return JoinRequest{}, Principal{}, err
	}
	// latitude/longitude are the user's selected join location. They may come
	// from browser GPS or from a custom map pin; joining does not require a
	// second current-location lookup.
	if selection != nil {
		associations, ok := s.store.(onboardingAssociationStore)
		if !ok {
			return JoinRequest{}, Principal{}, errors.New("association onboarding unavailable")
		}
		requestedAt := s.now()
		request, err := s.joinWithMembershipLimit(ctx, store, principal, membershipType, func() (JoinRequest, error) {
			return associations.CreateZoneJoinSelection(ctx, principal.ApplicationUserID, principal.OperatorAccountID, zone.OperatorAccountID, zoneID, latitude, longitude, requestedAt, *selection)
		})
		request.DistanceKM = distance
		return request, principal, err
	}
	requestedAt := s.now()
	request, err := s.joinWithMembershipLimit(ctx, store, principal, membershipType, func() (JoinRequest, error) {
		return store.CreateZoneJoinRequest(ctx, principal.ApplicationUserID, principal.OperatorAccountID, zoneID, membershipType, latitude, longitude, requestedAt)
	})
	request.DistanceKM = distance
	return request, principal, err
}

type membershipLimitStore interface {
	activeMembershipOfType(context.Context, string, MembershipType) (ActiveMembership, error)
	revokeMissingMembership(context.Context, string, ActiveMembership) error
}

func (s *Service) joinWithMembershipLimit(ctx context.Context, store OnboardingStore, principal Principal, membershipType MembershipType, join func() (JoinRequest, error)) (JoinRequest, error) {
	userID := principal.ApplicationUserID
	request, err := join()
	limited, ok := store.(membershipLimitStore)
	if !errors.Is(err, ErrMembershipLimit) || !ok {
		return request, err
	}
	blocking, err := limited.activeMembershipOfType(ctx, userID, membershipType)
	if err != nil {
		return JoinRequest{}, err
	}
	if blocking.ZoneID != "" {
		if _, err := s.geoZoneReader.GetZone(ctx, blocking.OperatorAccountID, blocking.ZoneID); !errors.Is(err, ErrGeoZoneNotFound) {
			if err == nil {
				return JoinRequest{}, ErrMembershipLimit
			}
			return JoinRequest{}, err
		}
		if err := limited.revokeMissingMembership(ctx, userID, blocking); err != nil {
			return JoinRequest{}, err
		}
	}
	// The write rechecks the membership limit under the existing user lock.
	return join()
}

// RequestZoneCreation records a request only. It deliberately has no method
// that creates a zone; creation remains an operator administrator task.
// The administrator assigns ZoneType at creation time; absent an explicit
// commercial decision, the application default is residential.
func (s *Service) RequestZoneCreation(ctx context.Context, sessionToken, name string) (ZoneCreationRequest, Principal, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 100 {
		return ZoneCreationRequest{}, Principal{}, ErrInvalidZoneName
	}
	principal, err := s.Principal(ctx, sessionToken)
	if err != nil {
		return ZoneCreationRequest{}, Principal{}, err
	}
	store, ok := s.store.(OnboardingStore)
	if !ok {
		return ZoneCreationRequest{}, Principal{}, errors.New("onboarding is unavailable")
	}
	request, err := store.CreateZoneCreationRequest(ctx, principal.ApplicationUserID, principal.OperatorAccountID, name, s.now())
	return request, principal, err
}

func (s *Service) principalForOnboarding(ctx context.Context, sessionToken, discoveryToken string) (Principal, error) {
	if strings.TrimSpace(discoveryToken) != "" {
		raw, err := base64.RawURLEncoding.DecodeString(discoveryToken)
		if err != nil || len(raw) != 32 {
			return Principal{}, ErrUnauthenticated
		}
		store, ok := s.store.(OnboardingStore)
		if !ok {
			return Principal{}, errors.New("onboarding is unavailable")
		}
		return store.LookupDiscoveryPrincipal(ctx, sha256.Sum256([]byte(discoveryToken)), s.now())
	}
	return s.Principal(ctx, sessionToken)
}

func validCoordinates(latitude, longitude float64) bool {
	return !math.IsNaN(latitude) && !math.IsInf(latitude, 0) && !math.IsNaN(longitude) && !math.IsInf(longitude, 0) && latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180
}

func haversineKM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKM = 6371.0088
	lat1 *= math.Pi / 180
	lat2 *= math.Pi / 180
	dLat := lat2 - lat1
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	a = math.Min(a, 1)
	return earthRadiusKM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

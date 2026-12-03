package identity

// ZoneType classifies a physical application zonity. GeoData owns the
// authoritative value on the physical zone; Identity mirrors it on its
// onboarding reference for join and membership policy.
type ZoneType string

const (
	ZoneTypeResidential ZoneType = "residential"
	ZoneTypeCommercial  ZoneType = "commercial"
	DefaultZoneType     ZoneType = ZoneTypeResidential
)

func (t ZoneType) Valid() bool {
	return t == ZoneTypeResidential || t == ZoneTypeCommercial
}

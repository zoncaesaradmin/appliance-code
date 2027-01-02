package identity

// WorkflowCommand describes an explicit scoped relationship or lifecycle
// transition. The server resolves the acting identity and owning account.
type WorkflowCommand struct {
	RequestID      string         `json:"request_id,omitempty"`
	Kind           string         `json:"kind"`
	UnitID         string         `json:"unit_id,omitempty"`
	TargetID       string         `json:"target_id,omitempty"`
	SourceZoneID   string         `json:"source_zone_id,omitempty"`
	SourceUnitID   string         `json:"source_unit_id,omitempty"`
	ReferenceID    string         `json:"reference_id,omitempty"`
	Reason         string         `json:"reason,omitempty"`
	MembershipType MembershipType `json:"membership_type,omitempty"`
	Version        int64          `json:"version,omitempty"`
	Latitude       *float64       `json:"latitude,omitempty"`
	Longitude      *float64       `json:"longitude,omitempty"`
}

package identity

import "errors"

// MembershipType describes a customer's relationship to a zonity.
type MembershipType string

const (
	MembershipTypeResident    MembershipType = "resident"
	MembershipTypeNonResident MembershipType = "non_resident"
)

func (t MembershipType) Valid() bool {
	return t == MembershipTypeResident || t == MembershipTypeNonResident
}

func membershipConflictMessage(err error) string {
	switch {
	case errors.Is(err, ErrMembershipLimit):
		return "You already have an active membership of this type in another zonity."
	case errors.Is(err, ErrMembershipLinked):
		return "You already have a membership or join request for this zonity."
	default:
		return ""
	}
}

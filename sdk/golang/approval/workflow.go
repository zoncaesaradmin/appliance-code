package approval

// Facts contains the current, domain-validated information used by a policy.
// Callers must obtain it inside the transaction that would apply the decision.
// ActiveAdmins counts the current team, including the applicant if appropriate.
// A lack of independent reviewers must never be represented as an empty team.
type Facts struct {
	ActiveAdmins     int
	ActiveOwners     int
	PrerequisitesMet bool
	RequiresReview   bool
}

type Outcome string

const (
	Automatic   Outcome = "automatic"
	HumanReview Outcome = "human_review"
	Waiting     Outcome = "waiting_prerequisites"
)

// Evaluate classifies an undecided request using its pinned policy and current
// facts. RequiresReview preserves a previously contested or additional claim
// and other review requirements imposed by the domain.
func Evaluate(mode Mode, facts Facts) (Outcome, error) {
	if facts.ActiveAdmins < 0 || facts.ActiveOwners < 0 {
		return "", ErrInvalid
	}
	var auto bool
	switch mode {
	case ModeManual:
	case ModeAuto:
		auto = true
	case ModeAutoIfNoAdmin:
		auto = facts.ActiveAdmins == 0
	case ModeAutoIfNoOwner:
		auto = facts.ActiveOwners == 0
	default:
		return "", ErrInvalid
	}
	if facts.RequiresReview || !auto {
		return HumanReview, nil
	}
	if !facts.PrerequisitesMet {
		return Waiting, nil
	}
	return Automatic, nil
}

package identity

import "appliance-code/sdk/golang/approval"

const (
	unitMembershipKind = "unit-membership"
	unitOwnershipKind  = "unit-ownership-claim"
	unitAdminKind      = "unit-admin-appointment"
)

func identityApprovalRules(policy approval.Policy) (map[string]approval.Rule, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	defaults := map[string]approval.Mode{
		zoneMembershipKind:           approval.ModeAutoIfNoAdmin,
		"zone-membership-amendment":  approval.ModeAutoIfNoAdmin,
		"zone-membership-withdrawal": approval.ModeAuto,
		"zone-membership-correction": approval.ModeAuto,
		"zone-admin-appointment":     approval.ModeAutoIfNoAdmin,
		"zone-admin-resignation":     approval.ModeAuto,
		"zone-admin-revocation":      approval.ModeAuto,
		"zone-admin-recovery":        approval.ModeAuto,
		"zone-staff-appointment":     approval.ModeAuto,
		"zone-staff-removal":         approval.ModeAuto,
		unitMembershipKind:           approval.ModeAutoIfNoAdmin,
		"unit-membership-amendment":  approval.ModeAutoIfNoAdmin,
		"unit-membership-withdrawal": approval.ModeAuto,
		"unit-membership-correction": approval.ModeAuto,
		unitOwnershipKind:            approval.ModeAutoIfNoOwner,
		"unit-ownership-withdrawal":  approval.ModeAuto,
		"unit-ownership-correction":  approval.ModeManual,
		unitAdminKind:                approval.ModeAutoIfNoAdmin,
		"unit-admin-resignation":     approval.ModeAuto,
		"unit-admin-revocation":      approval.ModeAuto,
		"unit-admin-recovery":        approval.ModeAuto,
		"unit-directory-correction":  approval.ModeManual,
		"zone-creation-request":      approval.ModeManual,
		"unit-association-concern":   approval.ModeManual,
		"zone-association-concern":   approval.ModeManual,
	}
	rules := make(map[string]approval.Rule, len(defaults))
	for key, mode := range defaults {
		allowed := []approval.Mode{mode}
		switch mode {
		case approval.ModeAutoIfNoAdmin:
			allowed = append(allowed, approval.ModeManual, approval.ModeAuto)
		case approval.ModeAutoIfNoOwner:
			allowed = append(allowed, approval.ModeManual)
		case approval.ModeAuto:
			allowed = append(allowed, approval.ModeManual)
		}
		rule, err := policy.Resolve(key, "1", mode, allowed...)
		if err != nil {
			return nil, err
		}
		rules[key] = rule
	}
	return rules, nil
}

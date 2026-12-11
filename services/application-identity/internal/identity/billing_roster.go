package identity

import (
	"context"
	"errors"
	"net/http"

	"appliance-code/sdk/golang/servicehealth"
)

type billingMember struct {
	ID          string `json:"id"`
	PhoneSuffix string `json:"phone_suffix"`
}

// billingRoster exposes only active members within the trusted service's account and zone.
func (h HTTPHandler) billingRoster(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusForbidden, "Internal identity authentication required.")
		return
	}
	account, zone := r.URL.Query().Get("operator_account_id"), r.URL.Query().Get("zonity_id")
	if !operatorAccountIDPattern.MatchString(account) || zone == "" || len(zone) > 128 {
		authError(w, r, http.StatusBadRequest, "Invalid Zonity scope.")
		return
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		authError(w, r, http.StatusServiceUnavailable, "Membership roster unavailable.")
		return
	}
	store, ok := h.Service.store.(interface {
		listBillingMembers(context.Context, string, string) ([]billingMember, error)
	})
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Membership roster unavailable.")
		return
	}
	verifiedZone, err := h.Service.ownedZonity(r.Context(), account, zone)
	if err != nil {
		if errors.Is(err, errOwnedZonityNotFound) {
			authError(w, r, http.StatusNotFound, "This Zonity is no longer available for new bills.")
		} else {
			authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
		}
		return
	}
	members, err := store.listBillingMembers(r.Context(), account, zone)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Membership roster unavailable.")
		return
	}
	if len(members) > 2000 {
		servicehealth.WriteHTTPProblem(w, r, http.StatusConflict, "This Zonity exceeds the supported billing batch size.")
		return
	}
	writeAuthJSON(w, http.StatusOK, struct {
		ZonityName string          `json:"zonity_name"`
		Members    []billingMember `json:"members"`
	}{ZonityName: verifiedZone.Name, Members: members})
}

func (s *PostgresStore) listBillingMembers(ctx context.Context, account, zone string) ([]billingMember, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.user_id, right(u.phone, 4)
		FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id
		WHERE m.operator_account_id=$1 AND m.zone_id=$2 AND m.status='active'
		ORDER BY m.user_id LIMIT 2001`, account, zone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []billingMember{}
	for rows.Next() {
		var member billingMember
		if err := rows.Scan(&member.ID, &member.PhoneSuffix); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

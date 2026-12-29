package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth/zonappgrant"
)

func (h HTTPHandler) officeAppContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	grant, valid := zonappgrant.VerifyOffice(h.InternalKey, token, time.Now())
	operator := false
	if !valid {
		grant, operator = zonappgrant.VerifyOperatorOffice(h.InternalKey, token, time.Now())
		valid = operator
	}
	binding := h.ProviderApps[grant.App]
	if !ok || !valid || !binding.Installed || !binding.Office || (operator && !binding.OperatorOffice) || !zonityIDPattern.MatchString(grant.Provider) {
		authError(w, r, http.StatusForbidden, "Zonity Admin Team app grant required.")
		return
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		workError(w, r, errors.New("Zonity Admin Team is unavailable"))
		return
	}
	store, ok := h.Service.store.(interface {
		ListOfficeAssignments(context.Context, string, string) ([]officeAssignment, error)
		listActiveRosterMembers(context.Context, string, string) ([]rosterMember, error)
	})
	if !ok {
		workError(w, r, errors.New("Zonity Admin Team is unavailable"))
		return
	}
	role := ""
	if operator {
		role = "admin"
	} else {
		assignments, err := store.ListOfficeAssignments(r.Context(), grant.Account, grant.User)
		if err != nil {
			workError(w, r, err)
			return
		}
		for _, assignment := range assignments {
			if assignment.ZonityID == grant.Provider {
				role = assignment.Role
				break
			}
		}
	}
	if role == "" {
		authError(w, r, http.StatusForbidden, "Zonity Admin Team app access denied.")
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), grant.Account, grant.Provider)
	if err != nil {
		workError(w, r, err)
		return
	}
	type officeRoster struct {
		Name    string         `json:"zonity_name"`
		Members []rosterMember `json:"members"`
	}
	result := struct {
		App         string        `json:"app"`
		Account     string        `json:"account"`
		User        string        `json:"user"`
		Zonity      managedZonity `json:"zonity"`
		Method      string        `json:"method"`
		Permissions []string      `json:"permissions"`
		Roster      *officeRoster `json:"roster,omitempty"`
	}{
		App: grant.App, Account: grant.Account, User: grant.User,
		Zonity: managedZonity{ID: zone.ID, Name: zone.Name}, Method: grant.Method,
		Permissions: []string{"office.app.use"},
	}
	if role == "admin" {
		result.Permissions = append(result.Permissions, "office.app.manage")
		if binding.MemberRoster {
			result.Permissions = append(result.Permissions, "office.roster.read")
		}
	}
	if r.URL.Query().Has("roster_zonity_id") {
		zones := r.URL.Query()["roster_zonity_id"]
		if !binding.MemberRoster || role != "admin" || grant.Method == http.MethodPatch || len(zones) != 1 || zones[0] != zone.ID {
			authError(w, r, http.StatusForbidden, "Member roster access denied.")
			return
		}
		members, err := store.listActiveRosterMembers(r.Context(), grant.Account, zone.ID)
		if err != nil {
			workError(w, r, err)
			return
		}
		if len(members) > 2000 {
			authError(w, r, http.StatusConflict, "This Zonity exceeds the supported roster size.")
			return
		}
		result.Roster = &officeRoster{Name: zone.Name, Members: members}
	}
	writeAuthJSON(w, http.StatusOK, result)
}

package identity

import (
	"crypto/rand"
	"errors"
	"strings"
	"unicode"

	"appliance-code/sdk/golang/unitlocator"
)

const (
	singleBuildingCode   = "SB"
	maxDirectoryUnits    = 2500
	maxDirectoryPremises = 100
)

var (
	errInvalidUnitDirectory = errors.New("invalid unit directory")
	errUnitDirectoryChanged = errors.New("unit directory changed")
	errUnitUnavailable      = errors.New("unit unavailable")
)

type unitDirectory struct {
	Revision int64         `json:"revision"`
	Layout   string        `json:"layout"`
	Premises []unitPremise `json:"premises"`
}

type unitPremise struct {
	ID    string          `json:"id,omitempty"`
	Code  string          `json:"code"`
	Label string          `json:"label,omitempty"`
	Units []directoryUnit `json:"units"`
}

type directoryUnit struct {
	ID      string `json:"id,omitempty"`
	Portion string `json:"portion"`
	Retired bool   `json:"retired,omitempty"`
}

type memberUnit struct {
	ID      string `json:"id"`
	Portion string `json:"portion"`
	Premise string `json:"premise"`
	Retired bool   `json:"retired,omitempty"`
}

type memberUnitDirectory struct {
	Layout   string              `json:"layout"`
	Premises []memberUnitPremise `json:"premises"`
	Selected *memberUnit         `json:"selected,omitempty"`
}

type memberUnitPremise struct {
	ID    string       `json:"id"`
	Label string       `json:"label"`
	Units []memberUnit `json:"units"`
}

func (p unitPremise) displayLabel() string {
	if p.Label != "" {
		return p.Label
	}
	return p.Code
}

func (d unitDirectory) memberView(selectedID string) memberUnitDirectory {
	view := memberUnitDirectory{Layout: d.Layout, Premises: []memberUnitPremise{}}
	for _, premise := range d.Premises {
		group := memberUnitPremise{ID: premise.ID, Label: premise.displayLabel()}
		for _, unit := range premise.Units {
			choice := memberUnit{ID: unit.ID, Portion: unit.Portion, Premise: group.Label, Retired: unit.Retired}
			if choice.ID == selectedID {
				view.Selected = &choice
			}
			if !unit.Retired {
				group.Units = append(group.Units, choice)
			}
		}
		if len(group.Units) > 0 {
			view.Premises = append(view.Premises, group)
		}
	}
	return view
}

func (d unitDirectory) findUnit(id string) (memberUnit, bool) {
	for _, premise := range d.Premises {
		for _, unit := range premise.Units {
			if unit.ID == id && !unit.Retired {
				return memberUnit{ID: id, Portion: unit.Portion, Premise: premise.displayLabel()}, true
			}
		}
	}
	return memberUnit{}, false
}

// prepareUnitDirectory retains issued identifiers and requires an explicit
// retirement for removed units. The formatter validates each published code.
func prepareUnitDirectory(current, next unitDirectory) (unitDirectory, error) {
	if next.Revision != current.Revision {
		return unitDirectory{}, errUnitDirectoryChanged
	}
	if (next.Layout != "apartment" && next.Layout != "plotted") ||
		(current.Revision != 0 && next.Layout != current.Layout) ||
		len(next.Premises) == 0 || len(next.Premises) > maxDirectoryPremises {
		return unitDirectory{}, errInvalidUnitDirectory
	}

	oldPremises := make(map[string]unitPremise, len(current.Premises))
	oldUnits := make(map[string]struct{})
	for _, premise := range current.Premises {
		oldPremises[premise.ID] = premise
		for _, unit := range premise.Units {
			oldUnits[unit.ID] = struct{}{}
		}
	}
	prefixes := make(map[string]struct{}, len(next.Premises))
	count := 0
	for i := range next.Premises {
		premise := &next.Premises[i]
		_, exists := oldPremises[premise.ID]
		if premise.ID == "" {
			premise.ID = rand.Text()
		} else if !exists {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		delete(oldPremises, premise.ID)

		premise.Label = strings.TrimSpace(premise.Label)
		premise.Code = strings.TrimSpace(premise.Code)
		if premise.Code == "" {
			premise.Code = premise.Label
			if premise.Code == "" && next.Layout == "apartment" && len(next.Premises) == 1 {
				premise.Code = singleBuildingCode
			}
		}
		code, err := unitlocator.New(premise.Code, "1")
		if err != nil || len(code.Premise()) > 64 || len(premise.Label) > 100 ||
			strings.ContainsFunc(premise.Label, unicode.IsControl) {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		premise.Code = code.Premise()
		key := strings.ToUpper(premise.Code)
		if _, duplicate := prefixes[key]; duplicate {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		prefixes[key] = struct{}{}

		count += len(premise.Units)
		if count > maxDirectoryUnits || len(premise.Units) == 0 {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		portions := make(map[string]struct{}, len(premise.Units))
		for j := range premise.Units {
			unit := &premise.Units[j]
			if unit.ID == "" {
				unit.ID = rand.Text()
			} else if _, exists := oldUnits[unit.ID]; !exists {
				return unitDirectory{}, errInvalidUnitDirectory
			}
			delete(oldUnits, unit.ID)

			locator, err := unitlocator.New(premise.Code, unit.Portion)
			if err != nil || len(locator.Portion()) > 32 {
				return unitDirectory{}, errInvalidUnitDirectory
			}
			unit.Portion = locator.Portion()
			key := strings.ToUpper(unit.Portion)
			if _, duplicate := portions[key]; duplicate {
				return unitDirectory{}, errInvalidUnitDirectory
			}
			portions[key] = struct{}{}
		}
	}
	if len(oldPremises) != 0 || len(oldUnits) != 0 {
		return unitDirectory{}, errInvalidUnitDirectory
	}
	next.Revision++
	return next, nil
}

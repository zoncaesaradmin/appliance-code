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
	Name    string `json:"name,omitempty"`
}

type memberUnit struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Retired bool   `json:"retired,omitempty"`
}

type memberUnitDirectory struct {
	Units    []memberUnit `json:"units"`
	Selected *memberUnit  `json:"selected,omitempty"`
}

func (p unitPremise) memberUnit(unit directoryUnit) (memberUnit, error) {
	name, err := unitlocator.Format(p.Code, unit.Portion)
	if err != nil {
		return memberUnit{}, err
	}
	return memberUnit{ID: unit.ID, Name: name, Retired: unit.Retired}, nil
}

func (d *unitDirectory) includePublishedNames() error {
	for i := range d.Premises {
		premise := &d.Premises[i]
		for j := range premise.Units {
			unit := &premise.Units[j]
			name, err := unitlocator.Format(premise.Code, unit.Portion)
			if err != nil {
				return err
			}
			unit.Name = name
		}
	}
	return nil
}

func (d unitDirectory) memberView(selectedID string) (memberUnitDirectory, error) {
	view := memberUnitDirectory{Units: []memberUnit{}}
	for _, premise := range d.Premises {
		for _, unit := range premise.Units {
			if unit.Retired && unit.ID != selectedID {
				continue
			}
			choice, err := premise.memberUnit(unit)
			if err != nil {
				return memberUnitDirectory{}, err
			}
			if choice.ID == selectedID {
				view.Selected = &choice
			}
			if !unit.Retired {
				view.Units = append(view.Units, choice)
			}
		}
	}
	return view, nil
}

func (d unitDirectory) findActiveMemberUnit(id string) (memberUnit, error) {
	for _, premise := range d.Premises {
		for _, unit := range premise.Units {
			if unit.ID == id && !unit.Retired {
				return premise.memberUnit(unit)
			}
		}
	}
	return memberUnit{}, errUnitUnavailable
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
		if len(premise.Code) > 64 || len(premise.Label) > 100 ||
			strings.ContainsFunc(premise.Label, unicode.IsControl) {
			return unitDirectory{}, errInvalidUnitDirectory
		}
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
			unit.Name = "" // Published names are derived for responses from the saved codes.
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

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
	maxDirectoryUnits    = 10000
	maxDirectoryPremises = 2000
	maxDirectoryRules    = 200
)

var (
	errInvalidUnitDirectory = errors.New("invalid unit directory")
	errUnitDirectoryChanged = errors.New("unit directory changed")
	errUnitUnavailable      = errors.New("unit unavailable")
)

type unitDirectory struct {
	Revision         int64            `json:"revision"`
	Layout           string           `json:"layout"`
	Premises         []unitPremise    `json:"premises"`
	SuffixFormat     string           `json:"suffix_format,omitempty"`
	Rules            []unitGeneration `json:"rules,omitempty"`
	ExcludedPrefixes []string         `json:"excluded_prefixes,omitempty"`
	Excluded         []unitPair       `json:"excluded,omitempty"`
	Preview          bool             `json:"preview,omitempty"`
	Generate         *unitGeneration  `json:"generate,omitempty"`
	Reports          []unitReport     `json:"reports,omitempty"`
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
	ID       string `json:"id"`
	Name     string `json:"name"`
	Retired  bool   `json:"retired,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	HasOwner bool   `json:"has_owner,omitempty"`
	HasAdmin bool   `json:"has_admin,omitempty"`
}

type memberUnitDirectory struct {
	HasZonityAdmin        bool         `json:"has_zonity_admin,omitempty"`
	CanRequestZonityAdmin bool         `json:"can_request_zonity_admin"`
	Units                 []memberUnit `json:"units"`
	Selected              *memberUnit  `json:"selected,omitempty"`
	Prefixes              []string     `json:"prefixes,omitempty"`
	SuffixFormat          string       `json:"suffix_format,omitempty"`
	Total                 *int         `json:"total,omitempty"`
	NextOffset            *int         `json:"next_offset,omitempty"`
}

func (p unitPremise) memberUnit(unit directoryUnit) (memberUnit, error) {
	name, err := unitlocator.Format(p.Code, unit.Portion)
	if err != nil {
		return memberUnit{}, err
	}
	return memberUnit{ID: unit.ID, Name: name, Retired: unit.Retired, Prefix: p.Code}, nil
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
	d.sortUnits()
	view := memberUnitDirectory{Units: []memberUnit{}, SuffixFormat: d.SuffixFormat}
	if view.SuffixFormat == "" {
		view.SuffixFormat = "local"
	}
	for _, premise := range d.Premises {
		if !d.prefixExcluded(premise.Code) {
			view.Prefixes = append(view.Prefixes, premise.Code)
		}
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
			if unit.ID == id && !unit.Retired && !d.prefixExcluded(premise.Code) {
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
	if next.SuffixFormat != "" && next.SuffixFormat != "numeric" && next.SuffixFormat != "local" {
		return unitDirectory{}, errInvalidUnitDirectory
	}
	if next.SuffixFormat == "" {
		next.SuffixFormat = current.SuffixFormat
	}
	if len(next.Rules) > maxDirectoryRules || len(next.Excluded) > maxDirectoryUnits || len(next.ExcludedPrefixes) > maxDirectoryPremises {
		return unitDirectory{}, errInvalidUnitDirectory
	}
	next.Reports = nil
	for i := range next.Excluded {
		pair := &next.Excluded[i]
		pair.Prefix = strings.TrimSpace(pair.Prefix)
		value, err := normalizeSuffix(next.SuffixFormat, pair.Suffix)
		if err != nil {
			return unitDirectory{}, err
		}
		pair.Suffix = value
	}
	prefixExclusions := map[string]bool{}
	for i, p := range next.ExcludedPrefixes {
		p = strings.TrimSpace(p)
		if validatePrefix(p) != nil || prefixExclusions[strings.ToUpper(p)] {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		next.ExcludedPrefixes[i] = p
		prefixExclusions[strings.ToUpper(p)] = true
	}
	for _, rule := range next.Rules {
		if err := validateGenerationRule(rule); err != nil {
			return unitDirectory{}, err
		}
	}
	if next.Generate != nil {
		if !next.Preview {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		if err := next.generateUnits(*next.Generate); err != nil {
			return unitDirectory{}, err
		}
		next.Generate = nil
	}
	if (next.Layout != "apartment" && next.Layout != "plotted") ||
		(current.Revision != 0 && next.Layout != current.Layout) ||
		len(next.Premises) == 0 || len(next.Premises) > maxDirectoryPremises {
		return unitDirectory{}, errInvalidUnitDirectory
	}

	oldPremises := make(map[string]unitPremise, len(current.Premises))
	oldUnits := make(map[string]directoryUnit)
	for _, premise := range current.Premises {
		oldPremises[premise.ID] = premise
		for _, unit := range premise.Units {
			oldUnits[unit.ID] = unit
		}
	}
	prefixes := make(map[string]struct{}, len(next.Premises))
	count := 0
	for i := range next.Premises {
		premise := &next.Premises[i]
		if premise.Units == nil {
			premise.Units = []directoryUnit{}
		}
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
		if validatePrefix(premise.Code) != nil || len(premise.Label) > 100 ||
			strings.ContainsFunc(premise.Label, unicode.IsControl) {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		key := strings.ToUpper(premise.Code)
		if _, duplicate := prefixes[key]; duplicate {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		prefixes[key] = struct{}{}

		count += len(premise.Units)
		if count > maxDirectoryUnits {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		portions := make(map[string]struct{}, len(premise.Units))
		for j := range premise.Units {
			unit := &premise.Units[j]
			unit.Name = "" // Published names are derived for responses from the saved codes.
			prior, hadPrior := oldUnits[unit.ID]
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
			if next.SuffixFormat == "numeric" && (!hadPrior || prior.Portion != unit.Portion) {
				value, e := numericSuffix(unit.Portion)
				if e != nil {
					return unitDirectory{}, e
				}
				unit.Portion = value
			}
			key := strings.ToUpper(unit.Portion)
			if next.SuffixFormat == "numeric" {
				if value, e := numericSuffix(unit.Portion); e == nil {
					key = value
				}
			}
			if _, duplicate := portions[key]; duplicate {
				return unitDirectory{}, errInvalidUnitDirectory
			}
			portions[key] = struct{}{}
		}
	}
	if len(oldPremises) != 0 || len(oldUnits) != 0 {
		return unitDirectory{}, errInvalidUnitDirectory
	}
	// Exclusions use canonical names and are kept separate from issued units.
	excluded := map[string]bool{}
	for i := range next.Excluded {
		pair := &next.Excluded[i]
		pair.Prefix = strings.TrimSpace(pair.Prefix)
		if _, ok := prefixes[strings.ToUpper(pair.Prefix)]; !ok {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		value, e := normalizeSuffix(next.SuffixFormat, pair.Suffix)
		if e != nil {
			return unitDirectory{}, e
		}
		pair.Suffix = value
		key := pairKey(pair.Prefix, pair.Suffix)
		if excluded[key] {
			return unitDirectory{}, errInvalidUnitDirectory
		}
		excluded[key] = true
	}
	for _, p := range next.Premises {
		for _, u := range p.Units {
			if !u.Retired && (excluded[pairKey(p.Code, u.Portion)] || prefixExclusions[strings.ToUpper(p.Code)]) {
				return unitDirectory{}, errInvalidUnitDirectory
			}
		}
	}
	next.sortUnits()
	next.Preview = false
	next.Revision++
	return next, nil
}

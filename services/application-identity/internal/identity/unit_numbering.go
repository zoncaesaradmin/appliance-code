package identity

import (
	"cmp"
	"math/big"
	"slices"
	"strings"

	"appliance-code/sdk/golang/unitlocator"
)

// Numeric endpoints are strings so leading zeroes and large valid identifiers
// survive the wire. Expansion is bounded before allocating the result.
type unitRange struct {
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text,omitempty"`
}

type unitGeneration struct {
	Prefixes     []string    `json:"prefixes,omitempty"`
	PrefixRanges []unitRange `json:"prefix_ranges,omitempty"`
	AllPrefixes  bool        `json:"all_prefixes,omitempty"`
	SuffixRanges []unitRange `json:"suffix_ranges,omitempty"`
	Suffixes     []string    `json:"suffixes,omitempty"`
}

type unitPair struct {
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
}

type unitReport struct {
	ID     string `json:"id"`
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
	Name   string `json:"name"`
}

type unitReportResult struct {
	Unit     *memberUnit `json:"unit,omitempty"`
	Reported bool        `json:"reported"`
}

func pairKey(prefix, suffix string) string {
	return strings.ToUpper(prefix) + "\x00" + strings.ToUpper(suffix)
}

func decimal(s string) (*big.Int, bool) {
	if len(s) == 0 || len(s) > 32 || strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		return nil, false
	}
	n, ok := new(big.Int).SetString(s, 10)
	return n, ok
}

func padDigits(s string, width int) string {
	if len(s) < width {
		return strings.Repeat("0", width-len(s)) + s
	}
	return s
}

func numericSuffix(s string) (string, error) {
	n, ok := decimal(strings.TrimSpace(s))
	if !ok || n.Sign() <= 0 {
		return "", errInvalidUnitDirectory
	}
	return padDigits(n.String(), 3), nil
}

func normalizeSuffix(format, s string) (string, error) {
	s = strings.TrimSpace(s)
	if format == "numeric" {
		return numericSuffix(s)
	}
	if len(s) > 32 {
		return "", errInvalidUnitDirectory
	}
	if _, err := unitlocator.New("X", s); err != nil {
		return "", errInvalidUnitDirectory
	}
	return s, nil
}

func rangeBounds(r unitRange, suffix bool) (*big.Int, *big.Int, int64, error) {
	from, to := strings.TrimSpace(r.From), strings.TrimSpace(r.To)
	a, ok := decimal(from)
	b, valid := decimal(to)
	if !ok || !valid || a.Sign() <= 0 || b.Cmp(a) < 0 || (suffix && r.Text != "") {
		return nil, nil, 0, errInvalidUnitDirectory
	}
	count := new(big.Int).Sub(b, a)
	count.Add(count, big.NewInt(1))
	if !count.IsInt64() || count.Int64() > maxDirectoryUnits {
		return nil, nil, 0, errInvalidUnitDirectory
	}
	return a, b, count.Int64(), nil
}

func expandRange(r unitRange, suffix bool) ([]string, error) {
	a, b, count, err := rangeBounds(r, suffix)
	if err != nil {
		return nil, err
	}
	from, to := strings.TrimSpace(r.From), strings.TrimSpace(r.To)
	width := 0
	if suffix {
		width = 3
	} else if len(from) > 1 && from[0] == '0' {
		width = len(from)
	} else if len(to) > 1 && to[0] == '0' {
		width = len(to)
	}
	result := make([]string, 0, count)
	for i := new(big.Int).Set(a); i.Cmp(b) <= 0; i.Add(i, big.NewInt(1)) {
		code := r.Text + padDigits(i.String(), width)
		result = append(result, code)
	}
	return result, nil
}

// Prefix ranges use the complete prefix on both ends. A repeated code
// identifies a single building or plot. Otherwise the range advances a
// letter or the numeric part at the end of a common prefix. Retain the old
// separate text field for previously published generation settings.
func prefixRange(r unitRange, expand bool) ([]string, error) {
	from, to := strings.TrimSpace(r.From), strings.TrimSpace(r.To)
	if r.Text == "" {
		if validatePrefix(from) != nil || validatePrefix(to) != nil {
			return nil, errInvalidUnitDirectory
		}
		if from == to {
			if expand {
				return []string{from}, nil
			}
			return nil, nil
		}
		if len(from) == 1 && len(to) == 1 &&
			((from[0] >= 'A' && from[0] <= 'Z' && to[0] >= 'A' && to[0] <= 'Z') ||
				(from[0] >= 'a' && from[0] <= 'z' && to[0] >= 'a' && to[0] <= 'z')) {
			if from[0] > to[0] {
				return nil, errInvalidUnitDirectory
			}
			if !expand {
				return nil, nil
			}
			codes := make([]string, 0, int(to[0]-from[0])+1)
			for letter := from[0]; letter <= to[0]; letter++ {
				codes = append(codes, string(letter))
			}
			return codes, nil
		}
		digit := func(c rune) bool { return c >= '0' && c <= '9' }
		startText, endText := strings.TrimRightFunc(from, digit), strings.TrimRightFunc(to, digit)
		if startText != endText {
			return nil, errInvalidUnitDirectory
		}
		r = unitRange{Text: startText, From: from[len(startText):], To: to[len(endText):]}
	}
	if _, _, _, err := rangeBounds(r, false); err != nil {
		return nil, err
	}
	if validatePrefix(r.Text+strings.TrimSpace(r.From)) != nil || validatePrefix(r.Text+strings.TrimSpace(r.To)) != nil {
		return nil, errInvalidUnitDirectory
	}
	if !expand {
		return nil, nil
	}
	return expandRange(r, false)
}

func validatePrefix(s string) error {
	if len(s) > 64 {
		return errInvalidUnitDirectory
	}
	if _, err := unitlocator.New(s, "001"); err != nil {
		return errInvalidUnitDirectory
	}
	return nil
}

// Generate into the reviewed draft. Existing and retired units and explicit
// exclusions are never implicitly recreated; a draft can be extended repeatedly.
func (d *unitDirectory) prefixExcluded(prefix string) bool {
	return slices.ContainsFunc(d.ExcludedPrefixes, func(item string) bool { return strings.EqualFold(item, prefix) })
}

func equalGenerationRule(a, b unitGeneration) bool {
	return a.AllPrefixes == b.AllPrefixes && slices.Equal(a.Prefixes, b.Prefixes) && slices.Equal(a.PrefixRanges, b.PrefixRanges) && slices.Equal(a.Suffixes, b.Suffixes) && slices.Equal(a.SuffixRanges, b.SuffixRanges)
}

func validateGenerationRule(rule unitGeneration) error {
	if len(rule.PrefixRanges) > 200 || len(rule.SuffixRanges) > 200 || len(rule.Prefixes) > maxDirectoryPremises || len(rule.Suffixes) > maxDirectoryUnits {
		return errInvalidUnitDirectory
	}
	for _, p := range rule.Prefixes {
		if validatePrefix(strings.TrimSpace(p)) != nil {
			return errInvalidUnitDirectory
		}
	}
	for _, s := range rule.Suffixes {
		if _, err := normalizeSuffix("local", s); err != nil {
			return err
		}
	}
	for _, r := range rule.PrefixRanges {
		if _, err := prefixRange(r, false); err != nil {
			return err
		}
	}
	for _, r := range rule.SuffixRanges {
		if _, _, _, err := rangeBounds(r, true); err != nil {
			return err
		}
	}
	return nil
}

func (d *unitDirectory) generateUnits(rule unitGeneration) error {
	if err := validateGenerationRule(rule); err != nil {
		return err
	}
	prefixes := append([]string{}, rule.Prefixes...)
	if rule.AllPrefixes {
		for _, p := range d.Premises {
			prefixes = append(prefixes, p.Code)
		}
	}
	for _, r := range rule.PrefixRanges {
		codes, e := prefixRange(r, true)
		if e != nil {
			return e
		}
		prefixes = append(prefixes, codes...)
		if len(prefixes) > maxDirectoryUnits {
			return errInvalidUnitDirectory
		}
	}
	if len(prefixes) == 0 {
		return errInvalidUnitDirectory
	}
	portions := append([]string{}, rule.Suffixes...)
	rangeSuffixes := map[string]bool{}
	for _, r := range rule.SuffixRanges {
		codes, e := expandRange(r, true)
		if e != nil {
			return e
		}
		portions = append(portions, codes...)
		for _, code := range codes {
			rangeSuffixes[code] = true
		}
		if len(portions) > maxDirectoryUnits {
			return errInvalidUnitDirectory
		}
	}
	uniqueSuffixes := map[string]string{}
	for _, s := range portions {
		v, e := normalizeSuffix(d.SuffixFormat, s)
		if e != nil {
			return e
		}
		uniqueSuffixes[strings.ToUpper(v)] = v
	}
	suffixes := make([]string, 0, len(uniqueSuffixes))
	for _, s := range uniqueSuffixes {
		suffixes = append(suffixes, s)
	}
	slices.SortFunc(suffixes, naturalCompare)
	index := map[string]int{}
	count := 0
	for i, p := range d.Premises {
		index[strings.ToUpper(p.Code)] = i
		count += len(p.Units)
	}
	excluded := map[string]bool{}
	numericExcluded := map[string]bool{}
	for _, p := range d.Excluded {
		excluded[pairKey(p.Prefix, p.Suffix)] = true
		if value, err := numericSuffix(p.Suffix); err == nil {
			numericExcluded[pairKey(p.Prefix, value)] = true
		}
	}
	seen := map[string]bool{}
	for _, prefix := range prefixes {
		prefix = strings.TrimSpace(prefix)
		if e := validatePrefix(prefix); e != nil {
			return e
		}
		key := strings.ToUpper(prefix)
		if seen[key] || d.prefixExcluded(prefix) {
			continue
		}
		seen[key] = true
		i, exists := index[key]
		if !exists {
			if len(d.Premises) >= maxDirectoryPremises {
				return errInvalidUnitDirectory
			}
			i = len(d.Premises)
			index[key] = i
			d.Premises = append(d.Premises, unitPremise{Code: prefix, Units: []directoryUnit{}})
		}
		p := &d.Premises[i]
		present := map[string]bool{}
		numericPresent := map[string]bool{}
		for _, u := range p.Units {
			present[strings.ToUpper(u.Portion)] = true
			if v, e := numericSuffix(u.Portion); e == nil {
				numericPresent[v] = true
				if d.SuffixFormat == "numeric" {
					present[v] = true
				}
			}
		}
		for _, s := range suffixes {
			// A numeric range must not duplicate an earlier unit that used
			// local padding. Exact legacy entries retain their original identity.
			if present[strings.ToUpper(s)] || excluded[pairKey(p.Code, s)] ||
				(rangeSuffixes[s] && (numericPresent[s] || numericExcluded[pairKey(p.Code, s)])) {
				continue
			}
			if count >= maxDirectoryUnits {
				return errInvalidUnitDirectory
			}
			p.Units = append(p.Units, directoryUnit{Portion: s})
			count++
		}
	}
	if !slices.ContainsFunc(d.Rules, func(old unitGeneration) bool { return equalGenerationRule(old, rule) }) {
		if len(d.Rules) >= maxDirectoryRules {
			return errInvalidUnitDirectory
		}
		d.Rules = append(d.Rules, rule)
	}
	return nil
}

// Compare runs of decimal digits numerically without converting long codes to
// machine integers. Use the original spelling as a stable tie breaker.
func naturalCompare(a, b string) int {
	x, y := []rune(strings.ToUpper(a)), []rune(strings.ToUpper(b))
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		if x[i] >= '0' && x[i] <= '9' && y[j] >= '0' && y[j] <= '9' {
			ii, jj := i, j
			for ii < len(x) && x[ii] >= '0' && x[ii] <= '9' {
				ii++
			}
			for jj < len(y) && y[jj] >= '0' && y[jj] <= '9' {
				jj++
			}
			p, q := strings.TrimLeft(string(x[i:ii]), "0"), strings.TrimLeft(string(y[j:jj]), "0")
			if n := cmp.Compare(len(p), len(q)); n != 0 {
				return n
			}
			if n := strings.Compare(p, q); n != 0 {
				return n
			}
			i, j = ii, jj
			continue
		}
		if n := cmp.Compare(x[i], y[j]); n != 0 {
			return n
		}
		i++
		j++
		if i == len(x) || j == len(y) {
			if n := cmp.Compare(len(x)-i, len(y)-j); n != 0 {
				return n
			}
		}
	}
	if n := cmp.Compare(len(x)-i, len(y)-j); n != 0 {
		return n
	}
	return strings.Compare(a, b)
}

func (d *unitDirectory) sortUnits() {
	slices.SortFunc(d.Premises, func(a, b unitPremise) int { return naturalCompare(a.Code, b.Code) })
	for i := range d.Premises {
		slices.SortFunc(d.Premises[i].Units, func(a, b directoryUnit) int { return naturalCompare(a.Portion, b.Portion) })
	}
}

func (d unitDirectory) previewFrom(current unitDirectory) unitDirectory {
	premises, units := map[string]bool{}, map[string]bool{}
	for _, p := range current.Premises {
		premises[p.ID] = true
		for _, u := range p.Units {
			units[u.ID] = true
		}
	}
	for i := range d.Premises {
		p := &d.Premises[i]
		if !premises[p.ID] {
			p.ID = ""
		}
		for j := range p.Units {
			if !units[p.Units[j].ID] {
				p.Units[j].ID = ""
			}
		}
	}
	d.Revision = current.Revision
	return d
}

// Package unitlocator formats human-facing residential unit locators.
//
// A unit name consists of a premise code and a portion code joined with a
// hyphen. The package deliberately does not know about unit IDs, zonities, or
// persistence; callers provide those values from their own domain model.
package unitlocator

import (
	"errors"
	"strings"
	"unicode"
)

// Separator is the string used between premise and portion codes.
const Separator = "-"

var (
	// ErrPremiseRequired indicates that the premise code is empty.
	ErrPremiseRequired = errors.New("unitlocator: premise is required")
	// ErrPortionRequired indicates that the portion code is empty.
	ErrPortionRequired = errors.New("unitlocator: portion is required")
	// ErrSeparatorInPart indicates that a code contains the reserved display separator.
	ErrSeparatorInPart = errors.New("unitlocator: premise and portion must not contain the display separator")
	// ErrControlCharacter indicates that a code contains a control character.
	ErrControlCharacter = errors.New("unitlocator: premise and portion must not contain control characters")
)

// Locator contains the two codes used to identify a unit to people.
//
// Create a Locator with New so that both parts satisfy the package's input
// rules before they are used by Name.
type Locator struct {
	premise string
	portion string
}

// New validates and returns a locator for the supplied premise and portion
// codes. Leading and trailing whitespace is removed from each code; all other
// characters, including leading zeroes and internal spaces, are preserved.
func New(premise, portion string) (Locator, error) {
	premise, err := normalizePart(premise, ErrPremiseRequired)
	if err != nil {
		return Locator{}, err
	}

	portion, err = normalizePart(portion, ErrPortionRequired)
	if err != nil {
		return Locator{}, err
	}

	return Locator{premise: premise, portion: portion}, nil
}

// Format validates the supplied codes and returns the human-facing unit name.
// For example, Format("T12A", "308") returns "T12A-308".
func Format(premise, portion string) (string, error) {
	locator, err := New(premise, portion)
	if err != nil {
		return "", err
	}

	return locator.Name(), nil
}

// Name returns the human-facing name for the locator, such as "T12A-308" or
// "295-001". The zero value returns an empty string.
func (l Locator) Name() string {
	if l.premise == "" || l.portion == "" {
		return ""
	}

	return l.premise + Separator + l.portion
}

// Premise returns the normalized premise code.
func (l Locator) Premise() string {
	return l.premise
}

// Portion returns the normalized portion code.
func (l Locator) Portion() string {
	return l.portion
}

func normalizePart(value string, required error) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", required
	}
	if strings.Contains(value, Separator) {
		return "", ErrSeparatorInPart
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", ErrControlCharacter
		}
	}
	return value, nil
}

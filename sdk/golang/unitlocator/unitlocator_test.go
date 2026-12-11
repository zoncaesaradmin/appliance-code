package unitlocator_test

import (
	"errors"
	"fmt"
	"testing"

	"appliance-code/sdk/golang/unitlocator"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name     string
		premise  string
		portion  string
		expected string
	}{
		{
			name:     "apartment unit",
			premise:  "T12A",
			portion:  "308",
			expected: "T12A-308",
		},
		{
			name:     "plot home preserves leading zeroes",
			premise:  "295",
			portion:  "001",
			expected: "295-001",
		},
		{
			name:     "outer whitespace is trimmed",
			premise:  " T12A ",
			portion:  " 308 ",
			expected: "T12A-308",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := unitlocator.Format(tt.premise, tt.portion)
			if err != nil {
				t.Fatalf("Format() error = %v", err)
			}
			if got != tt.expected {
				t.Fatalf("Format() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestFormatRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		call func() error
		want error
	}{
		{
			name: "empty premise",
			call: func() error {
				_, err := unitlocator.Format("", "308")
				return err
			},
			want: unitlocator.ErrPremiseRequired,
		},
		{
			name: "empty portion",
			call: func() error {
				_, err := unitlocator.Format("T12A", "")
				return err
			},
			want: unitlocator.ErrPortionRequired,
		},
		{
			name: "separator in premise",
			call: func() error {
				_, err := unitlocator.Format("T-12A", "308")
				return err
			},
			want: unitlocator.ErrSeparatorInPart,
		},
		{
			name: "control character in portion",
			call: func() error {
				_, err := unitlocator.Format("T12A", "30\n8")
				return err
			},
			want: unitlocator.ErrControlCharacter,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.call(); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLocator(t *testing.T) {
	locator, err := unitlocator.New(" T12A ", " 308 ")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := locator.Name(); got != "T12A-308" {
		t.Fatalf("Name() = %q, want %q", got, "T12A-308")
	}
	if got := locator.Premise(); got != "T12A" {
		t.Fatalf("Premise() = %q, want %q", got, "T12A")
	}
	if got := locator.Portion(); got != "308" {
		t.Fatalf("Portion() = %q, want %q", got, "308")
	}
}

func TestLocatorZeroValue(t *testing.T) {
	var locator unitlocator.Locator
	if got := locator.Name(); got != "" {
		t.Fatalf("Name() = %q, want empty string", got)
	}
}

func ExampleFormat() {
	name, err := unitlocator.Format("T12A", "308")
	if err != nil {
		panic(err)
	}
	fmt.Println(name)
	// Output: T12A-308
}

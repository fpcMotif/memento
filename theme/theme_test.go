package theme

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Accents are the brand/semantic hues (per docs/DESIGN.md §1): they must hold
// contrast on both a near-black and a near-white terminal, so they never flip
// between the dark and light value of the pair.
func TestAccentsNeverFlip(t *testing.T) {
	accents := map[string]lipgloss.AdaptiveColor{
		"Accent":      Accent,
		"Accent2":     Accent2,
		"BorderFocus": BorderFocus,
		"Success":     Success,
		"Warning":     Warning,
		"Error":       Error,
		"Info":        Info,
		// Again/Good/Easy are hot-pink/violet/aqua accents; Hard is the ramp's
		// deliberate neutral stop and is checked separately below.
		"Grade[0] (again)": Grade[0],
		"Grade[2] (good)":  Grade[2],
		"Grade[3] (easy)":  Grade[3],
	}
	for name, c := range accents {
		if c.Dark != c.Light {
			t.Errorf("%s is an accent token but Dark (%s) != Light (%s); accents must hold across both terminals", name, c.Dark, c.Light)
		}
	}
}

// Hard is the ramp's neutral stop — "= dim" per docs/DESIGN.md — so unlike its
// three ramp siblings it is expected to adapt, not hold constant.
func TestGradeHardAliasesDim(t *testing.T) {
	if Grade[1] != Dim {
		t.Errorf("Grade[1] (hard) should alias Dim, got %+v vs %+v", Grade[1], Dim)
	}
}

// Greys/neutrals are exactly the tokens that must adapt — a value that never
// changes between dark and light silently turns into an unreadable-on-one-of-
// them literal, which is the bug this ticket exists to fix.
func TestGreysAndNeutralsAdapt(t *testing.T) {
	neutrals := map[string]lipgloss.AdaptiveColor{
		"Text":       Text,
		"Dim":        Dim,
		"Dimmer":     Dimmer,
		"Track":      Track,
		"BorderIdle": BorderIdle,
		"SelRow":     SelRow,
	}
	for name, c := range neutrals {
		if c.Dark == c.Light {
			t.Errorf("%s should adapt between dark and light terminals, but both values are %s", name, c.Dark)
		}
	}
}

// The grade ramp is a deliberate hue journey (again -> hard -> good -> easy);
// if two stops collide, the ramp stops reading as a temperature gradient —
// checked in both themes, since Hard is the one stop that actually changes
// hex between them.
func TestGradeRampIsFourDistinctHues(t *testing.T) {
	check := func(theme string, get func(lipgloss.AdaptiveColor) string) {
		seen := map[string]int{}
		for _, c := range Grade {
			seen[get(c)]++
		}
		for hex, count := range seen {
			if count > 1 {
				t.Errorf("[%s] grade ramp reuses hue %s across %d grades; each grade must be visually distinct", theme, hex, count)
			}
		}
	}
	check("dark", func(c lipgloss.AdaptiveColor) string { return c.Dark })
	check("light", func(c lipgloss.AdaptiveColor) string { return c.Light })
}

// Every token must actually carry two non-empty hex values — an empty string
// silently renders as "no color set" rather than failing loudly.
func TestEveryTokenHasBothValues(t *testing.T) {
	all := map[string]lipgloss.AdaptiveColor{
		"Accent":      Accent,
		"Accent2":     Accent2,
		"Text":        Text,
		"Dim":         Dim,
		"Dimmer":      Dimmer,
		"Track":       Track,
		"BorderIdle":  BorderIdle,
		"BorderFocus": BorderFocus,
		"Success":     Success,
		"Warning":     Warning,
		"Error":       Error,
		"Info":        Info,
		"SelRow":      SelRow,
	}
	for name, c := range all {
		if c.Dark == "" || c.Light == "" {
			t.Errorf("%s is missing a dark or light value: %+v", name, c)
		}
	}
	for i, c := range Grade {
		if c.Dark == "" || c.Light == "" {
			t.Errorf("Grade[%d] is missing a dark or light value: %+v", i, c)
		}
	}
}

// error/info/borderFocus are documented aliases (= accent, = grade-easy, =
// accent) rather than independent hues — fewer hues, more meaning per hue.
func TestSemanticAliasesMatchTheirCanonicalToken(t *testing.T) {
	if Error != Accent {
		t.Errorf("Error should alias Accent, got %+v vs %+v", Error, Accent)
	}
	if BorderFocus != Accent {
		t.Errorf("BorderFocus should alias Accent, got %+v vs %+v", BorderFocus, Accent)
	}
	if Info != Grade[3] {
		t.Errorf("Info should alias Grade[3] (easy/aqua), got %+v vs %+v", Info, Grade[3])
	}
}

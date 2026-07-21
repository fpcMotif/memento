// Package theme owns memento's canonical palette — the Charm Native palette,
// one dark/light pair per token — so every Lip Gloss view reads a token
// rather than declaring its own colour literal. See docs/DESIGN.md §1 for the
// full rationale; this file is that section's "canonical token module" made
// real.
//
// Two rules carry the identity: accents (brand + grade hues) never flip
// between a dark and a light terminal, and only the greys/neutrals adapt.
// lipgloss.AdaptiveColor resolves each pair against the terminal's detected
// background automatically, so a view that reads a token needs no branching
// of its own.
package theme

import "github.com/charmbracelet/lipgloss"

// adapt is shorthand for a dark/light pair. Accents pass the same value
// twice, so the intent — "this hue never flips" — is visible at the call
// site rather than left to the reader to notice both args match.
func adapt(dark, light string) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Dark: dark, Light: light}
}

var (
	Accent  = adapt("#FF5FAF", "#FF5FAF") // Charm hot pink — brand, focus, hero
	Accent2 = adapt("#A550DF", "#A550DF") // electric violet — secondary, correct

	Text   = adapt("#EDEAF5", "#221B2B") // primary reading
	Dim    = adapt("#8B85A0", "#6E667F") // labels, counts, help keys
	Dimmer = adapt("#2A2438", "#C9C2D6") // separators, disabled, ghosts

	// Track is the unfilled run of a progress rule. Dimmer sits a hair off the
	// terminal ground — right for hairlines, wrong here, since a track that
	// vanishes turns a proportion back into a bare quantity.
	Track = adapt("#4A4160", "#B3A9C4")

	BorderIdle  = adapt("#2A2438", "#C9C2D6")
	BorderFocus = Accent

	// Grade is the temperature ramp: again (hot) -> hard (neutral) -> good
	// (correct) -> easy (cool). Order is load-bearing — index directly by
	// srs.Grade (Again=0 ... Easy=3), as every call site already does.
	Grade = [4]lipgloss.AdaptiveColor{
		Accent,                      // again — hot pink
		Dim,                         // hard  — neutral
		Accent2,                     // good  — violet
		adapt("#00E5C0", "#00E5C0"), // easy  — aqua
	}

	Success = adapt("#ECFD65", "#ECFD65") // acid lime — spent once
	Warning = adapt("#E0A458", "#E0A458")
	Error   = Accent
	Info    = Grade[3]
	SelRow  = adapt("#241B2E", "#FBE7F3")
)

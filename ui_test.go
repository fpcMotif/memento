package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// The bar is composed into bordered, centred layouts, so a string that does not
// occupy exactly the width it was asked for pushes everything around it out of
// alignment.
func TestProgressBarOccupiesExactlyItsDeclaredWidth(t *testing.T) {
	for _, width := range []int{20, 32, 48, 64, 80} {
		for done := 0; done <= 12; done++ {
			got := lipgloss.Width(progressBar(width, done, 12))
			if got != width {
				t.Errorf("progressBar(%d, %d, 12) rendered %d cells, want %d", width, done, got, width)
			}
		}
	}
}

// A long count in a narrow terminal can want more room than the whole component
// has. Overflowing by even one cell tears every layout composed around it.
func TestProgressBarDoesNotOverflowWhenTheCountCrowdsIt(t *testing.T) {
	cases := []struct{ width, done, total int }{
		{8, 999, 999},
		{8, 0, 9999},
		{9, 1234, 5678},
		{10, 100000, 100000},
		{12, 87654, 99999},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("w%d_%d/%d", c.width, c.done, c.total), func(t *testing.T) {
			if got := lipgloss.Width(progressBar(c.width, c.done, c.total)); got != c.width {
				t.Errorf("rendered %d cells, want exactly %d", got, c.width)
			}
		})
	}
}

// Both ends of the range have to read unambiguously: an empty session must not
// look like a rendering fault, and a finished one must look finished.
func TestProgressFillAtTheExtremes(t *testing.T) {
	const cells = 20
	if got := progressFill(cells, 0, 12); got != 0 {
		t.Errorf("no progress filled %d cells, want 0", got)
	}
	if got := progressFill(cells, 12, 12); got != cells {
		t.Errorf("complete progress filled %d cells, want %d", got, cells)
	}
}

// Rounding must never misreport: started is not "empty", and unfinished is not
// "done". An off-by-one cell is preferable to either lie.
func TestProgressFillNeverMisreports(t *testing.T) {
	const cells = 20

	// One card of a long session is a tiny fraction, but it is not zero.
	if got := progressFill(cells, 1, 500); got < 1 {
		t.Errorf("started session filled %d cells, want at least 1", got)
	}
	// One card short of done rounds up to full, but must not claim completion.
	if got := progressFill(cells, 499, 500); got >= cells {
		t.Errorf("unfinished session filled %d of %d cells, want fewer than all", got, cells)
	}
}

func TestProgressFillIsProportional(t *testing.T) {
	const cells = 20
	if got := progressFill(cells, 5, 10); got != 10 {
		t.Errorf("half progress filled %d cells, want 10", got)
	}
	if got := progressFill(cells, 15, 20); got != 15 {
		t.Errorf("three-quarter progress filled %d cells, want 15", got)
	}
}

// Sessions can report odd counts while a card is requeued, and the terminal can
// be dragged very narrow; neither may panic or produce a negative repeat.
func TestProgressBarSurvivesDegenerateInput(t *testing.T) {
	cases := []struct{ width, done, total int }{
		{40, 0, 0},
		{40, 5, 0},
		{40, 9, 3},
		{40, -1, 10},
		{40, 5, -10},
		{1, 3, 10},
		{0, 3, 10},
		{-5, 3, 10},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("w%d_%d/%d", c.width, c.done, c.total), func(t *testing.T) {
			got := progressBar(c.width, c.done, c.total) // must not panic
			if lipgloss.Width(got) < 0 {
				t.Errorf("negative width for %+v", c)
			}
		})
	}
}

// The count is what turns a proportion into a position, so it is part of the
// component rather than something each layout remembers to add.
func TestProgressBarCarriesItsCount(t *testing.T) {
	if got := progressBar(40, 4, 12); !strings.Contains(got, "4/12") {
		t.Errorf("bar omits its done/total count: %q", got)
	}
}

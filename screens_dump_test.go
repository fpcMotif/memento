package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"memento/render"
	"memento/srs"
)

// TestDumpScreens prints real View() output for each screen, so the TUI can be
// eyeballed without a TTY. It is a dev tool, not an assertion: skipped unless
// MEMENTO_DUMP is set.
//
//	MEMENTO_DUMP=1 go test -run DumpScreens -v .
func TestDumpScreens(t *testing.T) {
	if os.Getenv("MEMENTO_DUMP") == "" {
		t.Skip("set MEMENTO_DUMP=1 to dump rendered screens")
	}

	const w, h = 84, 26

	base := func() model {
		m := initialModel()
		// Pin the source floor so the dump is readable text rather than
		// Kitty escape sequences (which only render inside Ghostty/Kitty).
		m.renderer = render.SourceRenderer{}
		m.caps = render.Capabilities{Graphics: render.GraphicsNone}
		m.width, m.height = w, h
		return m
	}

	// The Calculus deck is the math one.
	deck := len(Decks) - 1

	review := func(side reviewSide, v variant) model {
		m := base()
		m.now = time.Now()
		m.activeDeck = deck
		m.session = srs.NewSession(Decks[deck].Cards, m.now, 10)
		m.screen = screenReview
		m.side = side
		m.variant = v
		return m
	}

	summary := func() model {
		m := review(sideQuestion, variantZen)
		for _, g := range []srs.Grade{srs.Good, srs.Easy, srs.Again, srs.Good, srs.Hard} {
			m.session = m.session.Answer(g, m.now)
		}
		m.screen = screenSummary
		return m
	}

	explaining := func(state explainPanelState) model {
		m := review(sideAnswer, variantZen)
		m = m.startExplain() // builds explainReq from the current card's raw source
		m.explainPanel = state
		switch state {
		case explainShown:
			m.explainMD = "## Why this works\n\nThe Gaussian integral squares to a polar-coordinate " +
				"double integral that separates cleanly, which is the standard trick:\n\n" +
				"- switch to polar coordinates\n- the Jacobian contributes `r`\n- integrate `r` first\n\n" +
				"That is a longer explanation than the panel's default height, on purpose, to check scrolling."
		case explainErrored:
			m.explainErrMsg = "no assistant configured · set MEMENTO_EXPLAIN_CMD"
		}
		return m
	}

	shots := []struct {
		name string
		m    model
	}{
		{"1. Deck list", base()},
		{"2. Review — question (Zen)", review(sideQuestion, variantZen)},
		{"3. Review — answer (Zen)", review(sideAnswer, variantZen)},
		{"3a. Explain — confirm", explaining(explainConfirming)},
		{"3b. Explain — loading", explaining(explainLoading)},
		{"3c. Explain — shown", explaining(explainShown)},
		{"3d. Explain — errored", explaining(explainErrored)},
		{"4. Review — answer (Cockpit)", review(sideAnswer, variantCockpit)},
		{"5. Review — answer (Ticker)", review(sideAnswer, variantTicker)},
		{"6. Summary", summary()},
	}

	for _, s := range shots {
		fmt.Printf("\n\x1b[0m===== %s =====\n%s\n", s.name, s.m.View())
	}
}

func TestDiagKitty(t *testing.T) {
	if os.Getenv("MEMENTO_DIAG") == "" {
		t.Skip("diag only")
	}
	m := initialModel()
	m.caps = render.Capabilities{Graphics: render.GraphicsKitty}
	m.renderer = render.Router{Typst: render.TypstRenderer{Bin: "typst", Runner: render.ExecRunner{}}, Fallback: render.SourceRenderer{}}
	m.cell = render.CellMetrics{WidthPx: 8, HeightPx: 17}
	m.width, m.height = 120, 30
	deck := len(Decks) - 1
	m.now = time.Now()
	m.activeDeck = deck
	m.session = srs.NewSession(Decks[deck].Cards, m.now, 10)
	m.screen, m.side = screenReview, sideAnswer
	// resolve both sides synchronously through the real pipeline
	for _, side := range []reviewSide{sideQuestion, sideAnswer} {
		if cmd := m.renderSide(Decks[deck].Cards[0], side); cmd != nil {
			if msg, ok := cmd().(mathReadyMsg); ok {
				m.mathOut[msg.key] = msg.out
			}
		}
	}
	v := m.View()
	fmt.Printf("APC sequences in one frame: %d\n", strings.Count(v, "\x1b_G"))
	fmt.Printf("carries an image id (i=): %v\n", strings.Contains(v, "i="))
	fmt.Printf("deletes prior placements (a=d): %v\n", strings.Contains(v, "a=d"))
}

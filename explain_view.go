// The explain overlay's view: a panel that composes beside the card (or, on
// a narrow terminal, below it) rather than replacing it, so the question,
// the answer and the explanation can all be read together. Long answers are
// rendered as terminal markdown via Glamour — the markdown path named in
// docs/SPEC.md §6.2 — and windowed to scroll rather than truncated.
package main

import (
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// explainPanelWidth is the overlay's fixed content width. Narrower crowds
// wrapped markdown; wider starts to compete with the card for the screen's
// one hero, and the panel is deliberately secondary (DESIGN.md's one-hero
// rule).
const explainPanelWidth = 44

// minCardWidthForSideBySide is the smallest the card can get and still read
// as the hero rather than a sliver. Below it the panel drops beneath the
// card instead of squeezing in beside it.
const minCardWidthForSideBySide = 30

// explainLayout decides how much width the card gets and whether the panel
// sits beside it or below it, so the two never overflow the terminal
// between them.
func explainLayout(w int) (cardWidth int, sideBySide bool) {
	remaining := w - explainPanelWidth - 1 // 1-cell gutter
	if remaining >= minCardWidthForSideBySide {
		return remaining, true
	}
	return w, false
}

// withExplainPanel composes the overlay onto an already-rendered review
// body. Hidden is a no-op, so every call site can apply it unconditionally.
func withExplainPanel(m model, body string, w, h int) string {
	if m.explainPanel == explainHidden {
		return body
	}
	_, sideBySide := explainLayout(w)
	panel := renderExplainPanel(m, w, h)
	if sideBySide {
		// Center rather than Top: the Zen body is placed to fill the full
		// height and centers its card within that, so a top-aligned panel
		// would read as floating above the card rather than beside it.
		return lipgloss.JoinHorizontal(lipgloss.Center, body, " ", panel)
	}
	return lipgloss.JoinVertical(lipgloss.Center, body, "", panel)
}

func renderExplainPanel(m model, w, h int) string {
	width := clampMin(min(explainPanelWidth, w-4), 20)
	innerWidth := clampMin(width-6, 14)
	bodyHeight := clampMin(h-12, 4)

	title := boldStyle.Foreground(colorViolet).Render(explainTitle(m.explainPanel))
	body := explainBody(m, innerWidth, bodyHeight)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorViolet). // accent2 — an overlay, not the hero
		Padding(1, 2).
		Width(width).
		Render(title + "\n\n" + body)
}

func explainTitle(s explainPanelState) string {
	if s == explainConfirming {
		return "send to assistant?"
	}
	if s == explainLoading {
		return "explaining…"
	}
	return "explanation"
}

// explainBody renders the panel's content for its current state, plus the
// contextual keys valid right now — mirroring the mode-aware status bar's
// "keys for this mode only" discipline at panel scale.
func explainBody(m model, innerWidth, bodyHeight int) string {
	switch m.explainPanel {
	case explainConfirming:
		prompt := lipgloss.NewStyle().Width(innerWidth).Foreground(colorDim).Render(m.explainReq.Prompt())
		return prompt + "\n\n" + dimStyle.Render("y send · n/esc cancel")
	case explainLoading:
		return dimStyle.Render("⠋ asking…") + "\n\n" + dimStyle.Render("esc cancel")
	case explainShown:
		md := scrollableMarkdown(m.explainMD, innerWidth, bodyHeight, m.explainScroll, m.theme.Dark)
		return md + "\n\n" + dimStyle.Render("↑↓/jk scroll · esc dismiss")
	case explainErrored:
		msg := lipgloss.NewStyle().Foreground(colorPink).Render("⚠ " + m.explainErrMsg)
		return msg + "\n\n" + dimStyle.Render("esc dismiss")
	}
	return ""
}

// renderMarkdown formats src for reading rather than showing it as raw
// markup. A render failure (never observed in practice, but Glamour returns
// an error rather than panicking) falls back to the raw source, which is
// always at least legible.
func renderMarkdown(src string, width int, dark bool) string {
	style := "dark"
	if !dark {
		style = "light"
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(style),
		glamour.WithWordWrap(clampMin(width, 20)),
	)
	if err != nil {
		return src
	}
	out, err := r.Render(src)
	if err != nil {
		return src
	}
	return strings.TrimRight(out, "\n")
}

// scrollableMarkdown renders src for reading and returns the height-line
// window starting at scroll. scroll is clamped at both ends: it can never
// run past the top, and it can never run past the point where the last line
// is on screen — length is not truncation, but it is not infinite either.
func scrollableMarkdown(src string, width, height, scroll int, dark bool) string {
	rendered := renderMarkdown(src, width, dark)
	if height <= 0 {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	maxScroll := max(len(lines)-height, 0)
	scroll = min(max(scroll, 0), maxScroll)
	end := min(scroll+height, len(lines))
	return strings.Join(lines[scroll:end], "\n")
}

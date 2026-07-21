package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"memento/srs"
)

// ---- palette (Crush-inspired) ----

var (
	colorPurple  = lipgloss.Color("#7D56F4")
	colorMagenta = lipgloss.Color("#F25D94")
	colorDim     = lipgloss.Color("#666666")
	colorDimmer  = lipgloss.Color("#3A3A3A")
	colorText    = lipgloss.Color("#DDDDDD")
	colorEasy    = lipgloss.Color("#9F80FF")
	colorHard    = lipgloss.Color("#999999")
)

var (
	appNameStyle   = lipgloss.NewStyle().Bold(true).Foreground(colorPurple)
	deckNameStyle  = lipgloss.NewStyle().Foreground(colorDim)
	helpBarStyle   = lipgloss.NewStyle().Foreground(colorDim)
	dimStyle       = lipgloss.NewStyle().Foreground(colorDim)
	accentStyle    = lipgloss.NewStyle().Foreground(colorPurple)
	secondaryStyle = lipgloss.NewStyle().Foreground(colorMagenta)
	boldStyle      = lipgloss.NewStyle().Bold(true)
)

const helpText = "space flip · 1-4 grade · v variant · esc decks · q quit"

var gradeLabels = [4]string{"1 Again", "2 Hard", "3 Good", "4 Easy"}
var gradeColors = [4]lipgloss.Color{colorMagenta, colorHard, colorPurple, colorEasy}

// ---- shared helpers ----

func clampMin(n, min int) int {
	if n < min {
		return min
	}
	return n
}

// termSize returns usable terminal dimensions, falling back to sane
// defaults before the first tea.WindowSizeMsg arrives.
func termSize(m model) (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

func header(deckName string) string {
	title := appNameStyle.Render("memento")
	if deckName != "" {
		title += "  " + deckNameStyle.Render(deckName)
	}
	return title
}

func helpBar(w int, text string) string {
	return helpBarStyle.Width(clampMin(w, 1)).Render(text)
}

// padToBottom pads content with blank lines so following content (e.g. the
// help bar) sits near the bottom of the terminal. No-op if content already
// exceeds the target height.
func padToBottom(content string, targetHeight int) string {
	lines := strings.Count(content, "\n") + 1
	pad := targetHeight - lines
	if pad < 0 {
		pad = 0
	}
	return content + strings.Repeat("\n", pad)
}

func progressBar(width, done, total int) string {
	width = clampMin(width, 4)
	if total <= 0 {
		total = 1
	}
	frac := float64(done) / float64(total)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	filled := int(frac * float64(width))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	empty := width - filled
	filledStr := lipgloss.NewStyle().Foreground(colorPurple).Render(strings.Repeat("█", filled))
	emptyStr := lipgloss.NewStyle().Foreground(colorDimmer).Render(strings.Repeat("░", empty))
	return filledStr + emptyStr
}

func deckCounts(d Deck, now time.Time) (due, newCount int) {
	for _, c := range d.Cards {
		if c.State == srs.StateNew {
			newCount++
			continue
		}
		if !c.Due.After(now) {
			due++
		}
	}
	return
}

func statusBar(m model, w int) string {
	label := fmt.Sprintf("variant %s · %s", variantLetter(m.variant), variantName(m.variant))
	return helpBar(w, label+"  ·  "+helpText)
}

func variantLetter(v variant) string {
	switch v {
	case variantZen:
		return "A"
	case variantCockpit:
		return "B"
	default:
		return "C"
	}
}

func variantName(v variant) string {
	switch v {
	case variantZen:
		return "Zen"
	case variantCockpit:
		return "Cockpit"
	default:
		return "Ticker"
	}
}

// ---- decks screen ----

func renderDecks(m model) string {
	w, h := termSize(m)
	now := time.Now()

	var b strings.Builder
	b.WriteString(header(""))
	b.WriteString("\n\n")

	for i, d := range Decks {
		due, newC := deckCounts(d, now)
		total := len(d.Cards)
		line := fmt.Sprintf("%-20s due %-3d new %-3d total %-3d", d.Name, due, newC, total)

		style := lipgloss.NewStyle().Foreground(colorText)
		prefix := "  "
		if i == m.deckCursor {
			style = lipgloss.NewStyle().Foreground(colorPurple).Bold(true)
			prefix = "▸ "
		}
		b.WriteString(style.Render(prefix + line))
		b.WriteString("\n")
	}

	body := lipgloss.NewStyle().Padding(1, 2).Render(b.String())
	help := helpBar(w, "↑↓/jk move · enter study · q quit")

	return padToBottom(body, clampMin(h-2, 3)) + "\n" + help
}

// ---- review screen ----

func renderReview(m model) string {
	w, h := termSize(m)
	card, ok := m.session.Current()
	if !ok {
		return padToBottom(header(""), clampMin(h-2, 3)) + "\n" + statusBar(m, w)
	}

	deckName := ""
	if m.activeDeck >= 0 && m.activeDeck < len(Decks) {
		deckName = Decks[m.activeDeck].Name
	}

	// Resolve each side through the render seam: plain text passes through,
	// math fields show their placed render (source floor until it lands).
	front := m.fieldText(card, sideQuestion)
	back := m.fieldText(card, sideAnswer)

	var body string
	switch m.variant {
	case variantZen:
		body = renderZen(m, card, front, back, w, h, deckName)
	case variantCockpit:
		body = renderCockpit(m, card, front, back, w, h, deckName)
	default:
		body = renderTicker(m, card, front, back, w, h, deckName)
	}

	return padToBottom(body, clampMin(h-2, 3)) + "\n" + statusBar(m, w)
}

// variant A: Zen — centered, minimal chrome, thin progress bar, pill previews.
func renderZen(m model, card srs.Card, front, back string, w, h int, deckName string) string {
	stats := m.session.Stats()
	totalCount := stats.Done + stats.Remaining
	bar := progressBar(clampMin(w/2, 10), stats.Done, clampMin(totalCount, 1))

	cardWidth := clampMin(w*2/3, 24)
	textStyle := lipgloss.NewStyle().Width(clampMin(cardWidth-6, 10)).Align(lipgloss.Center)

	var cardBody string
	if m.side == sideQuestion {
		cardBody = textStyle.Render(front)
	} else {
		q := textStyle.Foreground(colorDim).Render(front)
		a := textStyle.Bold(true).Render(back)
		cardBody = q + "\n\n" + a
	}

	cardBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPurple).
		Padding(1, 3).
		Width(cardWidth).
		Align(lipgloss.Center).
		Render(cardBody)

	parts := []string{header(deckName), "", bar, "", cardBox}
	if m.side == sideAnswer {
		parts = append(parts, "", renderPillsRow(srs.Preview(card, m.now)))
	}

	block := lipgloss.JoinVertical(lipgloss.Center, parts...)
	return lipgloss.Place(w, clampMin(h-2, 6), lipgloss.Center, lipgloss.Center, block)
}

func renderPillsRow(preview [4]time.Duration) string {
	pills := make([]string, 4)
	for i := range pills {
		style := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(gradeColors[i]).
			Padding(0, 2).
			Align(lipgloss.Center)
		pills[i] = style.Render(gradeLabels[i] + "\n" + srs.FormatIvl(preview[i]))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, pills[0], " ", pills[1], " ", pills[2], " ", pills[3])
}

// variant B: Cockpit — two panes, card left, live stats right. Dense.
func renderCockpit(m model, card srs.Card, front, back string, w, h int, deckName string) string {
	stats := m.session.Stats()
	innerH := clampMin(h-6, 6)

	leftW := clampMin(w*6/10-2, 18)
	rightW := clampMin(w-leftW-5, 16)

	textStyle := lipgloss.NewStyle().Width(clampMin(leftW-4, 10))
	var cardBody string
	if m.side == sideQuestion {
		cardBody = textStyle.Render(front)
	} else {
		cardBody = textStyle.Foreground(colorDim).Render(front) + "\n\n" +
			textStyle.Bold(true).Render(back) + "\n\n" +
			renderPreviewLines(srs.Preview(card, m.now))
	}

	left := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPurple).
		Padding(1, 2).
		Width(leftW).
		Height(innerH).
		Render(cardBody)

	statLines := []string{
		boldStyle.Foreground(colorPurple).Render("session"),
		fmt.Sprintf("remaining  %d", stats.Remaining),
		fmt.Sprintf("done       %d", stats.Done),
		fmt.Sprintf("again      %d", stats.Again),
		"",
		fmt.Sprintf("again %-3d hard %d", stats.PerGrade[0], stats.PerGrade[1]),
		fmt.Sprintf("good  %-3d easy %d", stats.PerGrade[2], stats.PerGrade[3]),
		"",
		boldStyle.Foreground(colorMagenta).Render("card"),
		fmt.Sprintf("ef       %.2f", card.EF),
		fmt.Sprintf("ivl      %s", srs.FormatIvl(card.Interval)),
		fmt.Sprintf("lapses   %d", card.Lapses),
		fmt.Sprintf("reps     %d", card.Reps),
	}
	right := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorDim).
		Padding(1, 2).
		Width(rightW).
		Height(innerH).
		Render(strings.Join(statLines, "\n"))

	panes := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	return lipgloss.JoinVertical(lipgloss.Left, header(deckName), "", panes)
}

func renderPreviewLines(preview [4]time.Duration) string {
	lines := make([]string, 4)
	for i := range lines {
		lines[i] = lipgloss.NewStyle().Foreground(gradeColors[i]).
			Render(fmt.Sprintf("%-8s %s", gradeLabels[i], srs.FormatIvl(preview[i])))
	}
	return strings.Join(lines, "\n")
}

// variant C: Ticker — full-width stacked, heavy divider, segmented grade bar.
func renderTicker(m model, card srs.Card, front, back string, w, h int, deckName string) string {
	stats := m.session.Stats()
	totalCount := stats.Done + stats.Remaining
	bar := progressBar(clampMin(w-20, 10), stats.Done, clampMin(totalCount, 1))
	headerStrip := bar + "  " + dimStyle.Render(fmt.Sprintf("%d/%d", stats.Done, totalCount))

	divider := dimStyle.Render(strings.Repeat("━", clampMin(w-2, 10)))
	qBlock := lipgloss.NewStyle().Width(clampMin(w-4, 10)).Bold(true).Render(front)

	body := []string{header(deckName), "", headerStrip, "", qBlock}

	if m.side == sideAnswer {
		aBlock := lipgloss.NewStyle().Width(clampMin(w-4, 10)).Foreground(colorEasy).Render(back)
		body = append(body, "", divider, "", aBlock, "", renderSegmentedBar(srs.Preview(card, m.now)))
	}

	return lipgloss.JoinVertical(lipgloss.Left, body...)
}

func renderSegmentedBar(preview [4]time.Duration) string {
	var b strings.Builder
	sep := dimStyle.Render(" | ")
	b.WriteString(dimStyle.Render("["))
	for i := range gradeLabels {
		if i > 0 {
			b.WriteString(sep)
		}
		seg := fmt.Sprintf("%s %s", gradeLabels[i], srs.FormatIvl(preview[i]))
		b.WriteString(lipgloss.NewStyle().Foreground(gradeColors[i]).Render(seg))
	}
	b.WriteString(dimStyle.Render("]"))
	return b.String()
}

// ---- summary screen ----

func renderSummary(m model) string {
	w, h := termSize(m)
	stats := m.session.Stats()
	totalAnswers := stats.PerGrade[0] + stats.PerGrade[1] + stats.PerGrade[2] + stats.PerGrade[3]
	againRate := 0.0
	if totalAnswers > 0 {
		againRate = float64(stats.PerGrade[0]) / float64(totalAnswers) * 100
	}

	deckName := ""
	if m.activeDeck >= 0 && m.activeDeck < len(Decks) {
		deckName = Decks[m.activeDeck].Name
	}

	lines := []string{
		appNameStyle.Render("session complete"),
		deckNameStyle.Render(deckName),
		"",
		fmt.Sprintf("cards reviewed   %d", totalAnswers),
		secondaryStyle.Render(fmt.Sprintf("again            %d", stats.PerGrade[0])),
		fmt.Sprintf("hard             %d", stats.PerGrade[1]),
		accentStyle.Render(fmt.Sprintf("good             %d", stats.PerGrade[2])),
		fmt.Sprintf("easy             %d", stats.PerGrade[3]),
		"",
		fmt.Sprintf("again-rate       %.0f%%", againRate),
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPurple).
		Padding(1, 4).
		Render(strings.Join(lines, "\n"))

	body := lipgloss.Place(w, clampMin(h-2, 6), lipgloss.Center, lipgloss.Center, box)
	return body + "\n" + helpBar(w, "enter back to decks · q quit")
}

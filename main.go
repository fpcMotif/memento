// memento — a Crush-style terminal spaced-repetition app.
package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"memento/srs"
)

// screen identifies which top-level view is active.
type screen int

const (
	screenDecks screen = iota
	screenReview
	screenSummary
)

// variant identifies which review layout is active.
type variant int

const (
	variantZen variant = iota
	variantCockpit
	variantTicker
	variantCount
)

// reviewSide tracks whether the question or answer is showing.
type reviewSide int

const (
	sideQuestion reviewSide = iota
	sideAnswer
)

// model is the top-level bubbletea Model.
type model struct {
	screen  screen
	variant variant

	width  int
	height int

	deckCursor int

	activeDeck int // index into Decks, -1 when none
	session    srs.Session
	side       reviewSide
	now        time.Time
}

func initialModel() model {
	return model{
		screen:     screenDecks,
		variant:    variantZen,
		activeDeck: -1,
		now:        time.Now(),
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenDecks:
		return m.handleDecksKey(msg)
	case screenReview:
		return m.handleReviewKey(msg)
	case screenSummary:
		return m.handleSummaryKey(msg)
	}
	return m, nil
}

func (m model) handleDecksKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.deckCursor > 0 {
			m.deckCursor--
		}
	case "down", "j":
		if m.deckCursor < len(Decks)-1 {
			m.deckCursor++
		}
	case "enter":
		if len(Decks) == 0 {
			return m, nil
		}
		m.now = time.Now()
		session := srs.NewSession(Decks[m.deckCursor].Cards, m.now, 10)
		if _, ok := session.Current(); !ok {
			return m, nil // nothing due, nothing new — stay on decks
		}
		m.activeDeck = m.deckCursor
		m.session = session
		m.side = sideQuestion
		m.screen = screenReview
	}
	return m, nil
}

func (m model) handleReviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.syncFinished()
		m.screen = screenDecks
		m.activeDeck = -1
	case "v":
		m.variant = (m.variant + 1) % variantCount
	case " ", "enter":
		if m.side == sideQuestion {
			m.side = sideAnswer
		}
	case "1", "2", "3", "4":
		if m.side != sideAnswer {
			return m, nil
		}
		g := keyToGrade(msg.String())
		m.now = time.Now()
		m.session = m.session.Answer(g, m.now)
		m.side = sideQuestion
		if _, ok := m.session.Current(); !ok {
			m.syncFinished()
			m.screen = screenSummary
		}
	}
	return m, nil
}

func (m model) handleSummaryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "enter", "esc":
		m.screen = screenDecks
		m.activeDeck = -1
	}
	return m, nil
}

// syncFinished writes the session's finished cards back into the active deck
// so deck-list due/new counts stay live across sessions. In-memory only.
func (m model) syncFinished() {
	if m.activeDeck < 0 || m.activeDeck >= len(Decks) {
		return
	}
	cards := Decks[m.activeDeck].Cards
	for _, f := range m.session.Finished() {
		for i := range cards {
			if cards[i].ID == f.ID {
				cards[i] = f
				break
			}
		}
	}
}

func keyToGrade(k string) srs.Grade {
	switch k {
	case "1":
		return srs.Again
	case "2":
		return srs.Hard
	case "3":
		return srs.Good
	default:
		return srs.Easy
	}
}

func (m model) View() string {
	switch m.screen {
	case screenDecks:
		return renderDecks(m)
	case screenReview:
		return renderReview(m)
	case screenSummary:
		return renderSummary(m)
	}
	return fmt.Sprintf("unknown screen: %v", m.screen)
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("error running memento:", err)
	}
}

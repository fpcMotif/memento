// memento — a Crush-style terminal spaced-repetition app.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"memento/content"
	"memento/render"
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

	// render pipeline (T1: source-only floor behind the render.Renderer seam)
	renderer render.Renderer
	caps     render.Capabilities
	theme    render.Theme
	cell     render.CellMetrics
	mathOut  map[mathKey]string // placed output per rendered math field
}

func initialModel() model {
	caps := render.DetectCapabilities(os.Getenv)

	return model{
		screen:     screenDecks,
		variant:    variantZen,
		activeDeck: -1,
		now:        time.Now(),
		renderer:   pickRenderer(caps),
		caps:       caps,
		cell:       render.DetectCellMetrics(),
		theme:      render.Theme{Ink: "#EDEAF5", Dark: true}, // Charm Native text ink
		mathOut:    map[mathKey]string{},
	}
}

// pickRenderer compiles math only when the terminal can actually display an
// image and a compiler is installed. Otherwise the source floor is both correct
// and free — there is no point paying for a render nobody can see.
func pickRenderer(caps render.Capabilities) render.Renderer {
	if caps.Graphics == render.GraphicsNone {
		return render.SourceRenderer{}
	}
	bin, err := exec.LookPath("typst")
	if err != nil {
		return render.SourceRenderer{}
	}
	return render.Router{
		Typst:    render.TypstRenderer{Bin: bin, Runner: render.ExecRunner{}},
		Fallback: render.SourceRenderer{}, // TeX keeps the floor until its ticket
	}
}

// mathKey identifies one rendered field: a card's question or answer side.
type mathKey struct {
	cardID int
	side   reviewSide
}

// mathReadyMsg carries a finished render back to the update loop.
type mathReadyMsg struct {
	key mathKey
	out string
}

// mathErrMsg reports a failed render; the source is always the safe fallback.
type mathErrMsg struct {
	key    mathKey
	source string
	err    error
}

// renderCmd compiles a Request off the update goroutine and reports the placed
// output (or the error) as a message. This is the async seam that keeps input
// responsive when a real compiler (T2+) takes real time.
func renderCmd(rd render.Renderer, caps render.Capabilities, key mathKey, req render.Request) tea.Cmd {
	return func() tea.Msg {
		art, err := rd.Render(context.Background(), req)
		if err != nil {
			return mathErrMsg{key: key, source: req.Source, err: err}
		}
		return mathReadyMsg{key: key, out: render.Place(art, caps)}
	}
}

// fieldSource returns a card side's raw source and its authoring dialect.
func fieldSource(card srs.Card, side reviewSide) (string, content.Dialect) {
	if side == sideAnswer {
		return card.Back, card.BackDialect
	}
	return card.Front, card.FrontDialect
}

// renderSide returns a command that renders one side of a card through the
// render seam, or nil when the field is plain text (text renders inline in the
// view and needs no compile).
func (m model) renderSide(card srs.Card, side reviewSide) tea.Cmd {
	src, dialect := fieldSource(card, side)
	if !dialect.IsMath() {
		return nil
	}
	// The graphics-vs-source decision lives in pickRenderer alone; duplicating
	// it here would mean two places to change when a transport is added.
	req := render.Request{
		Dialect: dialect,
		Source:  src,
		Theme:   m.theme,
		Cell:    m.cell,
		WidthPx: m.width * m.cell.WidthPx, // available columns in pixels
		Format:  render.FormatPNG,
	}
	return renderCmd(m.renderer, m.caps, mathKey{cardID: card.ID, side: side}, req)
}

// fieldText resolves what to show for a card side: the source for plain text,
// or the rendered/placed output for a math field (falling back to the source
// until the async render lands).
func (m model) fieldText(card srs.Card, side reviewSide) string {
	src, dialect := fieldSource(card, side)
	if !dialect.IsMath() {
		return src
	}
	if out, ok := m.mathOut[mathKey{cardID: card.ID, side: side}]; ok {
		return out
	}
	return src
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

	case mathReadyMsg:
		m.mathOut[msg.key] = msg.out
		return m, nil

	case mathErrMsg:
		// SourceRenderer never errors in T1; if a future renderer does, the
		// source is the always-correct floor. Dim diagnostics arrive in T6.
		m.mathOut[msg.key] = msg.source
		return m, nil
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
		cur, ok := session.Current()
		if !ok {
			return m, nil // nothing due, nothing new — stay on decks
		}
		m.activeDeck = m.deckCursor
		m.session = session
		m.side = sideQuestion
		m.screen = screenReview
		return m, m.renderSide(cur, sideQuestion)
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
			if card, ok := m.session.Current(); ok {
				return m, m.renderSide(card, sideAnswer)
			}
		}
	case "1", "2", "3", "4":
		if m.side != sideAnswer {
			return m, nil
		}
		g := keyToGrade(msg.String())
		m.now = time.Now()
		m.session = m.session.Answer(g, m.now)
		m.side = sideQuestion
		cur, ok := m.session.Current()
		if !ok {
			m.syncFinished()
			m.screen = screenSummary
			return m, nil
		}
		return m, m.renderSide(cur, sideQuestion)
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

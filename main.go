// memento — a Crush-style terminal spaced-repetition app.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"memento/content"
	"memento/render"
	"memento/srs"
	"memento/store"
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
	pending  map[mathKey]bool   // renders dispatched but not yet resolved

	// store persists answers as they happen. nil in tests and dumps, which
	// build a model without opening a collection — every write guards on it.
	store store.Store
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
		pending:    map[mathKey]bool{},
	}
}

// prefetchDepth is how far ahead of the current card formulas are rendered. A
// compile costs about 200ms, so the work has to start well before the user asks
// to see the result.
const prefetchDepth = 3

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
	runner := render.ExecRunner{}
	cache := render.NewCache(render.CacheConfig{
		Dir:             mathCacheDir(os.Getenv),
		CompilerVersion: compilerVersion(runner, bin),
		Fonts:           "system", // until a math font is bundled and pinned
	})
	return render.Router{
		Typst:    render.NewCachingRenderer(render.TypstRenderer{Bin: bin, Runner: runner}, cache),
		Fallback: render.SourceRenderer{}, // TeX keeps the floor until its ticket
	}
}

func mathCacheDir(env func(string) string) string {
	base := env("XDG_CACHE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "" // no disk tier; memory still caches
		}
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, "memento", "math")
}

// collectionPath resolves where the persistent collection lives, mirroring
// mathCacheDir's XDG lookup one directory over: data, not cache, because a
// review history is not disposable.
func collectionPath(env func(string) string) string {
	base := env("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "" // openCollection falls back to an in-memory store
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "memento", "collection.db")
}

// openCollection opens the persistent store, seeding it with the sample
// decks on a first run only, and loads its decks into the package-level
// Decks so the rest of the app reads real, evolving state instead of the
// compiled-in default that init() left there. When no writable path can be
// resolved it opens an in-memory collection instead of failing outright —
// review still works for the session, it just doesn't survive a restart.
func openCollection() (store.Store, error) {
	path := collectionPath(os.Getenv)
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			path = ""
		}
	}
	if path == "" {
		fmt.Fprintln(os.Stderr, "memento: no writable data directory found — progress will not be saved between runs")
		path = ":memory:"
	}

	st, err := store.Open(path)
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	seeded, err := st.Seeded(ctx)
	if err != nil {
		st.Close()
		return nil, err
	}
	if !seeded {
		if err := st.Seed(ctx, sampleDecks(time.Now())); err != nil {
			st.Close()
			return nil, err
		}
	}

	decks, err := st.LoadDecks(ctx)
	if err != nil {
		st.Close()
		return nil, err
	}
	Decks = decks

	return st, nil
}

// compilerVersion pins cached pixels to the compiler that produced them, so an
// upgrade invalidates entries instead of serving the old release's glyphs. It
// goes through the CommandRunner seam like every other subprocess call.
func compilerVersion(runner render.CommandRunner, bin string) string {
	out, err := runner.Run(context.Background(), bin, []string{"--version"}, nil)
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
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

// prefetchCmds renders the current card's question *and* answer, plus the next
// few cards, so flipping lands on a finished image instead of starting a
// ~200ms compile at the exact moment of the reveal.
func (m model) prefetchCmds() tea.Cmd {
	cur, ok := m.session.Current()
	if !ok {
		return nil
	}
	var cmds []tea.Cmd
	for _, card := range append([]srs.Card{cur}, m.session.Upcoming(prefetchDepth)...) {
		for _, side := range []reviewSide{sideQuestion, sideAnswer} {
			key := mathKey{cardID: card.ID, side: side}
			// Prefetch re-fires as the queue advances, so skip anything already
			// rendered or already dispatched — otherwise each wave re-issues
			// commands for work that is done or still running.
			if _, done := m.mathOut[key]; done {
				continue
			}
			if _, inFlight := m.pending[key]; inFlight {
				continue
			}
			if cmd := m.renderSide(card, side); cmd != nil {
				// Record whether this render will land as an image. Deciding it
				// here, where the request is built, keeps the view a pure
				// lookup and stops the source floor being hidden needlessly.
				m.pending[key] = m.caps.Graphics != render.GraphicsNone
				cmds = append(cmds, cmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

// fieldText resolves what to show for a card side: the source for plain text,
// or the rendered/placed output for a math field.
func (m model) fieldText(card srs.Card, side reviewSide) string {
	src, dialect := fieldSource(card, side)
	if !dialect.IsMath() {
		return src
	}
	key := mathKey{cardID: card.ID, side: side}
	if out, ok := m.mathOut[key]; ok {
		return out
	}
	if expectsImage := m.pending[key]; expectsImage {
		// An image is in flight. Showing the source would flash raw markup and
		// then jump as the taller image replaced it; a quiet placeholder keeps
		// the reveal calm, and prefetch makes it rare. A pending *text* render
		// falls through: the source is the floor and hiding it buys nothing.
		return "…"
	}
	return src
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		resized := m.width != msg.Width
		m.width = msg.Width
		m.height = msg.Height
		if !resized {
			return m, nil
		}
		// Width feeds the render request and therefore the cache key, but
		// rendered output is filed under {card, side} only. Without dropping it
		// here, cards rendered before the resize would keep their old-width
		// images while newly prefetched ones used the new width. Re-rendering
		// is cheap: the artifacts for this width are very likely cached.
		clear(m.mathOut)
		clear(m.pending)
		if m.screen == screenReview {
			return m, m.prefetchCmds()
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case mathReadyMsg:
		m.mathOut[msg.key] = msg.out
		delete(m.pending, msg.key)
		return m, nil

	case mathErrMsg:
		// A failed compile falls back to the source, which is always correct.
		// Dim diagnostics arrive with the graceful-states ticket.
		m.mathOut[msg.key] = msg.source
		delete(m.pending, msg.key)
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
		if _, ok := session.Current(); !ok {
			return m, nil // nothing due, nothing new — stay on decks
		}
		m.activeDeck = m.deckCursor
		m.session = session
		m.side = sideQuestion
		m.screen = screenReview
		return m, m.prefetchCmds()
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
			// Prefetch has almost certainly rendered this already; the call is
			// a no-op then, and a safety net if it somehow has not.
			return m, m.prefetchCmds()
		}
	case "1", "2", "3", "4":
		if m.side != sideAnswer {
			return m, nil
		}
		g := keyToGrade(msg.String())
		m.now = time.Now()
		before, ok := m.session.Current()
		if !ok {
			return m, nil
		}
		m.session = m.session.Answer(g, m.now)
		m.persistAnswer(before, g, m.now)
		m.side = sideQuestion
		if _, ok := m.session.Current(); !ok {
			m.syncFinished()
			m.screen = screenSummary
			return m, nil
		}
		// Advancing exposes new cards at the frontier; render ahead again.
		return m, m.prefetchCmds()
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

// persistAnswer writes one graded card's new scheduling state and a matching
// review-history entry to disk, so a crash right after this keypress costs at
// most the card the reviewer has not yet answered. It runs on every grade,
// not only at session end, which is what makes that guarantee true; syncing
// the in-memory Decks slice still happens separately, once, when the session
// ends (syncFinished), since that copy only needs to be right when the deck
// list is next drawn.
//
// A write failure is logged, not surfaced as a blocking error: the session
// already holds the answer, so review keeps going, and the same card's next
// answer gets another chance to persist. It has no UI to report through yet.
func (m model) persistAnswer(before srs.Card, g srs.Grade, now time.Time) {
	if m.store == nil {
		return
	}
	// Apply is pure, so recomputing it here — rather than threading through
	// what Session.Answer already derived internally — cannot disagree with
	// it: same (before, g, now) in, same card out. That keeps persistence
	// decoupled from Session's queue bookkeeping (Answer returns a Session,
	// not the graded card, and Again requeues rather than finishing it).
	after := srs.Apply(before, g, now)
	if err := m.store.AnswerCard(context.Background(), before, after, g, now); err != nil {
		fmt.Fprintln(os.Stderr, "memento: failed to persist review:", err)
	}
}

// syncFinished writes the session's finished cards back into the active
// deck's in-memory copy so the deck list's due/new counts are right the
// moment the reviewer sees it again, without a round trip to the store.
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
	st, err := openCollection()
	if err != nil {
		fmt.Println("error opening collection:", err)
		os.Exit(1)
	}
	defer st.Close()

	m := initialModel()
	m.store = st

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("error running memento:", err)
	}
}

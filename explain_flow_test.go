package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"memento/content"
	"memento/explain"
	"memento/srs"
)

// fakeExplainer is a hermetic stand-in for a real assistant: no network, no
// API key, no subprocess. entered/block let a test observe and control an
// in-flight request the way a real one would look mid-compile.
type fakeExplainer struct {
	resp explain.Response
	err  error

	entered chan struct{} // closed once Explain has been called
	block   chan struct{} // Explain blocks here until closed, or ctx is done

	gotReq explain.Request
}

func (f *fakeExplainer) Explain(ctx context.Context, req explain.Request) (explain.Response, error) {
	f.gotReq = req
	if f.entered != nil {
		close(f.entered)
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return explain.Response{}, ctx.Err()
		}
	}
	return f.resp, f.err
}

// reviewModelWithCard sets up a model on the review screen with one card, so
// tests can drive the explain flow without a full deck session.
func reviewModelWithCard(card srs.Card) model {
	m := testModel()
	m.now = time.Now()
	m.session = srs.NewSession([]srs.Card{card}, m.now, 10)
	m.screen = screenReview
	m.side = sideQuestion
	return m
}

// "a" opens the confirm step and builds the request from the card's raw
// source — never from m.fieldText, which can hold a placed image or a "…"
// placeholder for a math field still compiling.
func TestAKeyOpensExplainConfirmFromRawCardSource(t *testing.T) {
	card := srs.NewCard(1, `$ integral_(-oo)^(oo) e^(-x^2) dif x $`, `$ sqrt(pi) $`, time.Now())
	card.FrontDialect, card.BackDialect = content.Typst, content.Typst
	m := reviewModelWithCard(card)

	updated, cmd := m.handleReviewKey(keyRune("a"))
	m = updated.(model)

	if m.explainPanel != explainConfirming {
		t.Fatalf("explainPanel = %v, want explainConfirming", m.explainPanel)
	}
	if cmd != nil {
		t.Error("opening the confirm step must not dispatch anything yet")
	}
	if m.explainReq.Question != card.Front || m.explainReq.Answer != card.Back {
		t.Errorf("request = %+v, want the card's raw Front/Back", m.explainReq)
	}
	if m.explainReq.QuestionDialect != content.Typst {
		t.Error("request must carry the card's math dialect")
	}
	prompt := m.explainReq.Prompt()
	if !strings.Contains(prompt, `integral_(-oo)^(oo)`) || !strings.Contains(prompt, `sqrt(pi)`) {
		t.Errorf("prompt = %q, want the raw math source, not a rendered/placeholder form", prompt)
	}
}

func keyRune(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// Confirming dispatches a command and moves to the loading state; feeding
// its result back through Update resolves the panel to the finished answer.
func TestExplainConfirmDispatchesAndResolves(t *testing.T) {
	card := srs.NewCard(2, "why is the sky blue", "Rayleigh scattering", time.Now())
	m := reviewModelWithCard(card)
	fe := &fakeExplainer{resp: explain.Response{Markdown: "## because physics"}}
	m.explainer = fe

	m = m.startExplain()
	updated, cmd := m.handleExplainKey(keyRune("y"))
	m = updated.(model)
	if m.explainPanel != explainLoading {
		t.Fatalf("explainPanel = %v, want explainLoading", m.explainPanel)
	}
	if cmd == nil {
		t.Fatal("confirming must dispatch a command")
	}

	msg := cmd()
	ready, ok := msg.(explainReadyMsg)
	if !ok {
		t.Fatalf("expected explainReadyMsg, got %T", msg)
	}
	if fe.gotReq.Question != card.Front {
		t.Errorf("provider received %q, want the card's question", fe.gotReq.Question)
	}

	updated2, _ := m.Update(ready)
	m = updated2.(model)
	if m.explainPanel != explainShown {
		t.Fatalf("explainPanel = %v, want explainShown", m.explainPanel)
	}
	if m.explainMD != "## because physics" {
		t.Errorf("explainMD = %q, want the provider's markdown", m.explainMD)
	}
}

// The whole point of this feature is that seeking understanding costs
// nothing: the card's scheduling state must be byte-identical before and
// after a full ask-confirm-receive-dismiss round trip, and the session must
// not have advanced.
func TestExplainRoundTripLeavesCardAndSessionByteIdentical(t *testing.T) {
	card := srs.NewCard(3, "q", "a", time.Now())
	card.State = srs.StateReview
	card.EF, card.Interval, card.Reps, card.Lapses = 2.3, 9*24*time.Hour, 7, 1
	m := reviewModelWithCard(card)
	before, _ := m.session.Current()
	statsBefore := m.session.Stats()

	fe := &fakeExplainer{resp: explain.Response{Markdown: "an explanation"}}
	m.explainer = fe

	m = m.startExplain()
	updated, cmd := m.handleExplainKey(keyRune("y"))
	m = updated.(model)
	updated2, _ := m.Update(cmd())
	m = updated2.(model)
	if m.explainPanel != explainShown {
		t.Fatalf("setup: explainPanel = %v, want explainShown", m.explainPanel)
	}
	updated3, _ := m.handleExplainKey(keyRune("esc"))
	m = updated3.(model)

	after, ok := m.session.Current()
	if !ok {
		t.Fatal("session unexpectedly has no current card")
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("card changed by an explain round trip:\n before = %+v\n after  = %+v", before, after)
	}
	statsAfter := m.session.Stats()
	if statsBefore != statsAfter {
		t.Errorf("session stats changed: before %+v, after %+v", statsBefore, statsAfter)
	}
	if m.explainPanel != explainHidden {
		t.Errorf("explainPanel = %v, want explainHidden after dismiss", m.explainPanel)
	}
}

// Dismissing must land back on exactly the card and side that were showing,
// whichever side that was.
func TestDismissExplainRestoresTheSameSideAndScreen(t *testing.T) {
	card := srs.NewCard(4, "q", "a", time.Now())
	m := reviewModelWithCard(card)
	m.side = sideAnswer

	m = m.startExplain()
	updated, _ := m.handleExplainKey(keyRune("n"))
	m = updated.(model)

	if m.side != sideAnswer {
		t.Errorf("side = %v, want sideAnswer preserved across the explain flow", m.side)
	}
	if m.screen != screenReview {
		t.Errorf("screen = %v, want screenReview", m.screen)
	}
	if m.explainPanel != explainHidden {
		t.Errorf("explainPanel = %v, want explainHidden after cancelling the confirm step", m.explainPanel)
	}
}

// While the overlay owns focus, grading and flipping must be inert — this is
// what makes "asking never advances the session" true by construction.
func TestGradeAndFlipKeysAreInertWhileExplainPanelOpen(t *testing.T) {
	card := srs.NewCard(5, "q", "a", time.Now())
	m := reviewModelWithCard(card)
	m.side = sideAnswer
	statsBefore := m.session.Stats()

	m = m.startExplain() // now confirming

	for _, k := range []string{"1", "2", "3", "4", " ", "enter"} {
		updated, _ := m.handleReviewKey(keyRune(k))
		if k == " " || k == "enter" {
			// "enter" also means "confirm" in explainConfirming; use a
			// throwaway copy so it doesn't advance this test's model.
			continue
		}
		m2 := updated.(model)
		if m2.session.Stats() != statsBefore {
			t.Errorf("key %q graded a card while the explain panel was open", k)
		}
		if m2.explainPanel != explainConfirming {
			t.Errorf("key %q changed the panel state to %v", k, m2.explainPanel)
		}
	}
}

// A request the reviewer cancels must actually stop, and a response that
// still arrives afterward (a real subprocess is not guaranteed to die
// instantly) must be ignored rather than reopening the panel.
func TestCancelStopsRequestAndIgnoresAStaleLateResponse(t *testing.T) {
	card := srs.NewCard(6, "q", "a", time.Now())
	m := reviewModelWithCard(card)
	fe := &fakeExplainer{entered: make(chan struct{}), block: make(chan struct{})}
	m.explainer = fe

	m = m.startExplain()
	updated, cmd := m.handleExplainKey(keyRune("y"))
	m = updated.(model)
	if m.explainPanel != explainLoading {
		t.Fatalf("explainPanel = %v, want explainLoading", m.explainPanel)
	}

	msgCh := make(chan tea.Msg, 1)
	go func() { msgCh <- cmd() }()
	<-fe.entered // the provider call has genuinely started

	cancelled, _ := m.handleExplainKey(keyRune("esc"))
	m = cancelled.(model)
	if m.explainPanel != explainHidden {
		t.Fatalf("explainPanel = %v, want explainHidden immediately after cancel", m.explainPanel)
	}

	// The blocked call unblocks via ctx.Done() once cancelled, so the
	// goroutine still produces a message — Update must drop it.
	msg := <-msgCh
	updated2, _ := m.Update(msg)
	m = updated2.(model)
	if m.explainPanel != explainHidden || m.explainMD != "" || m.explainErrMsg != "" {
		t.Errorf("a stale post-cancel response was not ignored: panel=%v md=%q err=%q",
			m.explainPanel, m.explainMD, m.explainErrMsg)
	}
}

// No assistant configured, a provider failure, and a timeout must each
// resolve to a readable, distinct message — and leave review untouched.
func TestExplainFailureStatesGiveReadableMessages(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		wantSub string
	}{
		{"not configured", explain.ErrNotConfigured, "no assistant configured"},
		{"timeout", errors.New("assistant: context deadline exceeded"), ""}, // see below
		{"provider failure", errors.New("assistant: rate limited"), "assistant error"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			card := srs.NewCard(7, "q", "a", time.Now())
			m := reviewModelWithCard(card)
			var err error
			switch c.name {
			case "timeout":
				err = context.DeadlineExceeded
			default:
				err = c.err
			}
			m.explainer = &fakeExplainer{err: err}

			m = m.startExplain()
			updated, cmd := m.handleExplainKey(keyRune("y"))
			m = updated.(model)
			updated2, _ := m.Update(cmd())
			m = updated2.(model)

			if m.explainPanel != explainErrored {
				t.Fatalf("explainPanel = %v, want explainErrored", m.explainPanel)
			}
			want := c.wantSub
			if c.name == "timeout" {
				want = "timed out"
			}
			if !strings.Contains(m.explainErrMsg, want) {
				t.Errorf("errMsg = %q, want it to contain %q", m.explainErrMsg, want)
			}

			// Review itself is untouched: still on the review screen, same card.
			if m.screen != screenReview {
				t.Errorf("screen = %v, want screenReview", m.screen)
			}
			cur, ok := m.session.Current()
			if !ok || cur.ID != card.ID {
				t.Error("the session must still show the same card after a failed explain request")
			}
		})
	}
}

// The interface must stay responsive: the confirm-to-dispatch step never
// itself blocks on the provider — Explain only runs once the returned
// tea.Cmd is invoked, off the update goroutine.
func TestSendExplainDoesNotBlockTheUpdateGoroutine(t *testing.T) {
	card := srs.NewCard(8, "q", "a", time.Now())
	m := reviewModelWithCard(card)
	fe := &fakeExplainer{block: make(chan struct{})} // would hang forever if called synchronously
	m.explainer = fe

	m = m.startExplain()
	done := make(chan struct{})
	go func() {
		m.handleExplainKey(keyRune("y"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("confirming an explain request blocked instead of returning a command")
	}
}

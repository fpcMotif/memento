// Explain flow: "ask for an explanation of the current card without leaving
// the session." This file owns the review screen's explain overlay — a
// confirm-then-send request to an assistant, shown beside the card — and
// nothing here ever touches m.session, m.side, or a card's scheduling state.
// That is not a rule to remember; asking for help simply has no code path
// that reaches the scheduler.
package main

import (
	"context"
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"memento/explain"
)

// explainPanelState is a small overlay state machine, the same shape as the
// command palette's focus-owning overlay (DESIGN.md §7): while it is
// anything but hidden, the review screen's own keys (flip, grade) do not
// fire. That is what makes "asking never advances the session" true by
// construction rather than by careful bookkeeping at every call site.
type explainPanelState int

const (
	explainHidden explainPanelState = iota
	// explainConfirming shows the exact request that would be sent and waits
	// for the reviewer's go-ahead. Nothing has left the machine yet.
	explainConfirming
	// explainLoading has an assistant request in flight; cancellable.
	explainLoading
	// explainShown is a finished, scrollable markdown answer.
	explainShown
	// explainErrored is a readable failure: not configured, provider error,
	// or timeout all land here with a one-line message.
	explainErrored
)

// explainReadyMsg carries a finished explanation back to the update loop.
type explainReadyMsg struct {
	seq int
	md  string
}

// explainFailMsg reports a failed explain request.
type explainFailMsg struct {
	seq int
	err error
}

// startExplain opens the confirmation step for the card currently showing.
// It builds the request from the card's raw Front/Back source — never from
// m.fieldText, which may hold a placed math image or a "…" pending
// placeholder — so a math card is always described by its source, exactly
// as authored. Nothing is dispatched here; Request.Prompt() is what the
// confirm view shows, and sendExplain is a separate, explicit step.
func (m model) startExplain() model {
	card, ok := m.session.Current()
	if !ok {
		return m
	}
	m.explainReq = explain.BuildRequest(card.Front, card.FrontDialect, card.Back, card.BackDialect)
	m.explainPanel = explainConfirming
	return m
}

// sendExplain dispatches the confirmed request asynchronously, off the
// update goroutine, so a slow assistant never freezes review. explainCancel
// lets a reviewer give up on it; explainSeq guards against a response that
// arrives after they already have — a stale answer must never resurrect a
// panel that has moved on.
func (m model) sendExplain() (model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	m.explainCancel = cancel
	m.explainSeq++
	seq := m.explainSeq
	req := m.explainReq
	ex := m.explainer
	m.explainPanel = explainLoading

	return m, func() tea.Msg {
		resp, err := ex.Explain(ctx, req)
		if err != nil {
			return explainFailMsg{seq: seq, err: err}
		}
		return explainReadyMsg{seq: seq, md: resp.Markdown}
	}
}

// dismissExplain closes the overlay — whatever state it was in, cancelling
// or confirming or showing a finished answer — and restores exactly the
// review state that was showing before it opened. It never touches
// m.session, m.side, or the card. Bumping explainSeq means a response that
// was already in flight cannot reopen the panel after this.
func (m model) dismissExplain() model {
	if m.explainCancel != nil {
		m.explainCancel()
	}
	m.explainCancel = nil
	m.explainSeq++
	m.explainPanel = explainHidden
	m.explainMD = ""
	m.explainErrMsg = ""
	m.explainScroll = 0
	return m
}

// handleExplainKey routes review-screen keys while the explain overlay owns
// focus. ctrl+c always quits, matching the rest of the app; every other key
// the overlay does not recognize is simply inert rather than falling through
// to flip or grade — the queue must not move while a reviewer is reading.
func (m model) handleExplainKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.explainPanel {
	case explainConfirming:
		switch msg.String() {
		case "y", "enter":
			return m.sendExplain()
		case "n", "esc":
			return m.dismissExplain(), nil
		}

	case explainLoading:
		if msg.String() == "esc" {
			return m.dismissExplain(), nil
		}

	case explainShown, explainErrored:
		switch msg.String() {
		case "esc", "enter":
			return m.dismissExplain(), nil
		case "up", "k":
			if m.explainScroll > 0 {
				m.explainScroll--
			}
		case "down", "j":
			m.explainScroll++
		}
	}
	return m, nil
}

// explainUpdate applies an explainReadyMsg/explainFailMsg to the model. A
// message whose seq no longer matches m.explainSeq is stale — superseded by
// a cancel, a dismiss, or a fresh request — and is dropped rather than
// reopening or overwriting a panel the reviewer has already moved past.
func (m model) explainUpdate(msg tea.Msg) model {
	switch msg := msg.(type) {
	case explainReadyMsg:
		if msg.seq != m.explainSeq {
			return m
		}
		m.explainPanel = explainShown
		m.explainMD = msg.md
	case explainFailMsg:
		if msg.seq != m.explainSeq {
			return m
		}
		m.explainPanel = explainErrored
		m.explainErrMsg = explainErrorMessage(msg.err)
	}
	return m
}

// explainErrorMessage turns a provider error into the one-line, readable
// message the panel shows. A missing assistant, a provider failure, and a
// timeout are each named distinctly, because "no assistant configured" is a
// setting to fix and the other two are just "try again later" — a reviewer
// should not have to guess which.
func explainErrorMessage(err error) string {
	switch {
	case errors.Is(err, explain.ErrNotConfigured):
		return "no assistant configured · set " + explain.CmdEnv
	case errors.Is(err, context.DeadlineExceeded):
		return "request timed out"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	default:
		msg := err.Error()
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return "assistant error: " + msg
	}
}

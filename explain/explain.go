// Package explain turns a card's own content into a request for an external
// assistant to explain it, and turns the assistant's answer into a Response
// the review screen can show beside the card.
//
// It mirrors the render package's shape on purpose: a pure request-assembly
// transform, a small Explainer interface with a provider behind it, and (in
// the app layer) an async command so a slow assistant never blocks the
// update loop. A notebook-grounded provider — choosing between "answer from
// my sources" and "answer from general knowledge" — and disk-backed reuse
// across sessions are later tickets; this package is the seam they land
// behind. Today there is exactly one path: a general assistant, or "not
// configured".
package explain

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"memento/content"
)

// Request is everything that leaves the machine when a reviewer asks for an
// explanation. Its shape is the privacy contract: there is no field for
// scheduling state or review history, so neither can leak into a request no
// matter what a caller does — the only way in is through the two card
// fields BuildRequest accepts.
type Request struct {
	Question        string
	QuestionDialect content.Dialect
	Answer          string
	AnswerDialect   content.Dialect
}

// BuildRequest assembles a Request from a card's raw field sources. It is a
// pure transform, verifiable without invoking anything: math travels as its
// Typst/TeX source rather than a rendered image, and code or non-Latin
// script passes through exactly as authored — nothing here reformats or
// translates it. Callers must pass a card's Front/Back source directly,
// never a rendered or placed form.
func BuildRequest(question string, questionDialect content.Dialect, answer string, answerDialect content.Dialect) Request {
	return Request{
		Question:        question,
		QuestionDialect: questionDialect,
		Answer:          answer,
		AnswerDialect:   answerDialect,
	}
}

// Prompt renders the request into the exact text a provider receives. The
// review screen's confirmation step shows this string verbatim, so what a
// reviewer approves is what leaves the machine — not a paraphrase of it.
func (r Request) Prompt() string {
	var b strings.Builder
	b.WriteString("Explain this flashcard so the reviewer understands the answer, not just recalls it.\n\n")
	fmt.Fprintf(&b, "Question (%s):\n%s\n\n", r.QuestionDialect, r.Question)
	fmt.Fprintf(&b, "Answer (%s):\n%s\n", r.AnswerDialect, r.Answer)
	return b.String()
}

// Response is a provider's answer, ready to be rendered as terminal markdown.
type Response struct {
	Markdown string
}

// Explainer answers a Request or fails with a readable error. Implementations
// may shell out to a subprocess, so callers run them off the update
// goroutine and pass a context they can cancel — a slow or hung assistant
// must never freeze review, and a reviewer must be able to give up on a
// request that is taking too long.
type Explainer interface {
	Explain(ctx context.Context, req Request) (Response, error)
}

// ErrNotConfigured is returned by NotConfiguredExplainer. It names the state
// explicitly so a caller can show "no assistant configured" rather than a
// generic failure — a missing tool is a setting, not a fault.
var ErrNotConfigured = errors.New("no assistant configured")

// NotConfiguredExplainer is the always-available floor: no assistant is
// wired up, so every request fails the same clear way instead of attempting
// a call that was never going to work.
type NotConfiguredExplainer struct{}

func (NotConfiguredExplainer) Explain(context.Context, Request) (Response, error) {
	return Response{}, ErrNotConfigured
}

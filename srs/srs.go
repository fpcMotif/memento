// Package srs implements a pure, in-memory SM-2-lite spaced repetition
// scheduler. No I/O, no UI dependencies — just card state transitions.
package srs

import (
	"fmt"
	"time"

	"memento/content"
)

// State is the lifecycle stage of a card.
type State int

const (
	StateNew State = iota
	StateLearning
	StateReview
)

// Grade is the answer quality chosen during review.
type Grade int

const (
	Again Grade = iota
	Hard
	Good
	Easy
)

// learning steps: 1m -> 10m -> 1d, then graduate to Review.
var learningSteps = [3]time.Duration{
	time.Minute,
	10 * time.Minute,
	24 * time.Hour,
}

const (
	startEF     = 2.5
	floorEF     = 1.3
	minReviewIv = 24 * time.Hour
	easyNewIv   = 4 * 24 * time.Hour
	lapseIv     = 10 * time.Minute
)

// Card is a single flashcard with its scheduling state.
//
// Front/Back hold each field's authoring source; FrontDialect/BackDialect say
// how that source is authored (plain text, Typst, or TeX) so the render
// pipeline knows whether a field needs a math compiler. The scheduler itself
// never reads content — these fields ride along to the UI untouched.
type Card struct {
	ID           int
	Front        string
	Back         string
	FrontDialect content.Dialect
	BackDialect  content.Dialect
	State        State
	EF           float64       // ease factor, starts 2.5, floor 1.3
	Interval     time.Duration // current interval
	Step         int           // learning step index
	Reps         int
	Lapses       int
	Due          time.Time
}

// NewCard creates a fresh card in StateNew, due immediately.
func NewCard(id int, front, back string, now time.Time) Card {
	return Card{
		ID:    id,
		Front: front,
		Back:  back,
		State: StateNew,
		EF:    startEF,
		Step:  0,
		Due:   now,
	}
}

// Apply returns the updated card for the given grade. Pure function.
func Apply(c Card, g Grade, now time.Time) Card {
	c.Reps++

	switch c.State {
	case StateNew, StateLearning:
		switch g {
		case Again:
			c.State = StateLearning
			c.Step = 0
			c.Interval = learningSteps[0]
			c.Due = now.Add(c.Interval)
		case Easy:
			c.State = StateReview
			c.Interval = easyNewIv
			c.Step = 0
			c.Due = now.Add(c.Interval)
		case Hard, Good:
			// advance one learning step
			if c.Step >= len(learningSteps)-1 {
				// graduate
				c.State = StateReview
				c.Interval = learningSteps[len(learningSteps)-1]
				c.Step = 0
				c.Due = now.Add(c.Interval)
			} else {
				c.State = StateLearning
				c.Interval = learningSteps[c.Step]
				c.Step++
				c.Due = now.Add(c.Interval)
			}
		}

	case StateReview:
		switch g {
		case Again:
			c.Lapses++
			c.State = StateLearning
			// one 10m relearn step; Step is the index of the NEXT interval,
			// so pointing at the last step makes the next success graduate.
			c.Step = len(learningSteps) - 1
			c.Interval = lapseIv
			c.EF -= 0.2
			c.Due = now.Add(c.Interval)
		case Hard:
			c.Interval = maxDuration(minReviewIv, scaleDuration(c.Interval, 1.2))
			c.EF -= 0.15
			c.Due = now.Add(c.Interval)
		case Good:
			c.Interval = maxDuration(minReviewIv, scaleDuration(c.Interval, c.EF))
			c.Due = now.Add(c.Interval)
		case Easy:
			c.Interval = maxDuration(minReviewIv, scaleDuration(c.Interval, c.EF*1.3))
			c.EF += 0.15
			c.Due = now.Add(c.Interval)
		}
	}

	if c.EF < floorEF {
		c.EF = floorEF
	}

	return c
}

// Preview returns the interval each grade (Again, Hard, Good, Easy) would
// produce for the card, without mutating it.
func Preview(c Card, now time.Time) [4]time.Duration {
	var out [4]time.Duration
	for g := Again; g <= Easy; g++ {
		next := Apply(c, g, now)
		out[g] = next.Interval
	}
	return out
}

// FormatIvl renders a duration Anki-style: "1m", "10m", "1d", "3d", "2mo".
func FormatIvl(d time.Duration) string {
	switch {
	case d < time.Hour:
		m := int(d.Minutes())
		if m < 1 {
			m = 1
		}
		return fmt.Sprintf("%dm", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h < 1 {
			h = 1
		}
		return fmt.Sprintf("%dh", h)
	case d < 30*24*time.Hour:
		days := int(d.Hours() / 24)
		if days < 1 {
			days = 1
		}
		return fmt.Sprintf("%dd", days)
	default:
		months := int(d.Hours() / 24 / 30)
		if months < 1 {
			months = 1
		}
		return fmt.Sprintf("%dmo", months)
	}
}

func scaleDuration(d time.Duration, factor float64) time.Duration {
	return time.Duration(float64(d) * factor)
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

// SessionStats summarizes progress through a session.
type SessionStats struct {
	Done      int
	Remaining int
	Again     int
	PerGrade  [4]int
}

// Session is a queue of cards for one deck run.
type Session struct {
	queue    []Card
	finished []Card
	done     int
	again    int
	perGrade [4]int
}

// NewSession builds a session queue from cards due for review, capped at
// maxNew new cards. Cards are ordered: due review/learning cards first, then
// new cards up to maxNew.
func NewSession(cards []Card, now time.Time, maxNew int) Session {
	var due []Card
	var fresh []Card
	for _, c := range cards {
		if c.State == StateNew {
			fresh = append(fresh, c)
			continue
		}
		if !c.Due.After(now) {
			due = append(due, c)
		}
	}
	if maxNew >= 0 && len(fresh) > maxNew {
		fresh = fresh[:maxNew]
	}
	queue := make([]Card, 0, len(due)+len(fresh))
	queue = append(queue, due...)
	queue = append(queue, fresh...)
	return Session{queue: queue}
}

// Current returns the card at the front of the queue, or false when done.
func (s Session) Current() (Card, bool) {
	if len(s.queue) == 0 {
		return Card{}, false
	}
	return s.queue[0], true
}

// Upcoming returns up to n cards queued behind the current one. It exists so
// callers can do work ahead of time — rendering a formula before the user asks
// to see it — without giving them the queue itself to mutate.
func (s Session) Upcoming(n int) []Card {
	if n <= 0 || len(s.queue) <= 1 {
		return nil
	}
	rest := s.queue[1:]
	if len(rest) > n {
		rest = rest[:n]
	}
	return append([]Card(nil), rest...)
}

// Answer grades the current card and returns the updated session. Again
// requeues the card later in the queue instead of removing it.
func (s Session) Answer(g Grade, now time.Time) Session {
	if len(s.queue) == 0 {
		return s
	}
	c := s.queue[0]
	rest := s.queue[1:]

	updated := Apply(c, g, now)

	s.perGrade[g]++
	if g == Again {
		s.again++
		// requeue a few slots later so the same card isn't shown twice in a row
		insertAt := 3
		if insertAt > len(rest) {
			insertAt = len(rest)
		}
		newQueue := make([]Card, 0, len(rest)+1)
		newQueue = append(newQueue, rest[:insertAt]...)
		newQueue = append(newQueue, updated)
		newQueue = append(newQueue, rest[insertAt:]...)
		s.queue = newQueue
	} else {
		s.done++
		s.queue = rest
		s.finished = append(s.finished, updated)
	}

	return s
}

// Finished returns the cards that left the queue this session, in their
// final scheduled state — so the caller can sync them back into its deck.
func (s Session) Finished() []Card {
	return s.finished
}

// Stats returns the current session progress.
func (s Session) Stats() SessionStats {
	return SessionStats{
		Done:      s.done,
		Remaining: len(s.queue),
		Again:     s.again,
		PerGrade:  s.perGrade,
	}
}

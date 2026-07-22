// Package store persists the collection — decks, notes, cards and review
// history — to a local SQLite file.
//
// It is the only place memento talks to disk for study data. The scheduler
// (srs) is never imported here in reverse: store depends on srs for the Card
// and Grade types it persists, but srs depends on nothing in store, so the
// pure (card, grade, now) -> card core survives whatever storage engine sits
// underneath it. The render pipeline is likewise untouched — a field's
// content and dialect round-trip through the store exactly as authored.
package store

import (
	"context"
	"errors"
	"time"

	"memento/srs"
)

// ErrUnsupportedSchema is returned when a collection file's schema version is
// newer than this build understands. Refusing to open is the safe choice —
// guessing at an unknown layout risks silently corrupting it.
var ErrUnsupportedSchema = errors.New("store: unsupported schema version")

// Deck is a named group of cards, exactly as the app already models it —
// Store just gives it a durable home.
type Deck struct {
	Name  string
	Cards []srs.Card
}

// ReviewEntry is one row of a card's review history: the grade it was given
// and its scheduling state on either side of that grade. It is what
// AnswerCard appends and ReviewHistory reads back.
type ReviewEntry struct {
	CardID                        int
	ReviewedAt                    time.Time
	Grade                         srs.Grade
	StateBefore                   srs.State
	EFBefore, EFAfter             float64
	IntervalBefore, IntervalAfter time.Duration
}

// Store is the persistence boundary between the review loop and disk.
//
// A card's content (front/back source and dialect) is stored on its note;
// only scheduling state lives on the card row. That split is invisible to
// callers today, since every note backs exactly one card, but it is what
// lets a future note grow a second card (a reverse side, a cloze blank)
// without a destructive migration.
type Store interface {
	// Seeded reports whether the collection has ever been seeded with
	// starting content, so a caller seeds at most once.
	Seeded(ctx context.Context) (bool, error)

	// Seed writes the given decks as the collection's starting content and
	// marks the collection seeded. Callers check Seeded first; Seed does not
	// guard against being called twice.
	Seed(ctx context.Context, decks []Deck) error

	// LoadDecks returns every deck with its cards in their current
	// scheduling state, in the order they were created.
	LoadDecks(ctx context.Context) ([]Deck, error)

	// AnswerCard records the result of grading one card: the card's new
	// scheduling state and a review-history entry are written in a single
	// transaction, so an interruption between the two cannot leave them
	// disagreeing.
	AnswerCard(ctx context.Context, before, after srs.Card, grade srs.Grade, reviewedAt time.Time) error

	// ReviewHistory returns a card's review history, oldest first — the
	// record AnswerCard has been appending to every time it was graded.
	ReviewHistory(ctx context.Context, cardID int) ([]ReviewEntry, error)

	// Close releases the underlying database handle.
	Close() error
}

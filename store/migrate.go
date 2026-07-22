package store

import (
	"database/sql"
	"fmt"
)

// schemaVersion is the schema this build knows how to read and write. It is
// recorded in the database via PRAGMA user_version — SQLite's own slot for
// exactly this — so a collection carries its version with it and opening one
// from a newer build can be refused instead of silently misread.
const schemaVersion = 1

// migrations[i] carries a database at user_version i to i+1. Applying them in
// order from whatever version a file is currently at brings it to
// schemaVersion; there is only one today, but the slice is what lets a future
// column addition or split land as migrations[1] without touching this file's
// shape.
var migrations = []string{
	1: `
		CREATE TABLE decks (
			id   INTEGER PRIMARY KEY,
			name TEXT NOT NULL UNIQUE
		);

		-- A note owns content; a card owns scheduling state. They are
		-- one-to-one today (every note backs exactly one card), but keeping
		-- them separate tables means a future note type that fans out to
		-- several cards (reverse, cloze) needs a new row shape, not a new
		-- schema.
		CREATE TABLE notes (
			id           INTEGER PRIMARY KEY,
			front_source TEXT NOT NULL,
			front_kind   INTEGER NOT NULL,
			back_source  TEXT NOT NULL,
			back_kind    INTEGER NOT NULL
		);

		CREATE TABLE cards (
			id             INTEGER PRIMARY KEY,
			note_id        INTEGER NOT NULL REFERENCES notes(id),
			deck_id        INTEGER NOT NULL REFERENCES decks(id),
			state          INTEGER NOT NULL,
			ef             REAL NOT NULL,
			interval_ns    INTEGER NOT NULL,
			step           INTEGER NOT NULL,
			reps           INTEGER NOT NULL,
			lapses         INTEGER NOT NULL,
			due_unix_nano  INTEGER NOT NULL
		);
		CREATE INDEX cards_deck_id ON cards(deck_id);

		-- Append-only. A row is written in the same transaction as the card
		-- update it describes (Store.AnswerCard), so the two can never
		-- disagree about what happened.
		CREATE TABLE review_log (
			id                  INTEGER PRIMARY KEY,
			card_id             INTEGER NOT NULL REFERENCES cards(id),
			reviewed_at_unix_ns INTEGER NOT NULL,
			grade               INTEGER NOT NULL CHECK (grade BETWEEN 0 AND 3),
			state_before        INTEGER NOT NULL,
			ef_before           REAL NOT NULL,
			ef_after            REAL NOT NULL,
			interval_before_ns  INTEGER NOT NULL,
			interval_after_ns   INTEGER NOT NULL
		);
		CREATE INDEX review_log_card_id ON review_log(card_id);

		CREATE TABLE collection_meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);

		-- Per-entity revision and deletion state for a later sync tier.
		-- Nothing reads or writes this table yet — no code in this build
		-- deletes a deck, note or card, let alone syncs one — but it is
		-- present from this first migration on purpose: adding it once sync
		-- actually exists would mean every row written before that point
		-- has no revision to merge against. usn (update sequence number)
		-- mirrors Anki's own field for the same purpose.
		CREATE TABLE sync_state (
			entity    TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			usn       INTEGER NOT NULL DEFAULT 0,
			deleted   INTEGER NOT NULL DEFAULT 0,
			op_log    TEXT,
			PRIMARY KEY (entity, entity_id)
		);
	`,
}

// migrate brings db to schemaVersion, refusing to touch a file written by a
// newer build rather than guess at a layout it doesn't recognise.
func migrate(db *sql.DB) error {
	var current int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("store: reading schema version: %w", err)
	}

	if current > schemaVersion {
		return fmt.Errorf("%w: collection is at version %d, this build supports up to %d",
			ErrUnsupportedSchema, current, schemaVersion)
	}

	for v := current + 1; v <= schemaVersion; v++ {
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("store: migration %d: %w", v, err)
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration %d: %w", v, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration %d: setting user_version: %w", v, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: migration %d: %w", v, err)
		}
	}
	return nil
}

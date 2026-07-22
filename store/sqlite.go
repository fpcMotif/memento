package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver; pure Go, no cgo

	"memento/content"
	"memento/srs"
)

// seededKey is the collection_meta row that records whether starting content
// has ever been written, so a second run never re-seeds or duplicates decks.
const seededKey = "seeded"

// SQLiteStore is the on-disk Store implementation: one file, no server, no
// network — review works exactly as well on a plane as at a desk.
type SQLiteStore struct {
	db *sql.DB
}

// Open opens (creating if necessary) the collection at path and brings it to
// the current schema. path == ":memory:" opens a private in-memory database,
// which is useful for tests and as a degrade-gracefully fallback when no
// writable directory can be resolved.
func Open(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	// SQLite serializes writers itself; a single shared connection avoids
	// SQLITE_BUSY from Go's connection pool handing two goroutines separate
	// connections to the same file.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: enabling foreign keys: %w", err)
	}
	// WAL survives a mid-write crash without corrupting the file — the
	// journal replays or is discarded on next open, never leaves a torn page.
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: enabling WAL: %w", err)
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) Seeded(ctx context.Context) (bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM collection_meta WHERE key = ?`, seededKey).Scan(&v)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: reading seeded flag: %w", err)
	}
	return v == "1", nil
}

// Seed writes decks as the collection's starting content in one transaction:
// a failure partway leaves the collection exactly as empty as it started,
// never half-seeded.
func (s *SQLiteStore) Seed(ctx context.Context, decks []Deck) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: seed: %w", err)
	}
	defer tx.Rollback()

	for _, deck := range decks {
		res, err := tx.ExecContext(ctx, `INSERT INTO decks (name) VALUES (?)`, deck.Name)
		if err != nil {
			return fmt.Errorf("store: seed deck %q: %w", deck.Name, err)
		}
		deckID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("store: seed deck %q: %w", deck.Name, err)
		}

		for _, c := range deck.Cards {
			if err := insertNoteAndCard(ctx, tx, deckID, c); err != nil {
				return fmt.Errorf("store: seed card %d in deck %q: %w", c.ID, deck.Name, err)
			}
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO collection_meta (key, value) VALUES (?, '1')
		 ON CONFLICT(key) DO UPDATE SET value = '1'`, seededKey); err != nil {
		return fmt.Errorf("store: seed: marking seeded: %w", err)
	}

	return tx.Commit()
}

// insertNoteAndCard writes a card's content as a note and its scheduling
// state as a card row sharing the card's ID — the two tables are one-to-one
// today, so borrowing the ID avoids a second identifier with no meaning yet.
func insertNoteAndCard(ctx context.Context, tx *sql.Tx, deckID int64, c srs.Card) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO notes (id, front_source, front_kind, back_source, back_kind) VALUES (?, ?, ?, ?, ?)`,
		c.ID, c.Front, int(c.FrontDialect), c.Back, int(c.BackDialect))
	if err != nil {
		return fmt.Errorf("note: %w", err)
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO cards (id, note_id, deck_id, state, ef, interval_ns, step, reps, lapses, due_unix_nano)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.ID, deckID, int(c.State), c.EF, int64(c.Interval), c.Step, c.Reps, c.Lapses, c.Due.UnixNano())
	if err != nil {
		return fmt.Errorf("card: %w", err)
	}
	return nil
}

func (s *SQLiteStore) LoadDecks(ctx context.Context) ([]Deck, error) {
	deckRows, err := s.db.QueryContext(ctx, `SELECT id, name FROM decks ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: loading decks: %w", err)
	}
	defer deckRows.Close()

	type deckRow struct {
		id   int64
		name string
	}
	var raw []deckRow
	for deckRows.Next() {
		var d deckRow
		if err := deckRows.Scan(&d.id, &d.name); err != nil {
			return nil, fmt.Errorf("store: loading decks: %w", err)
		}
		raw = append(raw, d)
	}
	if err := deckRows.Err(); err != nil {
		return nil, fmt.Errorf("store: loading decks: %w", err)
	}

	decks := make([]Deck, len(raw))
	for i, d := range raw {
		cards, err := s.loadCards(ctx, d.id)
		if err != nil {
			return nil, fmt.Errorf("store: loading deck %q: %w", d.name, err)
		}
		decks[i] = Deck{Name: d.name, Cards: cards}
	}
	return decks, nil
}

func (s *SQLiteStore) loadCards(ctx context.Context, deckID int64) ([]srs.Card, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, n.front_source, n.front_kind, n.back_source, n.back_kind,
		       c.state, c.ef, c.interval_ns, c.step, c.reps, c.lapses, c.due_unix_nano
		FROM cards c JOIN notes n ON n.id = c.note_id
		WHERE c.deck_id = ?
		ORDER BY c.id`, deckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cards []srs.Card
	for rows.Next() {
		var (
			c                   srs.Card
			frontKind, backKind int
			state               int
			intervalNS          int64
			dueNano             int64
		)
		if err := rows.Scan(&c.ID, &c.Front, &frontKind, &c.Back, &backKind,
			&state, &c.EF, &intervalNS, &c.Step, &c.Reps, &c.Lapses, &dueNano); err != nil {
			return nil, err
		}
		c.FrontDialect = content.Dialect(frontKind)
		c.BackDialect = content.Dialect(backKind)
		c.State = srs.State(state)
		c.Interval = time.Duration(intervalNS)
		c.Due = time.Unix(0, dueNano)
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

// AnswerCard writes the card's new scheduling state and appends a
// review-history row in a single transaction. If the process dies between
// the two writes, the transaction never commits and the card is read back
// exactly as it was before this answer — never updated with no history, or
// logged with no matching state.
func (s *SQLiteStore) AnswerCard(ctx context.Context, before, after srs.Card, grade srs.Grade, reviewedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: answer card %d: %w", before.ID, err)
	}
	defer tx.Rollback()

	if err := updateCardTx(ctx, tx, after); err != nil {
		return fmt.Errorf("store: answer card %d: %w", before.ID, err)
	}
	if err := insertReviewTx(ctx, tx, before, after, grade, reviewedAt); err != nil {
		return fmt.Errorf("store: answer card %d: %w", before.ID, err)
	}

	return tx.Commit()
}

// ReviewHistory returns a card's review history, oldest first.
func (s *SQLiteStore) ReviewHistory(ctx context.Context, cardID int) ([]ReviewEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT reviewed_at_unix_ns, grade, state_before, ef_before, ef_after, interval_before_ns, interval_after_ns
		FROM review_log
		WHERE card_id = ?
		ORDER BY id`, cardID)
	if err != nil {
		return nil, fmt.Errorf("store: loading review history for card %d: %w", cardID, err)
	}
	defer rows.Close()

	var entries []ReviewEntry
	for rows.Next() {
		var (
			e                       ReviewEntry
			reviewedAtNano          int64
			grade, stateBefore      int
			ivlBeforeNS, ivlAfterNS int64
		)
		if err := rows.Scan(&reviewedAtNano, &grade, &stateBefore, &e.EFBefore, &e.EFAfter, &ivlBeforeNS, &ivlAfterNS); err != nil {
			return nil, err
		}
		e.CardID = cardID
		e.ReviewedAt = time.Unix(0, reviewedAtNano)
		e.Grade = srs.Grade(grade)
		e.StateBefore = srs.State(stateBefore)
		e.IntervalBefore = time.Duration(ivlBeforeNS)
		e.IntervalAfter = time.Duration(ivlAfterNS)
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func updateCardTx(ctx context.Context, tx *sql.Tx, c srs.Card) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE cards SET state = ?, ef = ?, interval_ns = ?, step = ?, reps = ?, lapses = ?, due_unix_nano = ?
		 WHERE id = ?`,
		int(c.State), c.EF, int64(c.Interval), c.Step, c.Reps, c.Lapses, c.Due.UnixNano(), c.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("card %d not found", c.ID)
	}
	return nil
}

func insertReviewTx(ctx context.Context, tx *sql.Tx, before, after srs.Card, grade srs.Grade, reviewedAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO review_log
		 (card_id, reviewed_at_unix_ns, grade, state_before, ef_before, ef_after, interval_before_ns, interval_after_ns)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		before.ID, reviewedAt.UnixNano(), int(grade), int(before.State),
		before.EF, after.EF, int64(before.Interval), int64(after.Interval))
	return err
}

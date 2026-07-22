package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"memento/content"
	"memento/srs"
)

func sampleDeck(now time.Time) []Deck {
	basic := srs.NewCard(1, "front", "back", now)
	math := srs.NewCard(2, "$ integral_(-oo)^(oo) e^(-x^2) dif x $", "$ sqrt(pi) $", now)
	math.FrontDialect = content.Typst
	math.BackDialect = content.Typst
	tex := srs.NewCard(3, `\(\frac{d}{dx} e^{x}\)`, `\(e^{x}\)`, now)
	tex.FrontDialect = content.TeX
	tex.BackDialect = content.TeX

	return []Deck{
		{Name: "Deck A", Cards: []srs.Card{basic, math}},
		{Name: "Deck B", Cards: []srs.Card{tex}},
	}
}

// sameCard compares two cards for equality. time.Time can't be compared with
// == — Due survives a round trip to the same instant, but not necessarily the
// same location or monotonic reading, so Equal is the correct check.
func sameCard(a, b srs.Card) bool {
	return a.ID == b.ID && a.Front == b.Front && a.Back == b.Back &&
		a.FrontDialect == b.FrontDialect && a.BackDialect == b.BackDialect &&
		a.State == b.State && a.EF == b.EF && a.Interval == b.Interval &&
		a.Step == b.Step && a.Reps == b.Reps && a.Lapses == b.Lapses &&
		a.Due.Equal(b.Due)
}

func openTemp(t *testing.T) (*SQLiteStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "collection.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func TestSeedThenLoadRoundTripsDecksAndCards(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)

	want := sampleDeck(now)
	if err := s.Seed(ctx, want); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	got, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d decks, want %d", len(got), len(want))
	}
	for i, d := range want {
		if got[i].Name != d.Name {
			t.Errorf("deck %d name = %q, want %q", i, got[i].Name, d.Name)
		}
		if len(got[i].Cards) != len(d.Cards) {
			t.Fatalf("deck %q: got %d cards, want %d", d.Name, len(got[i].Cards), len(d.Cards))
		}
		for j, c := range d.Cards {
			if !sameCard(got[i].Cards[j], c) {
				t.Errorf("deck %q card %d = %+v, want %+v", d.Name, j, got[i].Cards[j], c)
			}
		}
	}
}

// Imported maths must survive storage exactly as authored — a byte lost or
// substituted here would silently corrupt a formula.
func TestMathFieldsRoundTripByteForByte(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Now()

	typstSrc := `$ sum_(n=1)^oo 1/n^2 = pi^2/6 $`
	texSrc := `\[ \int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi} \]`

	typst := srs.NewCard(1, typstSrc, typstSrc, now)
	typst.FrontDialect, typst.BackDialect = content.Typst, content.Typst
	tex := srs.NewCard(2, texSrc, texSrc, now)
	tex.FrontDialect, tex.BackDialect = content.TeX, content.TeX

	if err := s.Seed(ctx, []Deck{{Name: "Math", Cards: []srs.Card{typst, tex}}}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	decks, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	cards := decks[0].Cards

	if cards[0].Front != typstSrc || cards[0].Back != typstSrc {
		t.Errorf("typst card = %q / %q, want %q / %q", cards[0].Front, cards[0].Back, typstSrc, typstSrc)
	}
	if cards[0].FrontDialect != content.Typst || cards[0].BackDialect != content.Typst {
		t.Errorf("typst dialect = %v / %v, want Typst", cards[0].FrontDialect, cards[0].BackDialect)
	}
	if cards[1].Front != texSrc || cards[1].Back != texSrc {
		t.Errorf("tex card = %q / %q, want %q / %q", cards[1].Front, cards[1].Back, texSrc, texSrc)
	}
	if cards[1].FrontDialect != content.TeX || cards[1].BackDialect != content.TeX {
		t.Errorf("tex dialect = %v / %v, want TeX", cards[1].FrontDialect, cards[1].BackDialect)
	}
}

func TestSeededReportsFalseThenTrue(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	seeded, err := s.Seeded(ctx)
	if err != nil {
		t.Fatalf("Seeded: %v", err)
	}
	if seeded {
		t.Fatal("a fresh collection must not report seeded")
	}

	if err := s.Seed(ctx, sampleDeck(time.Now())); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	seeded, err = s.Seeded(ctx)
	if err != nil {
		t.Fatalf("Seeded: %v", err)
	}
	if !seeded {
		t.Fatal("after Seed, Seeded must report true")
	}
}

// The whole point of persistence: closing and reopening the same file must
// not lose or duplicate anything, whether or not a seed happened first.
func TestPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection.db")
	now := time.Now()

	s1, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s1.Seed(context.Background(), sampleDeck(now)); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	seeded, err := s2.Seeded(context.Background())
	if err != nil {
		t.Fatalf("Seeded: %v", err)
	}
	if !seeded {
		t.Fatal("seeded flag must survive a reopen")
	}

	decks, err := s2.LoadDecks(context.Background())
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	want := sampleDeck(now)
	total := 0
	for i, d := range decks {
		total += len(d.Cards)
		if len(d.Cards) != len(want[i].Cards) {
			t.Errorf("deck %q: %d cards after reopen, want %d", d.Name, len(d.Cards), len(want[i].Cards))
		}
	}
	if total != 3 {
		t.Errorf("total cards after reopen = %d, want 3 (not duplicated)", total)
	}
}

// Seeding twice must never be attempted by a well-behaved caller (it checks
// Seeded first), but Seed itself must not silently double the collection if
// it ever is — this pins down what "do not duplicate" means concretely.
func TestSeedingTwiceDoesNotDuplicate(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	decks := sampleDeck(time.Now())

	if err := s.Seed(ctx, decks); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	seeded, _ := s.Seeded(ctx)
	if !seeded {
		t.Fatal("expected seeded after first Seed")
	}

	// A caller that skips the Seeded check and seeds again would collide on
	// the unique deck name rather than silently duplicate rows.
	if err := s.Seed(ctx, decks); err == nil {
		t.Fatal("seeding a second time with colliding deck names must fail, not duplicate")
	}

	got, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	total := 0
	for _, d := range got {
		total += len(d.Cards)
	}
	if total != 3 {
		t.Errorf("total cards = %d, want 3 (unchanged by the failed re-seed)", total)
	}
}

func TestAnswerCardPersistsStateAndHistoryTogether(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)

	before := srs.NewCard(1, "q", "a", now)
	if err := s.Seed(ctx, []Deck{{Name: "D", Cards: []srs.Card{before}}}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	after := srs.Apply(before, srs.Good, now)
	reviewedAt := now.Add(time.Second)
	if err := s.AnswerCard(ctx, before, after, srs.Good, reviewedAt); err != nil {
		t.Fatalf("AnswerCard: %v", err)
	}

	decks, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	got := decks[0].Cards[0]
	if !sameCard(got, after) {
		t.Errorf("persisted card = %+v, want %+v", got, after)
	}

	history, err := s.ReviewHistory(ctx, before.ID)
	if err != nil {
		t.Fatalf("ReviewHistory: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("review history for card = %d entries, want 1", len(history))
	}
	entry := history[0]
	if entry.Grade != srs.Good || entry.StateBefore != before.State || entry.EFBefore != before.EF || entry.EFAfter != after.EF {
		t.Errorf("history entry = %+v, want grade=Good state_before=%v ef %v->%v", entry, before.State, before.EF, after.EF)
	}
	if !entry.ReviewedAt.Equal(reviewedAt) {
		t.Errorf("history entry reviewed_at = %v, want %v", entry.ReviewedAt, reviewedAt)
	}
}

// Review history accumulates: a second answer must add a second row, not
// replace the first, so a scheduler can later learn from the full history.
func TestReviewHistoryAccumulatesAcrossAnswers(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Now()

	c := srs.NewCard(1, "q", "a", now)
	if err := s.Seed(ctx, []Deck{{Name: "D", Cards: []srs.Card{c}}}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	grades := []srs.Grade{srs.Good, srs.Again, srs.Hard}
	cur := c
	for _, g := range grades {
		next := srs.Apply(cur, g, now)
		if err := s.AnswerCard(ctx, cur, next, g, now); err != nil {
			t.Fatalf("AnswerCard(%v): %v", g, err)
		}
		cur = next
	}

	history, err := s.ReviewHistory(ctx, c.ID)
	if err != nil {
		t.Fatalf("ReviewHistory: %v", err)
	}
	if len(history) != len(grades) {
		t.Fatalf("review history entries = %d, want %d", len(history), len(grades))
	}
	for i, want := range grades {
		if history[i].Grade != want {
			t.Errorf("history[%d].Grade = %v, want %v (history must stay in the order answers happened)", i, history[i].Grade, want)
		}
	}
}

// AnswerCard on a card that was never seeded must fail the whole transaction
// rather than leave an orphaned history row with no matching card update.
func TestAnswerCardUnknownCardFailsAtomically(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Now()

	ghost := srs.NewCard(999, "q", "a", now)
	after := srs.Apply(ghost, srs.Good, now)
	if err := s.AnswerCard(ctx, ghost, after, srs.Good, now); err == nil {
		t.Fatal("expected an error answering a card that was never seeded")
	}

	history, err := s.ReviewHistory(ctx, ghost.ID)
	if err != nil {
		t.Fatalf("ReviewHistory: %v", err)
	}
	if len(history) != 0 {
		t.Errorf("review history entries = %d, want 0 (the failed write must not leave a history row)", len(history))
	}
}

// AnswerCard writes the card update and the history row in one transaction,
// so a failure on the *second* write must undo the first — otherwise a crash
// between the two halves of an answer would leave a card whose state has no
// matching history entry.
func TestAnswerCardRollsBackCardUpdateWhenHistoryWriteFails(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := time.Now()

	before := srs.NewCard(1, "q", "a", now)
	if err := s.Seed(ctx, []Deck{{Name: "D", Cards: []srs.Card{before}}}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	after := srs.Apply(before, srs.Good, now)
	invalidGrade := srs.Grade(99) // violates review_log's grade CHECK constraint

	if err := s.AnswerCard(ctx, before, after, invalidGrade, now); err == nil {
		t.Fatal("expected an error from the invalid grade")
	}

	decks, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	got := decks[0].Cards[0]
	if !sameCard(got, before) {
		t.Errorf("card after a failed answer = %+v, want it unchanged at %+v (the card update must roll back too)", got, before)
	}

	history, err := s.ReviewHistory(ctx, before.ID)
	if err != nil {
		t.Fatalf("ReviewHistory: %v", err)
	}
	if len(history) != 0 {
		t.Errorf("review history entries = %d, want 0", len(history))
	}
}

// database/sql hands out a fresh, empty database per connection for
// ":memory:" SQLite unless the pool is pinned to one connection — a classic
// footgun where writes made through one call seem to vanish on the next.
// Open must guard against it so the in-memory fallback path is actually
// usable, not silently broken.
func TestOpenInMemoryKeepsDataAcrossCalls(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	if err := s.Seed(ctx, sampleDeck(time.Now())); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	decks, err := s.LoadDecks(ctx)
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	if len(decks) != 2 {
		t.Errorf("got %d decks back from the same in-memory store, want 2", len(decks))
	}
}

func TestOpenRefusesANewerSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection.db")

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 999`); err != nil {
		t.Fatalf("bumping user_version: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	_, err = Open(path)
	if err == nil {
		t.Fatal("expected an error opening a collection from a newer schema version")
	}
	if !errors.Is(err, ErrUnsupportedSchema) {
		t.Errorf("Open error = %v, want it to wrap ErrUnsupportedSchema", err)
	}
}

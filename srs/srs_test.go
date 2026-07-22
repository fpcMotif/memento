package srs

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUpcomingReturnsQueuedCardsWithoutTheCurrentOne(t *testing.T) {
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	s := NewSession([]Card{
		NewCard(1, "a", "", now), NewCard(2, "b", "", now),
		NewCard(3, "c", "", now), NewCard(4, "d", "", now),
	}, now, 10)

	got := s.Upcoming(2)
	if len(got) != 2 {
		t.Fatalf("Upcoming(2) returned %d cards, want 2", len(got))
	}
	if got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("got ids %d,%d; want the two cards after the current one (2,3)", got[0].ID, got[1].ID)
	}
}

func TestUpcomingIsBoundedAndSafeAtTheEdges(t *testing.T) {
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	s := NewSession([]Card{NewCard(1, "a", "", now), NewCard(2, "b", "", now)}, now, 10)

	if got := s.Upcoming(10); len(got) != 1 {
		t.Errorf("asking for more than the queue holds returned %d, want 1", len(got))
	}
	if got := s.Upcoming(0); got != nil {
		t.Errorf("Upcoming(0) = %v, want nil", got)
	}
	if got := (Session{}).Upcoming(3); got != nil {
		t.Errorf("an empty session must yield nothing, got %v", got)
	}
}

// The returned slice must not alias the queue, or a caller could reorder a
// session's scheduling by mutating what looks like a read-only view.
func TestUpcomingDoesNotAliasTheQueue(t *testing.T) {
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	s := NewSession([]Card{NewCard(1, "a", "", now), NewCard(2, "b", "", now)}, now, 10)

	got := s.Upcoming(1)
	got[0].ID = 999

	if again := s.Upcoming(1); again[0].ID != 2 {
		t.Errorf("mutating the returned slice changed the session queue (id=%d)", again[0].ID)
	}
}

// srs is the keepable core precisely because it depends on nothing but its
// own inputs. A storage or render import here would mean the scheduler could
// no longer be reused, tested or rewritten around independently of either.
func TestPackageDependsOnNeitherStoreNorRenderer(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, "memento/srs").Output()
	if err != nil {
		t.Skipf("go list unavailable: %v", err)
	}
	deps := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, forbidden := range []string{"memento/store", "memento/render", "database/sql", "net", "net/http"} {
		if slices.Contains(deps, forbidden) {
			t.Errorf("srs depends on %s; the scheduler must stay pure of storage and I/O", forbidden)
		}
	}
}

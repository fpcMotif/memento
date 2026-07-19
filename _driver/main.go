// Throwaway verification driver for srs. Run: go run ./_driver
// The leading underscore keeps it out of go build ./...
package main

import (
	"fmt"
	"os"
	"time"

	"memento/srs"
)

var fails int

func check(name string, got, want any) {
	if fmt.Sprint(got) == fmt.Sprint(want) {
		fmt.Printf("PASS  %-45s %v\n", name, got)
	} else {
		fails++
		fmt.Printf("FAIL  %-45s got %v want %v\n", name, got, want)
	}
}

func main() {
	now := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	d := func(n float64) time.Duration { return time.Duration(n * 24 * float64(time.Hour)) }

	// learning ladder: Good x3 = 1m, 10m, graduate 1d review
	c := srs.NewCard(1, "q", "a", now)
	c = srs.Apply(c, srs.Good, now)
	check("new+Good interval", c.Interval, time.Minute)
	check("new+Good state", c.State, srs.StateLearning)
	c = srs.Apply(c, srs.Good, now)
	check("learn+Good interval", c.Interval, 10*time.Minute)
	c = srs.Apply(c, srs.Good, now)
	check("graduate interval", c.Interval, 24*time.Hour)
	check("graduate state", c.State, srs.StateReview)

	// Easy on new graduates at 4d
	e := srs.Apply(srs.NewCard(2, "q", "a", now), srs.Easy, now)
	check("new+Easy interval", e.Interval, d(4))
	check("new+Easy state", e.State, srs.StateReview)

	// review card 10d, EF 2.5
	r := srs.Card{ID: 3, State: srs.StateReview, EF: 2.5, Interval: d(10), Due: now}
	check("review+Hard ivl (12d)", srs.Apply(r, srs.Hard, now).Interval, d(12))
	check("review+Hard EF", srs.Apply(r, srs.Hard, now).EF, 2.35)
	check("review+Good ivl (25d)", srs.Apply(r, srs.Good, now).Interval, d(25))
	check("review+Good EF unchanged", srs.Apply(r, srs.Good, now).EF, 2.5)
	check("review+Easy ivl (32.5d)", srs.Apply(r, srs.Easy, now).Interval, d(32.5))
	check("review+Easy EF", srs.Apply(r, srs.Easy, now).EF, 2.65)

	// lapse: 10m relearn step, EF -0.2, then one Good re-graduates at 1d
	lapsed := srs.Apply(r, srs.Again, now)
	check("lapse interval", lapsed.Interval, 10*time.Minute)
	check("lapse EF", lapsed.EF, 2.3)
	check("lapse lapses", lapsed.Lapses, 1)
	check("lapse state", lapsed.State, srs.StateLearning)
	regrad := srs.Apply(lapsed, srs.Good, now)
	check("relearn+Good re-graduates", regrad.State, srs.StateReview)
	check("relearn+Good ivl (1d)", regrad.Interval, 24*time.Hour)

	// EF floor
	low := srs.Card{ID: 4, State: srs.StateReview, EF: 1.35, Interval: d(2), Due: now}
	check("EF floor on lapse", srs.Apply(low, srs.Again, now).EF, 1.3)
	// min review interval: 12h card + Hard -> clamped to 1d
	tiny := srs.Card{ID: 5, State: srs.StateReview, EF: 2.5, Interval: 12 * time.Hour, Due: now}
	check("min review ivl clamp", srs.Apply(tiny, srs.Hard, now).Interval, 24*time.Hour)

	// Preview must match Apply for every grade
	for g := srs.Again; g <= srs.Easy; g++ {
		check(fmt.Sprintf("preview==apply grade %d", g),
			srs.Preview(r, now)[g], srs.Apply(r, g, now).Interval)
	}

	// FormatIvl
	check("fmt 1m", srs.FormatIvl(time.Minute), "1m")
	check("fmt 10m", srs.FormatIvl(10*time.Minute), "10m")
	check("fmt 3d", srs.FormatIvl(d(3)), "3d")
	check("fmt 2mo", srs.FormatIvl(d(65)), "2mo")

	// session: 2 due review + 3 new (maxNew 2) -> queue of 4
	cards := []srs.Card{
		{ID: 10, State: srs.StateReview, EF: 2.5, Interval: d(3), Due: now.Add(-time.Hour)},
		{ID: 11, State: srs.StateReview, EF: 2.5, Interval: d(3), Due: now.Add(time.Hour)}, // not due
		srs.NewCard(12, "q", "a", now),
		srs.NewCard(13, "q", "a", now),
		srs.NewCard(14, "q", "a", now),
	}
	s := srs.NewSession(cards, now, 2)
	check("queue size (1 due + 2 new)", s.Stats().Remaining, 3)
	cur, _ := s.Current()
	check("due review first", cur.ID, 10)

	// Again requeues, doesn't drop; card comes back
	s = s.Answer(srs.Again, now)
	check("again keeps remaining", s.Stats().Remaining, 3)
	check("again count", s.Stats().Again, 1)
	s = s.Answer(srs.Good, now) // card 12 (new): stays learning -> leaves queue? NO: learning cards leave queue on non-Again
	s = s.Answer(srs.Good, now) // card 13
	cur, _ = s.Current()
	check("requeued card returns", cur.ID, 10)
	s = s.Answer(srs.Good, now)
	_, ok := s.Current()
	check("session done", ok, false)
	check("finished cards synced", len(s.Finished()), 3)
	check("done count", s.Stats().Done, 3)
	check("perGrade sums to answers", s.Stats().PerGrade[0]+s.Stats().PerGrade[2], 4)

	// Answer on empty session is a no-op
	check("empty answer no-op", s.Answer(srs.Good, now).Stats().Done, 3)

	fmt.Println()
	if fails > 0 {
		fmt.Printf("%d FAILURES\n", fails)
		os.Exit(1)
	}
	fmt.Println("ALL PASS")
}

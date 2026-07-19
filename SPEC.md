# memento — prototype SPEC (v0)

**PROTOTYPE. Throwaway.** Question it answers: *what should a Crush-style terminal Anki feel like — and does an SM-2-lite state model hold up under a real review loop?*

Run: `go run .`

## Stack

Go, `github.com/charmbracelet/bubbletea` (v1), `bubbles`, `lipgloss` (v1). No persistence — all in memory. No tests. No error handling beyond runnable.

## Visual language (Crush-inspired)

- Accent: purple `#7D56F4` / magenta `#F25D94` gradient feel; dim gray `#666` for secondary text; charcoal backgrounds only via subtle border contrast (respect terminal bg — do NOT paint full-screen backgrounds).
- Rounded borders (`lipgloss.RoundedBorder()`), generous padding on cards.
- Bottom status/help bar: dim keys, one line, always visible — `space flip · 1-4 grade · v variant · esc decks · q quit`.
- Header: app name `memento` bold accent + current deck name dim.

## Architecture

```
srs/srs.go   — PURE logic module. No I/O, no bubbletea imports. The keepable part.
data.go      — sample decks (package main).
main.go      — bubbletea Model, update, screen routing.
ui.go        — views: deck list, 3 review variants, summary. All lipgloss.
```

## srs package — contract (implement exactly this surface)

```go
type State int // StateNew, StateLearning, StateReview

type Grade int // Again=0, Hard=1, Good=2, Easy=3

type Card struct {
    ID       int
    Front    string
    Back     string
    State    State
    EF       float64       // ease factor, starts 2.5, floor 1.3
    Interval time.Duration // current interval
    Step     int           // learning step index
    Reps     int
    Lapses   int
    Due      time.Time
}

func NewCard(id int, front, back string, now time.Time) Card

// Apply returns the updated card. Pure: (card, grade, now) -> card.
func Apply(c Card, g Grade, now time.Time) Card

// Preview returns the interval each grade would produce — shown under grade buttons.
func Preview(c Card, now time.Time) [4]time.Duration

// FormatIvl renders a duration Anki-style: "1m", "10m", "1d", "3d", "2mo".
func FormatIvl(d time.Duration) string

type Session struct { /* queue of cards for one deck run */ }

func NewSession(cards []Card, now time.Time, maxNew int) Session
func (s Session) Current() (Card, bool)     // false when done
func (s Session) Answer(g Grade, now time.Time) Session // Again requeues card later in queue
func (s Session) Stats() SessionStats       // done, remaining, againCount, perGrade [4]int
```

Scheduling rules (SM-2 lite):
- New/learning steps: `1m → 10m → 1d` (graduate to Review after last step). Again resets to step 0. Easy on a new card graduates immediately at 4d.
- Review cards: Again → lapse (Lapses++, back to learning step 1 = 10m, EF −0.2); Hard → ivl×1.2, EF −0.15; Good → ivl×EF; Easy → ivl×EF×1.3, EF +0.15. EF floor 1.3. Min review ivl 1d.

## Screens & state machine

`screenDecks → screenReview (question ⇄ answer) → screenSummary → screenDecks`

- **Decks**: list decks, `due / new / total` counts, `enter` studies, `↑↓/jk` move.
- **Review**: question shown → `space`/`enter` flips → grade `1-4` applies + advances. `v` cycles variant A/B/C live. Show per-grade interval previews (from `srs.Preview`) on the answer side.
- **Summary**: counts per grade, again-rate, `enter` back to decks.

## Three review variants — structurally different, cycled with `v`

- **A "Zen"**: everything centered, lots of whitespace. Card in a rounded border mid-screen, thin progress bar above, grade previews as 4 centered pills. Minimal chrome.
- **B "Cockpit"**: two panes. Left 60%: card. Right 40%: live session stats panel (remaining, done, again count, per-grade tally, current card EF/interval/lapses). Dense, bordered panes, for the stats-hungry.
- **C "Ticker"**: full-width stacked. Deck+progress header strip, question block, heavy divider, answer block, grade row as one full-width segmented bar `[1 Again 10m | 2 Hard 1.2d | 3 Good 3d | 4 Easy 5d]`. Dense/retro.

Variant name shown in the status bar, e.g. `variant B · Cockpit`.

## data.go contract

```go
type Deck struct {
    Name  string
    Cards []srs.Card
}
var Decks []Deck // 3 decks, ~10-12 cards each, mixed State/Due so deck list shows real due/new counts
```

Decks: "Go stdlib" (front: package/func Q, back: answer), "Japanese N5" (vocab), "Unix flags" (command flags). Build cards with `srs.NewCard`, then hand-tweak some to StateReview with past-due `Due` and varied `EF`/`Interval` so the queue is realistic. Use a fixed base time `time.Now()` at init.

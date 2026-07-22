package main

import (
	"time"

	"memento/content"
	"memento/srs"
	"memento/store"
)

// Deck is store.Deck under the name the rest of the app uses. Aliasing it
// here means call sites in main.go and ui.go never have to say "store." for
// a type that, to them, isn't a storage concern.
type Deck = store.Deck

// Decks is the deck list the UI reads. init() seeds it with the compiled-in
// sample content so a model built without a store — every test in this
// package — sees exactly what the prototype always shipped. main() replaces
// it after opening the collection: first-run seeds this same sample content
// into the store, every later run loads what's actually been reviewed.
var Decks []Deck

func init() {
	Decks = sampleDecks(time.Now())
}

// sampleDecks builds the hand-tuned sample content: three plain-text decks
// plus a maths deck that exercises the render seam. It is both the app's
// compiled-in default and the collection's first-run seed — one definition,
// so the two can never drift apart.
func sampleDecks(now time.Time) []Deck {
	// Deck 1: Go stdlib (10 cards)
	goStdlibCards := []srs.Card{
		srs.NewCard(1, "What does strings.Contains do?", "Returns true if a string contains a substring", now),
		srs.NewCard(2, "How do you split a string in Go?", "strings.Split(s, sep)", now),
		srs.NewCard(3, "What is the zero value of a slice?", "nil", now),
		srs.NewCard(4, "How do you append to a slice?", "append(slice, elem)", now),
		srs.NewCard(5, "What does len() return for a string?", "Byte count, not rune count", now),
		srs.NewCard(6, "How do you create a buffered channel?", "make(chan T, size)", now),
		srs.NewCard(7, "What is a defer statement used for?", "Schedules a function to run after return", now),
		srs.NewCard(8, "How do you write to stdout?", "fmt.Println() or fmt.Printf()", now),
		srs.NewCard(9, "What does io.Copy do?", "Copies from src to dst until EOF", now),
		srs.NewCard(10, "How do you handle errors in Go?", "Check if err != nil and handle appropriately", now),
	}

	// Set some to StateReview with past-due times
	goStdlibCards[0].State = srs.StateReview
	goStdlibCards[0].Due = now.Add(-2 * 24 * time.Hour)
	goStdlibCards[0].EF = 2.5
	goStdlibCards[0].Interval = 10 * 24 * time.Hour
	goStdlibCards[0].Reps = 8

	goStdlibCards[3].State = srs.StateReview
	goStdlibCards[3].Due = now.Add(-5 * 24 * time.Hour)
	goStdlibCards[3].EF = 2.1
	goStdlibCards[3].Interval = 7 * 24 * time.Hour
	goStdlibCards[3].Reps = 5
	goStdlibCards[3].Lapses = 1

	goStdlibCards[6].State = srs.StateReview
	goStdlibCards[6].Due = now.Add(-1 * 24 * time.Hour)
	goStdlibCards[6].EF = 2.3
	goStdlibCards[6].Interval = 20 * 24 * time.Hour
	goStdlibCards[6].Reps = 12

	// Keep one as StateLearning
	goStdlibCards[8].State = srs.StateLearning
	goStdlibCards[8].Step = 1
	goStdlibCards[8].Due = now.Add(1 * time.Minute)

	// Deck 2: Japanese N5 (11 cards)
	japaneseCards := []srs.Card{
		srs.NewCard(11, "小さい (chiisai)", "small", now),
		srs.NewCard(12, "大きい (ookii)", "big", now),
		srs.NewCard(13, "温かい (atatakai)", "warm", now),
		srs.NewCard(14, "寒い (samui)", "cold", now),
		srs.NewCard(15, "軽い (karui)", "light (weight)", now),
		srs.NewCard(16, "重い (omoi)", "heavy", now),
		srs.NewCard(17, "速い (hayai)", "fast", now),
		srs.NewCard(18, "遅い (osoi)", "slow", now),
		srs.NewCard(19, "強い (tsuyoi)", "strong", now),
		srs.NewCard(20, "弱い (yowai)", "weak", now),
		srs.NewCard(21, "美しい (utsukushii)", "beautiful", now),
	}

	// Set some to StateReview
	japaneseCards[1].State = srs.StateReview
	japaneseCards[1].Due = now.Add(-3 * 24 * time.Hour)
	japaneseCards[1].EF = 1.9
	japaneseCards[1].Interval = 5 * 24 * time.Hour
	japaneseCards[1].Reps = 4

	japaneseCards[5].State = srs.StateReview
	japaneseCards[5].Due = now.Add(-7 * 24 * time.Hour)
	japaneseCards[5].EF = 2.2
	japaneseCards[5].Interval = 15 * 24 * time.Hour
	japaneseCards[5].Reps = 10
	japaneseCards[5].Lapses = 1

	japaneseCards[9].State = srs.StateReview
	japaneseCards[9].Due = now.Add(-1 * time.Hour)
	japaneseCards[9].EF = 2.6
	japaneseCards[9].Interval = 18 * 24 * time.Hour
	japaneseCards[9].Reps = 11

	japaneseCards[10].State = srs.StateLearning
	japaneseCards[10].Step = 1
	japaneseCards[10].Due = now.Add(10 * time.Minute)

	// Deck 3: Unix flags (12 cards)
	unixCards := []srs.Card{
		srs.NewCard(22, "What is the ls -l flag?", "Long format listing", now),
		srs.NewCard(23, "What does find -name do?", "Find files by name", now),
		srs.NewCard(24, "What is grep -v?", "Invert match (show non-matching lines)", now),
		srs.NewCard(25, "What does chmod +x do?", "Make file executable", now),
		srs.NewCard(26, "What is sed 's/a/b/'?", "Substitute first 'a' with 'b'", now),
		srs.NewCard(27, "What does tar -xvf do?", "Extract verbose with filename", now),
		srs.NewCard(28, "What is awk -F?", "Field separator", now),
		srs.NewCard(29, "What does kill -9 do?", "Force kill process (SIGKILL)", now),
		srs.NewCard(30, "What is ps aux?", "Show all processes with user info", now),
		srs.NewCard(31, "What does curl -X do?", "Specify HTTP method", now),
		srs.NewCard(32, "What is dd if=/dev/zero of=file?", "Create file with zeros", now),
		srs.NewCard(33, "What does mount -o ro do?", "Mount read-only", now),
	}

	// Set some to StateReview
	unixCards[0].State = srs.StateReview
	unixCards[0].Due = now.Add(-4 * 24 * time.Hour)
	unixCards[0].EF = 2.4
	unixCards[0].Interval = 8 * 24 * time.Hour
	unixCards[0].Reps = 6

	unixCards[4].State = srs.StateReview
	unixCards[4].Due = now.Add(-6 * 24 * time.Hour)
	unixCards[4].EF = 1.8
	unixCards[4].Interval = 3 * 24 * time.Hour
	unixCards[4].Reps = 3
	unixCards[4].Lapses = 2

	unixCards[8].State = srs.StateReview
	unixCards[8].Due = now.Add(-12 * time.Hour)
	unixCards[8].EF = 2.7
	unixCards[8].Interval = 20 * 24 * time.Hour
	unixCards[8].Reps = 15

	unixCards[11].State = srs.StateReview
	unixCards[11].Due = now.Add(-10 * 24 * time.Hour)
	unixCards[11].EF = 2.0
	unixCards[11].Interval = 6 * 24 * time.Hour
	unixCards[11].Reps = 5
	unixCards[11].Lapses = 1

	// Deck 4: Calculus (math) — exercises the render seam. New memento cards
	// author in Typst; card 37 is imported-from-Anki TeX whose source is
	// preserved verbatim and never translated. Each field is a single block
	// formula (inline text+math mixing is a later concern).
	calcCards := []srs.Card{
		srs.NewCard(34, "$ integral_(-oo)^(oo) e^(-x^2) dif x $", "$ sqrt(pi) $", now),
		srs.NewCard(35, "$ d/(d x) sin(x) $", "$ cos(x) $", now),
		srs.NewCard(36, "$ sum_(n=1)^oo 1/n^2 $", "$ pi^2/6 $", now),
		srs.NewCard(37, `\(\frac{d}{dx} e^{x}\)`, `\(e^{x}\)`, now),
	}
	for i := range calcCards {
		calcCards[i].FrontDialect = content.Typst
		calcCards[i].BackDialect = content.Typst
	}
	calcCards[3].FrontDialect = content.TeX // imported Anki/MathJax card
	calcCards[3].BackDialect = content.TeX

	calcCards[0].State = srs.StateReview
	calcCards[0].Due = now.Add(-1 * 24 * time.Hour)
	calcCards[0].EF = 2.4
	calcCards[0].Interval = 6 * 24 * time.Hour
	calcCards[0].Reps = 5

	calcCards[2].State = srs.StateReview
	calcCards[2].Due = now.Add(-2 * time.Hour)
	calcCards[2].EF = 2.2
	calcCards[2].Interval = 9 * 24 * time.Hour
	calcCards[2].Reps = 7

	return []Deck{
		{Name: "Go stdlib", Cards: goStdlibCards},
		{Name: "Japanese N5", Cards: japaneseCards},
		{Name: "Unix flags", Cards: unixCards},
		{Name: "Calculus", Cards: calcCards},
	}
}

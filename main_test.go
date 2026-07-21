package main

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"memento/content"
	"memento/render"
	"memento/srs"
)

// testModel pins the render pipeline to the source floor. initialModel probes
// the real terminal, so without this the results would differ depending on
// whether the suite runs inside Ghostty/Kitty.
func testModel() model {
	m := initialModel()
	m.renderer = render.SourceRenderer{}
	m.caps = render.Capabilities{Graphics: render.GraphicsNone}
	m.cell = render.CellMetrics{}
	return m
}

// Compiling math is pointless on a terminal that cannot draw it, so a
// graphics-less terminal must stay on the source floor no matter what is
// installed.
func TestPickRendererSkipsCompilerWithoutGraphics(t *testing.T) {
	if _, ok := pickRenderer(render.Capabilities{Graphics: render.GraphicsNone}).(render.SourceRenderer); !ok {
		t.Error("without a graphics protocol the renderer must be the source floor")
	}
}

func TestPickRendererUsesTypstWhenGraphicsAvailable(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst not installed")
	}
	r := pickRenderer(render.Capabilities{Graphics: render.GraphicsKitty})
	router, ok := r.(render.Router)
	if !ok {
		t.Fatalf("expected a dialect Router, got %T", r)
	}
	if router.Typst == nil {
		t.Error("Typst renderer must be wired when the binary is present")
	}
	if router.Fallback == nil {
		t.Error("a fallback must remain for dialects with no compiler yet")
	}
}

// A math field must dispatch a render command whose result, fed back through
// Update, becomes what the view resolves for that side.
func TestRenderSideDispatchesAndResolves(t *testing.T) {
	m := testModel()
	card := srs.NewCard(1, "$ e^(i pi) + 1 = 0 $", "$ 0 $", time.Now())
	card.FrontDialect = content.Typst

	cmd := m.renderSide(card, sideQuestion)
	if cmd == nil {
		t.Fatal("expected a render command for a Typst field, got nil")
	}

	msg := cmd()
	ready, ok := msg.(mathReadyMsg)
	if !ok {
		t.Fatalf("expected mathReadyMsg, got %T", msg)
	}
	if ready.out != card.Front {
		t.Errorf("placed output = %q, want the source floor %q", ready.out, card.Front)
	}

	updated, _ := m.Update(ready)
	m2 := updated.(model)
	if got := m2.fieldText(card, sideQuestion); got != card.Front {
		t.Errorf("fieldText after render = %q, want %q", got, card.Front)
	}
}

func TestRenderSideNilForPlainText(t *testing.T) {
	m := testModel()
	card := srs.NewCard(2, "plain question", "plain answer", time.Now())
	if cmd := m.renderSide(card, sideQuestion); cmd != nil {
		t.Error("expected nil command for a plain-text field")
	}
}

// openCollection is the app's only wiring between the store and the package
// global the rest of the code reads decks from; this exercises that wiring
// end to end rather than just the store package in isolation.
func TestOpenCollectionSeedsOnceAndLoadsDecks(t *testing.T) {
	orig := Decks
	t.Cleanup(func() { Decks = orig })
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	st, err := openCollection()
	if err != nil {
		t.Fatalf("openCollection: %v", err)
	}
	defer st.Close()

	want := sampleDecks(time.Now())
	if len(Decks) != len(want) {
		t.Fatalf("got %d decks, want %d", len(Decks), len(want))
	}

	st2, err := openCollection()
	if err != nil {
		t.Fatalf("second openCollection: %v", err)
	}
	defer st2.Close()
	if len(Decks) != len(want) {
		t.Fatalf("after a second run: got %d decks, want %d (must not re-seed)", len(Decks), len(want))
	}
}

// persistAnswer is the seam a grade keypress goes through; this proves an
// answer actually reaches the store, not just that the store itself works.
func TestPersistAnswerWritesThroughToTheStore(t *testing.T) {
	orig := Decks
	t.Cleanup(func() { Decks = orig })
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	st, err := openCollection()
	if err != nil {
		t.Fatalf("openCollection: %v", err)
	}
	defer st.Close()

	m := testModel()
	m.store = st

	card := Decks[0].Cards[0]
	now := time.Now()
	m.persistAnswer(card, srs.Good, now)

	decks, err := st.LoadDecks(context.Background())
	if err != nil {
		t.Fatalf("LoadDecks: %v", err)
	}
	want := srs.Apply(card, srs.Good, now)
	got := decks[0].Cards[0]
	if got.State != want.State || got.Interval != want.Interval || got.Reps != want.Reps {
		t.Errorf("persisted card = %+v, want %+v", got, want)
	}
}

// Before its render lands, a math field shows its source as the immediate floor.
func TestFieldTextFallsBackToSourceBeforeRender(t *testing.T) {
	m := testModel()
	card := srs.NewCard(3, "$ x^2 $", "$ 2 x $", time.Now())
	card.FrontDialect = content.Typst
	card.BackDialect = content.TeX

	if got := m.fieldText(card, sideQuestion); got != "$ x^2 $" {
		t.Errorf("front before render = %q, want source floor %q", got, "$ x^2 $")
	}
	if got := m.fieldText(card, sideAnswer); got != "$ 2 x $" {
		t.Errorf("back before render = %q, want source floor %q", got, "$ 2 x $")
	}
}

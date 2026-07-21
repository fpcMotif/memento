package main

import (
	"testing"
	"time"

	"memento/content"
	"memento/srs"
)

// A math field must dispatch a render command whose result, fed back through
// Update, becomes what the view resolves for that side.
func TestRenderSideDispatchesAndResolves(t *testing.T) {
	m := initialModel()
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
	m := initialModel()
	card := srs.NewCard(2, "plain question", "plain answer", time.Now())
	if cmd := m.renderSide(card, sideQuestion); cmd != nil {
		t.Error("expected nil command for a plain-text field")
	}
}

// Before its render lands, a math field shows its source as the immediate floor.
func TestFieldTextFallsBackToSourceBeforeRender(t *testing.T) {
	m := initialModel()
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

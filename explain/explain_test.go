package explain

import (
	"context"
	"strings"
	"testing"

	"memento/content"
)

// NotConfiguredExplainer must satisfy the seam at compile time.
var _ Explainer = NotConfiguredExplainer{}

// A math field must travel as its Typst/TeX source, never a description of
// its rendered image — the explanation has to be about the actual
// mathematics.
func TestBuildRequestSendsMathSourceNotAnImage(t *testing.T) {
	req := BuildRequest(
		`$ integral_(-oo)^(oo) e^(-x^2) dif x $`, content.Typst,
		`$ sqrt(pi) $`, content.Typst,
	)
	if req.Question != `$ integral_(-oo)^(oo) e^(-x^2) dif x $` {
		t.Errorf("Question = %q, want the raw Typst source unchanged", req.Question)
	}
	if req.QuestionDialect != content.Typst || req.AnswerDialect != content.Typst {
		t.Errorf("dialects = %v/%v, want both Typst", req.QuestionDialect, req.AnswerDialect)
	}
	prompt := req.Prompt()
	if !strings.Contains(prompt, `integral_(-oo)^(oo)`) {
		t.Errorf("prompt does not carry the math source verbatim: %q", prompt)
	}
	if strings.Contains(prompt, "png") || strings.Contains(prompt, "image") {
		t.Errorf("prompt must never describe a rendered image, got %q", prompt)
	}
}

// Whitespace is meaning in code; a reformatted snippet is a different
// question from the one on screen.
func TestBuildRequestPreservesCodeWhitespace(t *testing.T) {
	code := "func add(a, b int) int {\n\treturn a + b\n}"
	req := BuildRequest("implement add", content.Text, code, content.Text)
	if req.Answer != code {
		t.Errorf("Answer = %q, want whitespace preserved exactly", req.Answer)
	}
	if !strings.Contains(req.Prompt(), code) {
		t.Error("prompt must carry the code block byte-for-byte, including its indentation")
	}
}

// Non-Latin script must reach the provider unaltered — no transliteration,
// no normalization the reviewer didn't ask for.
func TestBuildRequestPreservesNonLatinScript(t *testing.T) {
	req := BuildRequest("小さい (chiisai)", content.Text, "small", content.Text)
	if req.Question != "小さい (chiisai)" {
		t.Errorf("Question = %q, want the original script unaltered", req.Question)
	}
	if !strings.Contains(req.Prompt(), "小さい") {
		t.Error("prompt must carry the original script verbatim")
	}
}

// Request has no field for scheduling state or review history, so there is
// no way for a caller to smuggle it in — the privacy guarantee is structural,
// not a convention to remember at each call site.
func TestRequestCarriesNothingButTheTwoFields(t *testing.T) {
	req := BuildRequest("q", content.Text, "a", content.Text)
	prompt := req.Prompt()
	for _, leak := range []string{"ease", "interval", "lapses", "reps", "due", "state", "grade", "history"} {
		if strings.Contains(strings.ToLower(prompt), leak) {
			t.Errorf("prompt unexpectedly mentions %q; review history/scheduling must never be included: %q", leak, prompt)
		}
	}
}

func TestNotConfiguredExplainerAlwaysFailsClearly(t *testing.T) {
	_, err := NotConfiguredExplainer{}.Explain(context.Background(), Request{})
	if err != ErrNotConfigured {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}

package render

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A hung compiler must be killed rather than stalling the review loop, so the
// timeout is enforced by the runner itself, not left to the caller.
func TestExecRunnerKillsAHangingCommand(t *testing.T) {
	start := time.Now()
	_, err := ExecRunner{Timeout: 80 * time.Millisecond}.Run(
		context.Background(), "sleep", []string{"10"}, nil)

	if err == nil {
		t.Fatal("expected a timeout error from a command that outlives its deadline")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("runner waited %v; the deadline was not enforced", elapsed)
	}
}

func TestExecRunnerPipesStdinAndReturnsStdout(t *testing.T) {
	out, err := ExecRunner{}.Run(context.Background(), "cat", nil, []byte("formula"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "formula" {
		t.Errorf("stdout = %q, want %q", out, "formula")
	}
}

// A compiler diagnostic is surfaced, trimmed to the one line a card can show.
func TestExecRunnerSurfacesFirstStderrLine(t *testing.T) {
	_, err := ExecRunner{}.Run(context.Background(), "sh",
		[]string{"-c", "echo 'first problem' >&2; echo ignored >&2; exit 1"}, nil)
	if err == nil {
		t.Fatal("expected an error from a failing command")
	}
	if !strings.Contains(err.Error(), "first problem") {
		t.Errorf("error should carry the diagnostic, got %v", err)
	}
	if strings.Contains(err.Error(), "ignored") {
		t.Errorf("error should be trimmed to one line, got %v", err)
	}
}

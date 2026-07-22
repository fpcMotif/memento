package explain

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A hung assistant must be killed rather than stalling review forever, and
// the caller must be able to tell "it timed out" apart from "it failed".
func TestExecRunnerKillsAHangingCommandWithADeadlineError(t *testing.T) {
	start := time.Now()
	_, err := ExecRunner{Timeout: 80 * time.Millisecond}.Run(
		context.Background(), "sleep", []string{"10"}, nil)

	if err == nil {
		t.Fatal("expected a timeout error from a command that outlives its deadline")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want it to wrap context.DeadlineExceeded so callers can show a readable timeout message", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("runner waited %v; the deadline was not enforced", elapsed)
	}
}

// A reviewer giving up on a slow request must be told apart from a deadline,
// but must still resolve to a clear error rather than hanging.
func TestExecRunnerReportsExplicitCancelDistinctly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ExecRunner{}.Run(ctx, "sleep", []string{"10"}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want it to wrap context.Canceled", err)
	}
}

func TestExecRunnerPipesPromptOnStdinAndReturnsMarkdownOnStdout(t *testing.T) {
	out, err := ExecRunner{}.Run(context.Background(), "cat", nil, []byte("# explain this"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "# explain this" {
		t.Errorf("stdout = %q, want %q", out, "# explain this")
	}
}

// A provider diagnostic is surfaced, trimmed to the one line the panel's
// error state has room to show.
func TestExecRunnerSurfacesFirstStderrLine(t *testing.T) {
	_, err := ExecRunner{}.Run(context.Background(), "sh",
		[]string{"-c", "echo 'assistant unavailable' >&2; echo ignored >&2; exit 1"}, nil)
	if err == nil {
		t.Fatal("expected an error from a failing command")
	}
	if !strings.Contains(err.Error(), "assistant unavailable") {
		t.Errorf("error should carry the diagnostic, got %v", err)
	}
	if strings.Contains(err.Error(), "ignored") {
		t.Errorf("error should be trimmed to one line, got %v", err)
	}
}

// fakeRunner keeps CommandExplainer tests hermetic: no network, no API key,
// no real assistant binary required.
type fakeRunner struct {
	gotName  string
	gotArgs  []string
	gotStdin []byte

	out []byte
	err error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	f.gotName, f.gotArgs, f.gotStdin = name, args, stdin
	return f.out, f.err
}

func TestCommandExplainerSendsThePromptAndReturnsMarkdown(t *testing.T) {
	runner := &fakeRunner{out: []byte("  ## it works\n\nbecause reasons\n  ")}
	e := CommandExplainer{Bin: "assistant", Args: []string{"-p"}, Runner: runner}

	req := Request{Question: "why", Answer: "because"}
	resp, err := e.Explain(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if runner.gotName != "assistant" || len(runner.gotArgs) != 1 || runner.gotArgs[0] != "-p" {
		t.Errorf("runner invoked with name=%q args=%v, want assistant -p", runner.gotName, runner.gotArgs)
	}
	if string(runner.gotStdin) != req.Prompt() {
		t.Errorf("stdin = %q, want the exact assembled prompt %q", runner.gotStdin, req.Prompt())
	}
	if resp.Markdown != "## it works\n\nbecause reasons" {
		t.Errorf("Markdown = %q, want trimmed stdout", resp.Markdown)
	}
}

func TestCommandExplainerPropagatesProviderError(t *testing.T) {
	wantErr := errors.New("boom")
	e := CommandExplainer{Runner: &fakeRunner{err: wantErr}}
	_, err := e.Explain(context.Background(), Request{})
	if !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want it to wrap %v", err, wantErr)
	}
}

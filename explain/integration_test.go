package explain

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"memento/content"
)

// Everything else in this package is hermetic (a fake CommandRunner). This is
// the one test that proves the contract against a real assistant CLI, exactly
// like the typst integration test proves the render pipeline against the real
// compiler. It skips cleanly unless MEMENTO_EXPLAIN_CMD names a real,
// reachable binary — there is no assistant every dev machine has installed.
func TestCommandExplainerAgainstConfiguredAssistant(t *testing.T) {
	fields := strings.Fields(os.Getenv(CmdEnv))
	if len(fields) == 0 {
		t.Skipf("%s not set; skipping real-assistant integration test", CmdEnv)
	}
	bin, err := exec.LookPath(fields[0])
	if err != nil {
		t.Skipf("%s configured but %q not on PATH", CmdEnv, fields[0])
	}

	e := CommandExplainer{Bin: bin, Args: fields[1:], Runner: ExecRunner{}}
	resp, err := e.Explain(context.Background(), BuildRequest(
		"What is 2 + 2?", content.Text, "4", content.Text,
	))
	if err != nil {
		t.Fatalf("real assistant call failed: %v", err)
	}
	if strings.TrimSpace(resp.Markdown) == "" {
		t.Error("expected a non-empty explanation from the configured assistant")
	}
}

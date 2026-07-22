package explain

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// defaultTimeout bounds a single explain request. An assistant call is a
// network round trip, not a local compile, so the budget is generous next to
// the math compiler's — but it still must end deterministically rather than
// hanging the review loop forever.
const defaultTimeout = 20 * time.Second

// CommandRunner is the injectable subprocess seam, the same shape as
// render.CommandRunner: a fake runner keeps provider tests hermetic and
// network-free, and a future notebook-grounded provider (issue #21) rides
// the same interface.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin []byte) (stdout []byte, err error)
}

// ExecRunner runs the assistant CLI as a child process: the prompt travels on
// stdin, the answer arrives as markdown on stdout. This is the same
// "subprocess, not FFI" boundary the math compiler uses, and for the same
// reasons — fault isolation, a trivial deadline, no client library linked
// into memento itself.
type ExecRunner struct {
	Timeout time.Duration
}

func (r ExecRunner) Run(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		// A deadline or an explicit cancel (the reviewer giving up) is
		// reported as that, not as an opaque "signal: killed" — the caller
		// needs to tell "took too long" apart from "the tool failed".
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%s: %w", name, ctxErr)
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s: %s: %w", name, firstLine(msg), err)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

// firstLine keeps a provider diagnostic to one line, which is all the
// explanation panel's error state has room to show.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// CommandExplainer drives a general-purpose assistant CLI as a subprocess:
// Request.Prompt() travels on stdin, and the trimmed stdout is treated as
// markdown ready for terminal rendering.
type CommandExplainer struct {
	Bin    string
	Args   []string
	Runner CommandRunner
}

func (e CommandExplainer) Explain(ctx context.Context, req Request) (Response, error) {
	out, err := e.Runner.Run(ctx, e.Bin, e.Args, []byte(req.Prompt()))
	if err != nil {
		return Response{}, fmt.Errorf("explain: %w", err)
	}
	return Response{Markdown: strings.TrimSpace(string(out))}, nil
}

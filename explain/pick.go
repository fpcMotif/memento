package explain

import "strings"

// CmdEnv names the environment variable that configures the assistant CLI:
// the binary followed by its arguments, e.g. "claude -p". Detection is
// explicit rather than guessed at — memento has no way to know which
// installed CLI, if any, a reviewer wants card content sent through, and a
// wrong guess would send it somewhere they never chose.
const CmdEnv = "MEMENTO_EXPLAIN_CMD"

// Pick resolves the configured assistant from the environment. An unset or
// blank variable, or a binary that lookPath cannot find, both mean "no
// assistant configured" — the always-available, always-clear floor — rather
// than a startup error.
func Pick(env func(string) string, lookPath func(string) (string, error)) Explainer {
	fields := strings.Fields(env(CmdEnv))
	if len(fields) == 0 {
		return NotConfiguredExplainer{}
	}
	bin, err := lookPath(fields[0])
	if err != nil {
		return NotConfiguredExplainer{}
	}
	return CommandExplainer{Bin: bin, Args: fields[1:], Runner: ExecRunner{}}
}

package explain

import "testing"

func fakeEnv(vals map[string]string) func(string) string {
	return func(k string) string { return vals[k] }
}

// An unset variable must mean "no assistant configured", not a startup
// error — memento cannot guess which CLI, if any, a reviewer wants to send
// card content through.
func TestPickIsNotConfiguredWhenEnvIsUnset(t *testing.T) {
	env := fakeEnv(nil)
	lookPath := func(string) (string, error) { return "", errNotFound }
	if _, ok := Pick(env, lookPath).(NotConfiguredExplainer); !ok {
		t.Error("expected NotConfiguredExplainer when MEMENTO_EXPLAIN_CMD is unset")
	}
}

// A configured binary that is not actually on PATH is the same "not
// configured" state, not a crash the first time a card is explained.
func TestPickIsNotConfiguredWhenBinaryIsMissing(t *testing.T) {
	env := fakeEnv(map[string]string{CmdEnv: "ghost-assistant --flag"})
	lookPath := func(string) (string, error) { return "", errNotFound }
	if _, ok := Pick(env, lookPath).(NotConfiguredExplainer); !ok {
		t.Error("expected NotConfiguredExplainer when the configured binary is not on PATH")
	}
}

func TestPickWiresACommandExplainerWhenConfiguredAndPresent(t *testing.T) {
	env := fakeEnv(map[string]string{CmdEnv: "claude -p --explain"})
	lookPath := func(name string) (string, error) {
		if name != "claude" {
			t.Fatalf("lookPath called with %q, want the configured binary name", name)
		}
		return "/usr/local/bin/claude", nil
	}
	e, ok := Pick(env, lookPath).(CommandExplainer)
	if !ok {
		t.Fatalf("expected CommandExplainer, got %T", Pick(env, lookPath))
	}
	if e.Bin != "/usr/local/bin/claude" {
		t.Errorf("Bin = %q, want the resolved path", e.Bin)
	}
	if len(e.Args) != 2 || e.Args[0] != "-p" || e.Args[1] != "--explain" {
		t.Errorf("Args = %v, want [-p --explain]", e.Args)
	}
}

type notFoundErr struct{}

func (notFoundErr) Error() string { return "not found" }

var errNotFound = notFoundErr{}

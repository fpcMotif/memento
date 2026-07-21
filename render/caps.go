package render

import "strings"

// GraphicsOverrideEnv forces a graphics tier, bypassing detection. It exists
// for testing and for terminals we misdetect. Values: "none", "kitty".
const GraphicsOverrideEnv = "MEMENTO_GRAPHICS"

// DetectCapabilities inspects the environment for a supported terminal
// graphics protocol. env is injected (rather than reading os.Getenv directly)
// so detection stays a pure, table-testable function.
//
// Only the Kitty protocol is wired up here; iTerm2, Sixel and the Unicode
// downscale arrive in the transport-fallbacks ticket. Anything undetected
// keeps the source-text floor, which is always correct.
func DetectCapabilities(env func(string) string) Capabilities {
	switch strings.ToLower(env(GraphicsOverrideEnv)) {
	case "none":
		return Capabilities{Graphics: GraphicsNone}
	case "kitty":
		return Capabilities{Graphics: GraphicsKitty}
	}

	term := strings.ToLower(env("TERM"))
	prog := strings.ToLower(env("TERM_PROGRAM"))
	if env("KITTY_WINDOW_ID") != "" ||
		env("GHOSTTY_RESOURCES_DIR") != "" ||
		prog == "ghostty" ||
		strings.Contains(term, "kitty") ||
		strings.Contains(term, "ghostty") {
		return Capabilities{Graphics: GraphicsKitty}
	}
	return Capabilities{Graphics: GraphicsNone}
}

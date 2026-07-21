package render

import "testing"

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDetectCapabilities(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want GraphicsProtocol
	}{
		{"bare xterm", map[string]string{"TERM": "xterm-256color"}, GraphicsNone},
		{"empty env", map[string]string{}, GraphicsNone},
		{"kitty by TERM", map[string]string{"TERM": "xterm-kitty"}, GraphicsKitty},
		{"kitty by window id", map[string]string{"KITTY_WINDOW_ID": "1"}, GraphicsKitty},
		{"ghostty by TERM", map[string]string{"TERM": "xterm-ghostty"}, GraphicsKitty},
		{"ghostty by TERM_PROGRAM", map[string]string{"TERM_PROGRAM": "ghostty"}, GraphicsKitty},
		{"ghostty by resources dir", map[string]string{"GHOSTTY_RESOURCES_DIR": "/x"}, GraphicsKitty},
		{"override off beats detection", map[string]string{"TERM": "xterm-kitty", GraphicsOverrideEnv: "none"}, GraphicsNone},
		{"override on beats detection", map[string]string{"TERM": "dumb", GraphicsOverrideEnv: "kitty"}, GraphicsKitty},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DetectCapabilities(envFrom(c.env)).Graphics; got != c.want {
				t.Errorf("Graphics = %v, want %v", got, c.want)
			}
		})
	}
}

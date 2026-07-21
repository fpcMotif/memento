package render

import (
	"bytes"
	"context"
	"image/png"
	"os/exec"
	"strings"
	"testing"

	"memento/content"
)

// Everything else in this package is hermetic (fake CommandRunner). This test
// is the one that proves the contract against the actual compiler: that the
// flags are right, that the page really is transparent, and that what comes
// back is a placeable image. It skips cleanly where typst is not installed.
func TestTypstRenderAgainstRealBinary(t *testing.T) {
	bin, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst not installed; skipping real-compiler integration test")
	}

	art, err := TypstRenderer{Bin: bin, Runner: ExecRunner{}}.Render(context.Background(), Request{
		Dialect: content.Typst,
		Source:  `$ integral_(-oo)^(oo) e^(-x^2) dif x = sqrt(pi) $`,
		Theme:   Theme{Ink: "#EDEAF5", Dark: true},
		Cell:    CellMetrics{WidthPx: 8, HeightPx: 17},
		Format:  FormatPNG,
	})
	if err != nil {
		t.Fatalf("real typst compile failed: %v", err)
	}

	if art.Format != FormatPNG {
		t.Errorf("Format = %v, want FormatPNG", art.Format)
	}
	if art.WidthPx < 50 || art.HeightPx < 10 {
		t.Errorf("suspiciously small render: %dx%d px", art.WidthPx, art.HeightPx)
	}
	if art.Cols < 1 || art.Rows < 1 {
		t.Errorf("cell box = %dx%d, want at least 1x1", art.Cols, art.Rows)
	}
	if art.Source == "" {
		t.Error("Source alt text must survive a real render")
	}

	// Transparency has to be asserted on an actual pixel, not on the colour
	// model: typst emits NRGBA either way, so a colour-model check would still
	// pass with `fill: none` removed. The corner is always page, never glyph,
	// so its alpha is 0 for a transparent page and opaque for a white one.
	img, err := png.Decode(bytes.NewReader(art.Data))
	if err != nil {
		t.Fatalf("output is not a decodable PNG: %v", err)
	}
	if _, _, _, alpha := img.At(0, 0).RGBA(); alpha != 0 {
		t.Errorf("page is not transparent: corner alpha = %d, want 0 — is `fill: none` still in the template?", alpha)
	}

	// And it must survive framing for the terminal.
	placed := Place(art, Capabilities{Graphics: GraphicsKitty})
	if !strings.HasPrefix(placed, "\x1b_G") {
		t.Errorf("placed output is not a Kitty APC sequence: %.20q", placed)
	}
}

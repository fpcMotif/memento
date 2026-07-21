package render

import (
	"context"
	"strings"
	"testing"

	"memento/content"
)

// SourceRenderer must satisfy the Renderer seam at compile time.
var _ Renderer = SourceRenderer{}

func TestSourceRendererPreservesSourceForEveryDialect(t *testing.T) {
	for _, d := range []content.Dialect{content.Text, content.Typst, content.TeX} {
		req := Request{Dialect: d, Source: "the source", Format: FormatText}
		art, err := SourceRenderer{}.Render(context.Background(), req)
		if err != nil {
			t.Fatalf("dialect %s: unexpected error: %v", d, err)
		}
		if art.Source != "the source" {
			t.Errorf("dialect %s: Source = %q, want %q", d, art.Source, "the source")
		}
		if string(art.Data) != "the source" {
			t.Errorf("dialect %s: Data = %q, want %q", d, art.Data, "the source")
		}
		if art.Format != FormatText {
			t.Errorf("dialect %s: Format = %v, want FormatText", d, art.Format)
		}
	}
}

// The imported-source invariant: the renderer must never mutate the source,
// even for math dialects with delimiters, unicode, and newlines.
func TestSourceRendererIsByteForByte(t *testing.T) {
	src := "\\(\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}\\)\nπ ≈ 3.14159"
	art, err := SourceRenderer{}.Render(context.Background(), Request{
		Dialect: content.TeX,
		Source:  src,
		Format:  FormatText,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(art.Data) != src || art.Source != src {
		t.Errorf("source not preserved byte-for-byte:\n got Data=%q Source=%q\nwant %q", art.Data, art.Source, src)
	}
}

func TestPlaceTextArtifactReturnsItsText(t *testing.T) {
	art := Artifact{Format: FormatText, Data: []byte("√π"), Source: "√π"}
	if got := Place(art, Capabilities{Graphics: GraphicsNone}); got != "√π" {
		t.Errorf("Place(text) = %q, want %q", got, "√π")
	}
}

// A TUI repaints its whole frame constantly. Each repaint must address the same
// image and clear the previous placement, or copies of the formula pile up on
// screen — which is exactly what happened before Unicode placeholders.
func TestPlaceIsIdempotentAcrossRepaints(t *testing.T) {
	art := Artifact{Format: FormatPNG, Data: []byte("pngbytes"), Cols: 8, Rows: 2, Source: "$ x $"}
	caps := Capabilities{Graphics: GraphicsKitty}

	first, second := Place(art, caps), Place(art, caps)
	if first != second {
		t.Error("two repaints of the same artifact produced different output; placements would accumulate")
	}
	if !strings.HasPrefix(first, "\x1b_Ga=d,d=i,") {
		t.Errorf("each paint must first drop this image's stale placements, got %.24q", first)
	}
}

// With no graphics transport available, a raster artifact must degrade to its
// alt text (the original source) rather than dumping raw bytes.
func TestPlaceRasterWithoutTransportDegradesToSource(t *testing.T) {
	art := Artifact{Format: FormatPNG, Data: []byte{0x89, 'P', 'N', 'G'}, Source: "e^{-x^2}"}
	if got := Place(art, Capabilities{Graphics: GraphicsNone}); got != "e^{-x^2}" {
		t.Errorf("Place(raster, no graphics) = %q, want source %q", got, "e^{-x^2}")
	}
}

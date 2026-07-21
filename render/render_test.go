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

// Lip Gloss measures an escape sequence as zero-width, so a placed image has to
// carry its own geometry or the layout engine will treat it as an empty line
// and let the picture escape its border.
func TestPlaceKittyCarriesMeasurableGeometry(t *testing.T) {
	art := Artifact{Format: FormatPNG, Data: []byte("pngbytes"), Cols: 6, Rows: 3, Source: "$ x $"}

	got := Place(art, Capabilities{Graphics: GraphicsKitty})
	if !strings.HasPrefix(got, "\x1b_G") {
		t.Fatalf("expected a Kitty APC sequence, got %.12q", got)
	}

	end := strings.LastIndex(got, "\x1b\\")
	if end < 0 {
		t.Fatal("APC sequence is unterminated")
	}
	lines := strings.Split(got[end+2:], "\n")[1:] // leading "" before the first newline
	if len(lines) != art.Rows {
		t.Fatalf("reserved %d lines, want Rows=%d", len(lines), art.Rows)
	}
	for i, l := range lines {
		if len(l) != art.Cols {
			t.Errorf("line %d is %d cells wide, want Cols=%d", i, len(l), art.Cols)
		}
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

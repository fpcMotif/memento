package render

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"memento/content"
)

type fakeRunner struct {
	name  string
	args  []string
	stdin string
	out   []byte
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	f.name, f.args, f.stdin = name, args, string(stdin)
	return f.out, f.err
}

func tinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatalf("encoding fixture png: %v", err)
	}
	return b.Bytes()
}

func TestTypstDocumentCropsAndStaysTransparent(t *testing.T) {
	doc := TypstDocument(Request{
		Dialect: content.Typst,
		Source:  "$ sqrt(pi) $",
		Theme:   Theme{Ink: "#EDEAF5", Dark: true},
	})

	// fill: none is the whole transparency story — Typst's default page fill
	// resolves to opaque white for PNG, which would be a white box on a dark terminal.
	for _, want := range []string{"width: auto", "height: auto", "margin: 0pt", "fill: none", `fill: rgb("#EDEAF5")`} {
		if !strings.Contains(doc, want) {
			t.Errorf("document missing %q:\n%s", want, doc)
		}
	}
	if !strings.Contains(doc, "$ sqrt(pi) $") {
		t.Errorf("source must appear verbatim:\n%s", doc)
	}
}

// Theme ink is interpolated into Typst source, so anything that isn't a plain
// hex colour must be dropped rather than injected as markup.
func TestTypstDocumentRejectsNonHexInk(t *testing.T) {
	doc := TypstDocument(Request{
		Source: "$ x $",
		Theme:  Theme{Ink: `") ; #set page(fill: red) //`},
	})
	if strings.Contains(doc, "set page(fill: red)") {
		t.Errorf("non-hex ink must not be interpolated:\n%s", doc)
	}
}

func TestTypstRenderBuildsArtifact(t *testing.T) {
	fr := &fakeRunner{out: tinyPNG(t, 226, 70)}
	r := TypstRenderer{Bin: "typst", Runner: fr}

	art, err := r.Render(context.Background(), Request{
		Dialect: content.Typst,
		Source:  "$ integral e^(-x^2) dif x $",
		Theme:   Theme{Ink: "#EDEAF5"},
		Cell:    CellMetrics{WidthPx: 8, HeightPx: 17},
		Format:  FormatPNG,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joined := strings.Join(fr.args, " ")
	for _, want := range []string{"compile", "--format png", "--ppi"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q, got %v", want, fr.args)
		}
	}
	if fr.args[len(fr.args)-2] != "-" || fr.args[len(fr.args)-1] != "-" {
		t.Errorf("must read stdin and write stdout, got %v", fr.args)
	}
	if !strings.Contains(fr.stdin, "$ integral e^(-x^2) dif x $") {
		t.Errorf("source not piped to the compiler: %q", fr.stdin)
	}

	if art.Format != FormatPNG {
		t.Errorf("Format = %v, want FormatPNG", art.Format)
	}
	if art.WidthPx != 226 || art.HeightPx != 70 {
		t.Errorf("size = %dx%d, want 226x70", art.WidthPx, art.HeightPx)
	}
	// 226/8 -> 29 cols, 70/17 -> 5 rows (rounded up so nothing clips)
	if art.Cols != 29 || art.Rows != 5 {
		t.Errorf("cells = %dx%d, want 29x5", art.Cols, art.Rows)
	}
	if art.Source != "$ integral e^(-x^2) dif x $" {
		t.Errorf("Source must be preserved, got %q", art.Source)
	}
}

func TestTypstRenderFailureKeepsSourceForFallback(t *testing.T) {
	fr := &fakeRunner{err: errors.New("typst: unexpected end of block")}
	r := TypstRenderer{Bin: "typst", Runner: fr}

	art, err := r.Render(context.Background(), Request{Dialect: content.Typst, Source: "$ broken"})
	if err == nil {
		t.Fatal("expected an error from a failing compile")
	}
	if art.Source != "$ broken" {
		t.Errorf("failed render must still carry the source for fallback, got %q", art.Source)
	}
}

// Cards may be authored with or without their own math delimiters; neither
// form may be mangled, and a delimited source must not be double-wrapped into
// literal dollar signs.
func TestDisplayMathWrapsOnlyBareFormulas(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"already delimited", "$ sqrt(pi) $", "$ sqrt(pi) $"},
		{"delimited, untrimmed", "  $ x^2 $  ", "  $ x^2 $  "},
		{"bare formula", "x^2 + 1", "$ x^2 + 1 $"},
		{"lone dollar is not a delimiter", "$", "$ $ $"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := displayMath(c.in); got != c.want {
				t.Errorf("displayMath(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestPickPPIScalesWithCellHeight(t *testing.T) {
	small := pickPPI(CellMetrics{WidthPx: 8, HeightPx: 17}, typstTextSizePt)
	hidpi := pickPPI(CellMetrics{WidthPx: 16, HeightPx: 34}, typstTextSizePt)
	if hidpi <= small {
		t.Errorf("a HiDPI cell must raise ppi: small=%v hidpi=%v", small, hidpi)
	}
	if got := pickPPI(CellMetrics{}, typstTextSizePt); got <= 0 {
		t.Errorf("unknown cell metrics must still yield a usable ppi, got %v", got)
	}
}

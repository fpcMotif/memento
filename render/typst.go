package render

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"regexp"
	"strconv"
	"strings"

	"memento/content"
)

// typstTextSizePt is the point size the snippet is typeset at. On-screen size
// comes from ppi (derived from cell metrics), not from this number.
const typstTextSizePt = 14.0

// defaultCell stands in when the terminal reports no pixel geometry.
var defaultCell = CellMetrics{WidthPx: 8, HeightPx: 17}

// hexColor matches the only shape of theme ink we will interpolate into Typst
// source. Anything else is dropped rather than injected as markup. The lengths
// are exactly those Typst's rgb() accepts — admitting 5 or 7 digits would turn
// a theme typo into a failed compile instead of a silently ignored token.
var hexColor = regexp.MustCompile(`^#([0-9A-Fa-f]{3,4}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$`)

// TypstRenderer compiles Typst math to a transparent PNG by shelling out to the
// typst binary. The subprocess boundary is deliberate: no cgo, no Rust
// toolchain, and a compiler crash kills a child process rather than memento.
type TypstRenderer struct {
	Bin    string
	Runner CommandRunner
}

// TypstDocument wraps a math snippet so the page crops tight to the formula and
// stays transparent.
//
// The transparency is the subtle part: Typst's default page fill (`auto`)
// resolves to `none` for PDF but to opaque *white* for PNG, so omitting
// `fill: none` silently produces a white box that looks broken on a dark
// terminal. The source is emitted verbatim — it already carries its own math
// delimiters, and preserving it byte-for-byte is a load-bearing invariant.
func TypstDocument(req Request) string {
	var b strings.Builder
	b.WriteString("#set page(width: auto, height: auto, margin: 0pt, fill: none)\n")
	b.WriteString("#set text(size: ")
	b.WriteString(strconv.FormatFloat(typstTextSizePt, 'f', -1, 64))
	b.WriteString("pt")
	if ink := req.Theme.Ink; hexColor.MatchString(ink) {
		fmt.Fprintf(&b, ", fill: rgb(%q)", ink)
	}
	b.WriteString(")\n")
	b.WriteString(displayMath(req.Source))
	b.WriteString("\n")
	return b.String()
}

// displayMath puts a snippet into display-math form. A source that already
// carries its own `$ … $` is emitted untouched — double-wrapping would typeset
// literal dollar signs — while a bare formula is wrapped, so card authors can
// write either. Either way the author's characters survive verbatim.
func displayMath(src string) string {
	t := strings.TrimSpace(src)
	if len(t) > 1 && strings.HasPrefix(t, "$") && strings.HasSuffix(t, "$") {
		return src
	}
	return "$ " + src + " $"
}

// pickPPI maps terminal cell height to an export resolution, so a rendered
// formula sits at the same visual size as the text around it. The 0.82 factor
// aligns the em box with the visible glyph rather than full line leading.
// Because cell pixels are physical, HiDPI displays raise ppi automatically.
func pickPPI(cell CellMetrics, textSizePt float64) float64 {
	if cell.HeightPx <= 0 {
		cell = defaultCell
	}
	return 0.82 * float64(cell.HeightPx) * 72.0 / textSizePt
}

// cellsFor converts pixel dimensions into the cell box the image occupies,
// rounding up so a formula is never clipped by a partial cell.
func cellsFor(widthPx, heightPx int, cell CellMetrics) (cols, rows int) {
	if cell.WidthPx <= 0 || cell.HeightPx <= 0 {
		cell = defaultCell
	}
	cols = (widthPx + cell.WidthPx - 1) / cell.WidthPx
	rows = (heightPx + cell.HeightPx - 1) / cell.HeightPx
	return cols, rows
}

func typstArgs(cell CellMetrics) []string {
	ppi := strconv.FormatFloat(pickPPI(cell, typstTextSizePt), 'f', 0, 64)
	// --font-path is deliberately absent: pinning a bundled math font matters
	// for cache-key stability across machines, and belongs with the artifact
	// cache rather than here.
	return []string{"compile", "--format", "png", "--ppi", ppi, "-", "-"}
}

// Render compiles the request's Typst source into a transparent PNG artifact.
// On any failure the returned Artifact still carries the source, so the caller
// can fall back to text rather than showing a blank card.
//
// This renderer always emits PNG — the terminal hot path. Request.Format is
// carried for the artifact cache key and for SVG export, neither of which is
// wired up yet; it is not a request this renderer can vary on today.
func (r TypstRenderer) Render(ctx context.Context, req Request) (Artifact, error) {
	if req.Dialect != content.Typst {
		return Artifact{Source: req.Source}, fmt.Errorf("typst renderer got dialect %s", req.Dialect)
	}

	out, err := r.Runner.Run(ctx, r.Bin, typstArgs(req.Cell), []byte(TypstDocument(req)))
	if err != nil {
		return Artifact{Source: req.Source}, fmt.Errorf("compiling typst: %w", err)
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		return Artifact{Source: req.Source}, fmt.Errorf("decoding typst png: %w", err)
	}

	cols, rows := cellsFor(cfg.Width, cfg.Height, req.Cell)
	return Artifact{
		Format:   FormatPNG,
		Data:     out,
		WidthPx:  cfg.Width,
		HeightPx: cfg.Height,
		Cols:     cols,
		Rows:     rows,
		Source:   req.Source,
	}, nil
}

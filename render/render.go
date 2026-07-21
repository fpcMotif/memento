// Package render turns card field content (text, Typst, or TeX) into a
// terminal-placeable artifact.
//
// It is the single seam between card content and the terminal: everything
// below it — compiler subprocesses, artifact caches, terminal graphics
// protocols — is an implementation detail hidden behind the Renderer
// interface. The scheduler (srs) and store never import this package; the
// render pipeline is an adapter that can be replaced without them noticing.
//
// Ticket T1 ships only the always-available Tier-5 floor (SourceRenderer),
// which renders any field as its own source text. The Typst and MathJax
// renderers, the artifact cache, and the Kitty/iTerm2/Sixel transports drop
// in behind these same types in later tickets without changing callers.
package render

import (
	"context"

	"memento/content"
)

// Format is the shape of an Artifact's payload.
type Format int

const (
	// FormatText is the Tier-5 floor: the payload is the source itself.
	FormatText Format = iota
	// FormatPNG is a raster image, the terminal hot path (T2+).
	FormatPNG
	// FormatSVG is a vector image, for export and high-DPI (T2+).
	FormatSVG
)

// GraphicsProtocol is a terminal's best available image transport.
type GraphicsProtocol int

const (
	// GraphicsNone means no image protocol — fields degrade to source text.
	GraphicsNone GraphicsProtocol = iota
	GraphicsKitty
	GraphicsITerm2
	GraphicsSixel
)

// Capabilities describes what the host terminal can display. T1 detects
// nothing (Graphics == GraphicsNone); T2+ fills it in from terminal probes.
type Capabilities struct {
	Graphics GraphicsProtocol
}

// Theme is the terminal-aware ink the renderer bakes into glyphs. Ink is a
// hex color ("#DCD7BA"); an empty Ink means "use the terminal default".
type Theme struct {
	Ink  string
	Dark bool
}

// CellMetrics is one terminal cell in pixels (HiDPI-aware). Zero values mean
// "unknown"; the source-only renderer ignores them.
type CellMetrics struct {
	WidthPx, HeightPx int
}

// Request holds everything that determines the output — and therefore
// everything that will feed the artifact cache key in a later ticket.
type Request struct {
	Dialect content.Dialect
	Source  string // exact author source; preserved verbatim
	Theme   Theme
	Cell    CellMetrics
	WidthPx int // available columns × cell width — the line-break budget
	Format  Format
}

// Artifact is protocol-agnostic; the transport layer frames it for a terminal.
//
// Data is READ-ONLY once returned. A cached artifact hands the same backing
// array to every caller, so mutating it would corrupt the bytes every later
// reader sees and leave the on-disk copy disagreeing with memory.
type Artifact struct {
	Format   Format
	Data     []byte // PNG bytes, SVG text, or (Tier-5) the source itself
	WidthPx  int
	HeightPx int
	Cols     int    // terminal cells the image occupies horizontally
	Rows     int    // terminal cells the image occupies vertically
	Source   string // pass-through alt text — always the original source
}

// Renderer compiles a Request into an Artifact. Implementations may shell out
// to a subprocess, so they are always called off the Bubble Tea update
// goroutine (via the app's async render command).
type Renderer interface {
	Render(ctx context.Context, req Request) (Artifact, error)
}

// CommandRunner is the injectable seam for a compiler subprocess (typst,
// memento-mathjax). Fixing it now lets those renderers arrive in T2+ with a
// fake runner in tests and no change to callers. T1 has no implementation —
// the source floor needs no subprocess.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin []byte) (stdout []byte, err error)
}

// SourceRenderer is the always-available Tier-5 floor: it renders any field as
// its own source text. It never fails and never launches a subprocess, so it
// is both memento's fallback and the whole of the T1 pipeline.
type SourceRenderer struct{}

// Render returns the source verbatim as a text artifact.
func (SourceRenderer) Render(_ context.Context, req Request) (Artifact, error) {
	return Artifact{
		Format: FormatText,
		Data:   []byte(req.Source),
		Source: req.Source,
	}, nil
}

// Place frames an Artifact for the given terminal capabilities, returning the
// string to composite into a Lip Gloss view.
//
// A raster artifact needs a graphics transport; where none is available it
// degrades to the source alt text, which is always correct. iTerm2, Sixel and
// the Unicode downscale land in the transport-fallbacks ticket.
func Place(a Artifact, caps Capabilities) string {
	// A text artifact is already its own display form.
	if a.Format == FormatText {
		return string(a.Data)
	}

	if a.Format == FormatPNG && caps.Graphics == GraphicsKitty {
		// The placeholder cells are themselves the geometry: they are real
		// characters, so the layout engine measures and positions them like any
		// other text, and the terminal paints the image into wherever they land.
		return EncodeKitty(a.Data, ArtifactID(a), a.Cols, a.Rows)
	}

	return a.Source
}

// Router dispatches a request to the renderer for its dialect, falling back to
// the source floor for dialects whose compiler is not wired up yet. This is how
// a TeX card degrades to readable text instead of erroring while the Typst path
// is the only one implemented.
type Router struct {
	Typst    Renderer
	Fallback Renderer
}

func (r Router) Render(ctx context.Context, req Request) (Artifact, error) {
	if req.Dialect == content.Typst && r.Typst != nil {
		return r.Typst.Render(ctx, req)
	}
	if r.Fallback != nil {
		return r.Fallback.Render(ctx, req)
	}
	return SourceRenderer{}.Render(ctx, req)
}

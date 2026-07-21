// Package content models card field content and its authoring dialect.
//
// It is a dependency-free leaf package. The scheduler (srs), the renderer
// (render), and the app all share these types without importing one another,
// so a field's dialect can travel from the deck data all the way to the
// terminal without any layer reaching across a boundary it shouldn't.
package content

// Dialect is how a card field's Source is authored, and therefore which
// compiler (if any) turns it into something displayable.
type Dialect int

const (
	// Text is plain text / markdown — no math compiler involved.
	Text Dialect = iota
	// Typst is native memento math, compiled by the typst subprocess.
	Typst
	// TeX is imported Anki / MathJax math. Its source is preserved
	// byte-for-byte and is never translated to Typst.
	TeX
)

// IsMath reports whether the dialect needs a math compiler to display.
func (d Dialect) IsMath() bool {
	return d == Typst || d == TeX
}

// String returns the dialect's stable tag, used in cache keys and diagnostics.
func (d Dialect) String() string {
	switch d {
	case Typst:
		return "typst"
	case TeX:
		return "tex"
	default:
		return "text"
	}
}

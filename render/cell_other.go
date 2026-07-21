//go:build !unix

package render

// DetectCellMetrics falls back to a nominal cell on platforms without
// TIOCGWINSZ. Math still renders; it just cannot be size-matched to the
// terminal font as precisely.
func DetectCellMetrics() CellMetrics { return defaultCell }

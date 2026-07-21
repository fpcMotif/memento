//go:build unix

package render

import (
	"os"

	"golang.org/x/sys/unix"
)

// DetectCellMetrics reports the pixel size of a single terminal cell, which is
// what lets a rendered formula match the size of the text around it.
//
// The kernel reports the window in both cells and pixels, so one cell is the
// quotient. Some terminals report zero pixels; those fall through to a nominal
// cell rather than producing a divide-by-zero or an absurd ppi. Because the
// pixel figures are physical, HiDPI displays yield a larger cell and therefore
// a crisper raster with no special-casing.
func DetectCellMetrics() CellMetrics {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
		if err != nil || ws.Xpixel == 0 || ws.Ypixel == 0 || ws.Col == 0 || ws.Row == 0 {
			continue
		}
		return CellMetrics{
			WidthPx:  int(ws.Xpixel) / int(ws.Col),
			HeightPx: int(ws.Ypixel) / int(ws.Row),
		}
	}
	return defaultCell
}

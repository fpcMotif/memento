package render

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"strings"
)

const (
	// kittyChunkLimit is the maximum size of a single Kitty graphics chunk,
	// measured on the BASE64-ENCODED data rather than the raw image. It is a
	// multiple of 4, which is what keeps every non-final chunk legal.
	kittyChunkLimit = 4096

	// placeholderRune is the Private Use codepoint whose cells a virtual
	// placement is painted into.
	placeholderRune = '\U0010EEEE'
)

// rowColumnDiacritics maps a row (or column) index to the combining mark that
// encodes it in a placeholder cell. Order is load-bearing — it is the order of
// kitty's own rowcolumn-diacritics table, whose first three entries the
// protocol documentation quotes as 0, 1 and 2.
var rowColumnDiacritics = []rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A,
	0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357, 0x035B, 0x0363, 0x0364, 0x0365,
	0x0366, 0x0367, 0x0368, 0x0369, 0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F,
	0x0483, 0x0484, 0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597,
}

// ArtifactID derives the stable Kitty image id for an artifact.
//
// Stability is the whole point: a TUI repaints its entire frame on every
// keystroke, so an id derived from the artifact's identity lets each repaint
// address the *same* image instead of creating another one. Ids are kept inside
// 24 bits so they fit the placeholder's foreground-colour encoding without
// needing a most-significant-byte diacritic, and never zero, which kitty
// reserves.
func ArtifactID(a Artifact) uint32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%s|%d|%d", a.Source, a.WidthPx, a.HeightPx)
	id := h.Sum32() & 0x00FFFFFF
	if id == 0 {
		id = 1
	}
	return id
}

// kittyTransmit sends the image bytes under an id, without displaying them.
//
// Three framing rules apply: the payload is base64-encoded first and only then
// split (so the 4096 cap is on encoded bytes), every chunk except the last must
// be a multiple of 4 bytes, and the full control keys ride only on the first
// chunk. q=2 suppresses the per-chunk replies that would otherwise arrive on
// stdin and be read as garbage keystrokes.
func kittyTransmit(png []byte, id uint32) string {
	payload := base64.StdEncoding.EncodeToString(png)

	var b strings.Builder
	for first := true; len(payload) > 0; first = false {
		n := min(kittyChunkLimit, len(payload))
		chunk := payload[:n]
		payload = payload[n:]

		more := 0
		if len(payload) > 0 {
			more = 1
		}

		b.WriteString("\x1b_G")
		if first {
			fmt.Fprintf(&b, "a=t,f=100,t=d,i=%d,q=2,m=%d", id, more)
		} else {
			fmt.Fprintf(&b, "m=%d", more)
		}
		b.WriteString(";")
		b.WriteString(chunk)
		b.WriteString("\x1b\\")
	}
	return b.String()
}

// kittyVirtualPlacement declares that the image occupies a cols x rows box,
// positioned by placeholder cells rather than by the cursor. U=1 is what makes
// the placement virtual; without it the image would be stamped at the cursor
// and would not move when the layout re-flows.
func kittyVirtualPlacement(id uint32, cols, rows int) string {
	return fmt.Sprintf("\x1b_Ga=p,U=1,i=%d,p=1,c=%d,r=%d,q=2\x1b\\", id, cols, rows)
}

// kittyPlaceholderCells renders the grid of placeholder characters the terminal
// paints the image into. The image id travels in each cell's foreground colour;
// the row index travels as a combining mark on the first cell of each row.
// Column marks are omitted deliberately — kitty infers "previous column + 1",
// so a row needs only its first cell annotated.
func kittyPlaceholderCells(id uint32, cols, rows int) string {
	var b strings.Builder
	r, g, bl := (id>>16)&0xFF, (id>>8)&0xFF, id&0xFF

	for row := range rows {
		if row > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", r, g, bl)
		b.WriteRune(placeholderRune)
		b.WriteRune(diacritic(row))
		b.WriteRune(diacritic(0))
		for range cols - 1 {
			b.WriteRune(placeholderRune)
		}
		b.WriteString("\x1b[39m")
	}
	return b.String()
}

func diacritic(i int) rune {
	if i < 0 || i >= len(rowColumnDiacritics) {
		i = len(rowColumnDiacritics) - 1
	}
	return rowColumnDiacritics[i]
}

// EncodeKitty frames PNG bytes for display as a cols x rows block of terminal
// cells, using Unicode placeholders so the image is positioned by the text grid
// and survives repaints.
//
// Stale placements for this id are dropped first (lowercase d=i deletes
// placements but keeps the image data), which is what stops a repainting TUI
// from stacking copy after copy of the same formula.
func EncodeKitty(png []byte, id uint32, cols, rows int) string {
	if len(png) == 0 || cols < 1 || rows < 1 {
		return ""
	}
	return fmt.Sprintf("\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", id) +
		kittyTransmit(png, id) +
		kittyVirtualPlacement(id, cols, rows) +
		kittyPlaceholderCells(id, cols, rows)
}

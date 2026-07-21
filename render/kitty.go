package render

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// kittyChunkLimit is the maximum size of a single Kitty graphics chunk,
// measured on the BASE64-ENCODED data rather than the raw image. It is a
// multiple of 4, which is what keeps every non-final chunk legal (see below).
const kittyChunkLimit = 4096

// EncodeKitty frames PNG bytes as one or more Kitty graphics APC sequences:
//
//	ESC _ G <control keys> ; <base64 payload> ESC \
//
// The protocol has three framing rules that are easy to get wrong:
//
//  1. the payload is base64-encoded first and *then* split, so the 4096 cap
//     applies to encoded bytes;
//  2. every chunk except the last must be a multiple of 4 bytes;
//  3. the full control keys ride only on the first chunk — subsequent chunks
//     carry just the continuation flag m.
//
// cols and rows declare the cell box the image is drawn into, so the terminal
// scales it to a region the Lip Gloss layout has already reserved. a=T
// transmits and displays in one shot; C=1 suppresses the automatic cursor move
// so the surrounding view controls placement.
func EncodeKitty(png []byte, cols, rows int) string {
	if len(png) == 0 {
		return ""
	}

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
			// q=2 suppresses the terminal's per-chunk OK/error replies. Without
			// it those replies arrive on stdin and Bubble Tea's input reader
			// consumes them as garbage keystrokes.
			fmt.Fprintf(&b, "f=100,a=T,C=1,q=2,c=%d,r=%d,m=%d", cols, rows, more)
		} else {
			fmt.Fprintf(&b, "m=%d", more)
		}
		b.WriteString(";")
		b.WriteString(chunk)
		b.WriteString("\x1b\\")
	}

	return b.String()
}

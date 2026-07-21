package render

import (
	"encoding/base64"
	"strings"
	"testing"
)

type apc struct {
	keys    string
	payload string
}

// parseAPC splits a stream into its ESC _ G <keys> [; <payload>] ESC \ blocks.
func parseAPC(t *testing.T, s string) []apc {
	t.Helper()
	var out []apc
	for rest := s; ; {
		i := strings.Index(rest, "\x1b_G")
		if i < 0 {
			return out
		}
		rest = rest[i+3:]
		j := strings.Index(rest, "\x1b\\")
		if j < 0 {
			t.Fatal("unterminated APC sequence")
		}
		body := rest[:j]
		rest = rest[j+2:]
		if k := strings.Index(body, ";"); k >= 0 {
			out = append(out, apc{keys: body[:k], payload: body[k+1:]})
		} else {
			out = append(out, apc{keys: body})
		}
	}
}

func TestEncodeKittyEmitsDeleteTransmitThenPlacement(t *testing.T) {
	seqs := parseAPC(t, EncodeKitty([]byte("png-bytes"), 4242, 10, 2))
	if len(seqs) < 3 {
		t.Fatalf("expected delete + transmit + placement, got %d sequences", len(seqs))
	}

	// Stale placements must be dropped before drawing, or a repainting TUI
	// stacks a fresh copy of the formula on every keystroke.
	if !strings.Contains(seqs[0].keys, "a=d") || !strings.Contains(seqs[0].keys, "d=i") {
		t.Errorf("first sequence must delete this image's placements, got %q", seqs[0].keys)
	}
	if !strings.Contains(seqs[0].keys, "i=4242") {
		t.Errorf("delete must target the image id, got %q", seqs[0].keys)
	}

	var sawTransmit, sawPlacement bool
	for _, s := range seqs[1:] {
		switch {
		case strings.Contains(s.keys, "a=t"):
			sawTransmit = true
			if !strings.Contains(s.keys, "f=100") || !strings.Contains(s.keys, "i=4242") {
				t.Errorf("transmit missing f=100/id: %q", s.keys)
			}
		case strings.Contains(s.keys, "a=p"):
			sawPlacement = true
			for _, want := range []string{"U=1", "i=4242", "c=10", "r=2"} {
				if !strings.Contains(s.keys, want) {
					t.Errorf("placement missing %q, got %q", want, s.keys)
				}
			}
		}
	}
	if !sawTransmit || !sawPlacement {
		t.Errorf("transmit=%v placement=%v; both required", sawTransmit, sawPlacement)
	}
}

// The framing rules: the 4096 cap is on base64 data, non-final chunks are a
// multiple of 4, and full control keys ride only on the first chunk.
func TestEncodeKittyChunkingRules(t *testing.T) {
	png := make([]byte, 20000)
	for i := range png {
		png[i] = byte(i % 251)
	}

	var chunks []apc
	for _, s := range parseAPC(t, EncodeKitty(png, 7, 40, 6)) {
		if s.payload != "" {
			chunks = append(chunks, s)
		}
	}
	if len(chunks) < 3 {
		t.Fatalf("expected several transmit chunks, got %d", len(chunks))
	}

	var rebuilt strings.Builder
	for i, c := range chunks {
		last := i == len(chunks)-1
		if len(c.payload) > kittyChunkLimit {
			t.Errorf("chunk %d is %d base64 bytes, over the %d cap", i, len(c.payload), kittyChunkLimit)
		}
		if !last && len(c.payload)%4 != 0 {
			t.Errorf("non-final chunk %d has length %d, not a multiple of 4", i, len(c.payload))
		}
		if i > 0 && strings.Contains(c.keys, "f=") {
			t.Errorf("continuation chunk %d must carry only m, got %q", i, c.keys)
		}
		want := "m=1"
		if last {
			want = "m=0"
		}
		if !strings.Contains(c.keys, want) {
			t.Errorf("chunk %d: want %s, got %q", i, want, c.keys)
		}
		rebuilt.WriteString(c.payload)
	}

	decoded, err := base64.StdEncoding.DecodeString(rebuilt.String())
	if err != nil {
		t.Fatalf("reassembled payload is not valid base64: %v", err)
	}
	if string(decoded) != string(png) {
		t.Error("reassembled chunks do not reproduce the original image bytes")
	}
}

// The placeholder grid is what the layout engine measures, so it must be
// exactly cols x rows real cells, with each row tagged by its own diacritic.
func TestPlaceholderCellsFormAMeasurableGrid(t *testing.T) {
	const cols, rows = 6, 3
	lines := strings.Split(kittyPlaceholderCells(0x0A0B0C, cols, rows), "\n")
	if len(lines) != rows {
		t.Fatalf("got %d lines, want %d", len(lines), rows)
	}
	for i, l := range lines {
		if n := strings.Count(l, string(placeholderRune)); n != cols {
			t.Errorf("row %d has %d placeholder cells, want %d", i, n, cols)
		}
		if !strings.ContainsRune(l, rowColumnDiacritics[i]) {
			t.Errorf("row %d is missing its row diacritic %U", i, rowColumnDiacritics[i])
		}
		// The image id rides in the foreground colour.
		if !strings.Contains(l, "\x1b[38;2;10;11;12m") {
			t.Errorf("row %d does not encode the image id in its colour: %q", i, l)
		}
	}
}

// Stability is what makes repaints address the same image instead of making
// new ones, so the same artifact must always hash to the same id.
func TestArtifactIDIsStableAndInRange(t *testing.T) {
	a := Artifact{Source: "$ sqrt(pi) $", WidthPx: 226, HeightPx: 70}
	first, second := ArtifactID(a), ArtifactID(a)
	if first != second {
		t.Errorf("id is not stable: %d then %d", first, second)
	}
	if first == 0 || first > 0x00FFFFFF {
		t.Errorf("id %d must be non-zero and fit 24 bits", first)
	}
	other := ArtifactID(Artifact{Source: "$ cos(x) $", WidthPx: 226, HeightPx: 70})
	if other == first {
		t.Error("different formulas should not share an image id")
	}
}

func TestEncodeKittyEmptyPayload(t *testing.T) {
	if got := EncodeKitty(nil, 1, 4, 2); got != "" {
		t.Errorf("empty image should encode to empty string, got %q", got)
	}
	if got := EncodeKitty([]byte("x"), 1, 0, 0); got != "" {
		t.Errorf("zero-sized cell box should encode to empty string, got %q", got)
	}
}

package render

import (
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

// payloadRe pulls the base64 body out of each APC sequence: ESC _ G <keys> ; <payload> ESC \
var payloadRe = regexp.MustCompile(`\x1b_G([^;]*);([^\x1b]*)\x1b\\`)

type kittyChunkParts struct {
	keys    string
	payload string
}

func parseKitty(t *testing.T, s string) []kittyChunkParts {
	t.Helper()
	ms := payloadRe.FindAllStringSubmatch(s, -1)
	if ms == nil {
		t.Fatalf("no APC sequences found in %q", s)
	}
	out := make([]kittyChunkParts, 0, len(ms))
	for _, m := range ms {
		out = append(out, kittyChunkParts{keys: m[1], payload: m[2]})
	}
	return out
}

func TestEncodeKittySingleChunk(t *testing.T) {
	png := []byte("small-png-bytes")
	got := EncodeKitty(png, 12, 3)

	parts := parseKitty(t, got)
	if len(parts) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(parts))
	}
	if !strings.Contains(parts[0].keys, "f=100") || !strings.Contains(parts[0].keys, "a=T") {
		t.Errorf("first chunk must carry f=100 and a=T, got keys %q", parts[0].keys)
	}
	if !strings.Contains(parts[0].keys, "m=0") {
		t.Errorf("a lone chunk must be final (m=0), got keys %q", parts[0].keys)
	}
	if !strings.Contains(parts[0].keys, "c=12") || !strings.Contains(parts[0].keys, "r=3") {
		t.Errorf("cell box must be declared, got keys %q", parts[0].keys)
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[0].payload)
	if err != nil {
		t.Fatalf("payload is not valid base64: %v", err)
	}
	if string(decoded) != string(png) {
		t.Errorf("round trip = %q, want %q", decoded, png)
	}
}

// The protocol's framing rules, which are easy to get wrong:
//   - the 4096 cap is measured on the BASE64 data, not the raw image
//   - every chunk except the last must be a multiple of 4 bytes
//   - full control keys travel only on the first chunk; the rest carry only m
func TestEncodeKittyChunkingRules(t *testing.T) {
	png := make([]byte, 20000) // -> ~26.7k base64 chars, several chunks
	for i := range png {
		png[i] = byte(i % 251)
	}

	parts := parseKitty(t, EncodeKitty(png, 40, 10))
	if len(parts) < 3 {
		t.Fatalf("expected several chunks for a 20kB image, got %d", len(parts))
	}

	var rebuilt strings.Builder
	for i, p := range parts {
		last := i == len(parts)-1

		if len(p.payload) > kittyChunkLimit {
			t.Errorf("chunk %d is %d base64 bytes, over the %d limit", i, len(p.payload), kittyChunkLimit)
		}
		if !last && len(p.payload)%4 != 0 {
			t.Errorf("non-final chunk %d has length %d, not a multiple of 4", i, len(p.payload))
		}
		if i == 0 {
			if !strings.Contains(p.keys, "f=100") || !strings.Contains(p.keys, "a=T") {
				t.Errorf("first chunk missing control keys: %q", p.keys)
			}
		} else if strings.Contains(p.keys, "f=") || strings.Contains(p.keys, "a=") {
			t.Errorf("chunk %d must carry only m, got %q", i, p.keys)
		}
		wantMore := "m=1"
		if last {
			wantMore = "m=0"
		}
		if !strings.Contains(p.keys, wantMore) {
			t.Errorf("chunk %d: want %s, got keys %q", i, wantMore, p.keys)
		}
		rebuilt.WriteString(p.payload)
	}

	decoded, err := base64.StdEncoding.DecodeString(rebuilt.String())
	if err != nil {
		t.Fatalf("reassembled payload is not valid base64: %v", err)
	}
	if string(decoded) != string(png) {
		t.Error("reassembled chunks do not reproduce the original image bytes")
	}
}

func TestEncodeKittyEmptyPayload(t *testing.T) {
	if got := EncodeKitty(nil, 4, 2); got != "" {
		t.Errorf("empty image should encode to empty string, got %q", got)
	}
}

package render

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"memento/content"
)

func baseReq() Request {
	return Request{
		Dialect: content.Typst,
		Source:  "$ sqrt(pi) $",
		Theme:   Theme{Ink: "#EDEAF5", Dark: true},
		Cell:    CellMetrics{WidthPx: 8, HeightPx: 17},
		WidthPx: 640,
		Format:  FormatPNG,
	}
}

// Every component of the key is load-bearing: if any one of them can change
// without changing the key, the cache will serve a wrong or stale formula.
func TestCacheKeyCoversEveryComponent(t *testing.T) {
	cfg := CacheConfig{CompilerVersion: "0.15.0", Fonts: "system"}
	base := NewCache(cfg).Key(baseReq())

	cases := []struct {
		name  string
		cache *Cache
		req   Request
	}{
		{"dialect", NewCache(cfg), func() Request { r := baseReq(); r.Dialect = content.TeX; return r }()},
		{"source", NewCache(cfg), func() Request { r := baseReq(); r.Source = "$ cos(x) $"; return r }()},
		{"theme ink", NewCache(cfg), func() Request { r := baseReq(); r.Theme.Ink = "#1C1C1C"; return r }()},
		{"theme mode", NewCache(cfg), func() Request { r := baseReq(); r.Theme.Dark = false; return r }()},
		{"render width", NewCache(cfg), func() Request { r := baseReq(); r.WidthPx = 320; return r }()},
		{"scale (cell height)", NewCache(cfg), func() Request { r := baseReq(); r.Cell.HeightPx = 34; return r }()},
		{"cell width (column box)", NewCache(cfg), func() Request { r := baseReq(); r.Cell.WidthPx = 16; return r }()},
		{"format", NewCache(cfg), func() Request { r := baseReq(); r.Format = FormatSVG; return r }()},
		{"compiler version", NewCache(CacheConfig{CompilerVersion: "0.16.0", Fonts: "system"}), baseReq()},
		{"fonts", NewCache(CacheConfig{CompilerVersion: "0.15.0", Fonts: "bundled-ncm"}), baseReq()},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.cache.Key(c.req); got == base {
				t.Errorf("changing %s did not change the cache key", c.name)
			}
		})
	}
}

func TestCacheKeyIsStableForTheSameRequest(t *testing.T) {
	c := NewCache(CacheConfig{CompilerVersion: "0.15.0"})
	if c.Key(baseReq()) != c.Key(baseReq()) {
		t.Error("identical requests must produce the same key")
	}
}

// countingRenderer reports how many times the compiler was actually invoked.
type countingRenderer struct {
	calls int
	art   Artifact
}

func (c *countingRenderer) Render(_ context.Context, req Request) (Artifact, error) {
	c.calls++
	a := c.art
	a.Source = req.Source
	return a, nil
}

func TestCachingRendererCompilesOnlyOnce(t *testing.T) {
	inner := &countingRenderer{art: Artifact{Format: FormatPNG, Data: tinyPNG(t, 40, 20)}}
	r := NewCachingRenderer(inner, NewCache(CacheConfig{Dir: t.TempDir(), CompilerVersion: "0.15.0"}))

	for range 3 {
		if _, err := r.Render(context.Background(), baseReq()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if inner.calls != 1 {
		t.Errorf("compiler ran %d times, want 1 — later views must be cache hits", inner.calls)
	}
}

// The disk tier is what makes a warm deck open instantly after a restart, so a
// brand-new Cache over the same directory must find the earlier entry.
func TestCacheDiskTierSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := CacheConfig{Dir: dir, CompilerVersion: "0.15.0"}

	inner := &countingRenderer{art: Artifact{Format: FormatPNG, Data: tinyPNG(t, 60, 30)}}
	if _, err := NewCachingRenderer(inner, NewCache(cfg)).Render(context.Background(), baseReq()); err != nil {
		t.Fatalf("first render: %v", err)
	}

	// A fresh process: new cache, same directory, no warm memory tier.
	restarted := &countingRenderer{art: Artifact{Format: FormatPNG, Data: tinyPNG(t, 60, 30)}}
	art, err := NewCachingRenderer(restarted, NewCache(cfg)).Render(context.Background(), baseReq())
	if err != nil {
		t.Fatalf("after restart: %v", err)
	}
	if restarted.calls != 0 {
		t.Errorf("recompiled after restart (%d calls); the disk tier was not used", restarted.calls)
	}
	if art.WidthPx != 60 || art.HeightPx != 30 {
		t.Errorf("restored size = %dx%d, want 60x30", art.WidthPx, art.HeightPx)
	}
	if art.Cols < 1 || art.Rows < 1 {
		t.Errorf("restored cell box = %dx%d, want at least 1x1", art.Cols, art.Rows)
	}
	if art.Source != baseReq().Source {
		t.Errorf("restored alt text = %q, want the request's source", art.Source)
	}
}

// A different compiler version must not reuse the previous release's pixels.
func TestCacheIsInvalidatedByCompilerUpgrade(t *testing.T) {
	dir := t.TempDir()
	inner := &countingRenderer{art: Artifact{Format: FormatPNG, Data: tinyPNG(t, 40, 20)}}

	old := NewCachingRenderer(inner, NewCache(CacheConfig{Dir: dir, CompilerVersion: "0.15.0"}))
	if _, err := old.Render(context.Background(), baseReq()); err != nil {
		t.Fatal(err)
	}

	upgraded := NewCachingRenderer(inner, NewCache(CacheConfig{Dir: dir, CompilerVersion: "0.16.0"}))
	if _, err := upgraded.Render(context.Background(), baseReq()); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 2 {
		t.Errorf("compiler ran %d times, want 2 — an upgrade must invalidate", inner.calls)
	}
}

func TestCacheEvictsToStayWithinBudget(t *testing.T) {
	c := NewCache(CacheConfig{MaxBytes: 300}) // memory only
	art := Artifact{Format: FormatPNG, Data: make([]byte, 100)}

	for i, src := range []string{"$ a $", "$ b $", "$ c $", "$ d $", "$ e $"} {
		r := baseReq()
		r.Source = src
		c.Put(r, art)
		if c.memBytes > c.cfg.MaxBytes {
			t.Fatalf("after %d inserts the tier holds %d bytes, over the %d budget", i+1, c.memBytes, c.cfg.MaxBytes)
		}
	}

	// The oldest entry should be gone; the newest should still be resident.
	oldest := baseReq()
	oldest.Source = "$ a $"
	if _, ok := c.Get(oldest); ok {
		t.Error("least-recently-used entry survived eviction")
	}
}

func TestCacheIgnoresTextArtifacts(t *testing.T) {
	c := NewCache(CacheConfig{Dir: t.TempDir()})
	c.Put(baseReq(), Artifact{Format: FormatText, Data: []byte("$ x $")})
	if _, ok := c.Get(baseReq()); ok {
		t.Error("text artifacts are their own source and should not be cached")
	}
}

// Prefetch dispatches several renders at once via tea.Batch, so the cache is
// written from concurrent goroutines. Exercised under -race this is what
// catches an unguarded map, counter, or list.
func TestCacheIsSafeUnderConcurrentUse(t *testing.T) {
	c := NewCache(CacheConfig{Dir: t.TempDir(), CompilerVersion: "0.15.0", MaxBytes: 8 << 10})
	art := Artifact{Format: FormatPNG, Data: tinyPNG(t, 24, 12)}

	var wg sync.WaitGroup
	for g := range 32 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range 25 {
				req := baseReq()
				req.Source = fmt.Sprintf("$ x_%d $", (g+i)%8)
				c.Put(req, art)
				if got, ok := c.Get(req); ok && got.Format != FormatPNG {
					t.Errorf("cache returned a non-raster artifact")
				}
			}
		}(g)
	}
	wg.Wait()
}

// Prefetch fires a wave of renders at once, so several callers routinely want
// the same artifact before any of them has finished. They must collapse into
// one compile, not one compile each.
func TestCachingRendererCollapsesConcurrentRequests(t *testing.T) {
	var calls atomic.Int64
	slow := rendererFunc(func(_ context.Context, req Request) (Artifact, error) {
		calls.Add(1)
		time.Sleep(40 * time.Millisecond) // long enough for the wave to pile up
		return Artifact{Format: FormatPNG, Data: tinyPNG(t, 30, 15), Source: req.Source}, nil
	})
	r := NewCachingRenderer(slow, NewCache(CacheConfig{Dir: t.TempDir(), CompilerVersion: "0.15.0"}))

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.Render(context.Background(), baseReq()); err != nil {
				t.Errorf("render: %v", err)
			}
		}()
	}
	wg.Wait()

	if n := calls.Load(); n != 1 {
		t.Errorf("8 concurrent requests caused %d compiles, want 1", n)
	}
}

type rendererFunc func(context.Context, Request) (Artifact, error)

func (f rendererFunc) Render(ctx context.Context, req Request) (Artifact, error) { return f(ctx, req) }

// An entry too large for the budget must not be admitted: it would sit there
// busting the bound until the next insert happened to evict it.
func TestCacheRefusesEntriesLargerThanTheBudget(t *testing.T) {
	c := NewCache(CacheConfig{MaxBytes: 100})
	c.Put(baseReq(), Artifact{Format: FormatPNG, Data: make([]byte, 5000)})

	if c.memBytes > c.cfg.MaxBytes {
		t.Errorf("memory tier holds %d bytes, over the %d budget", c.memBytes, c.cfg.MaxBytes)
	}
}

// The disk tier outlives the process, so it is the one that actually
// accumulates — across sessions and across every compiler upgrade, which
// rotates keys and strands the previous release's files.
func TestCachePrunesDiskToStayWithinBudget(t *testing.T) {
	dir := t.TempDir()
	art := Artifact{Format: FormatPNG, Data: tinyPNG(t, 80, 40)}
	size := int64(len(art.Data))

	// Fill well past a budget of three entries.
	c := NewCache(CacheConfig{Dir: dir, CompilerVersion: "0.15.0", MaxDiskBytes: size * 3})
	for i := range 10 {
		req := baseReq()
		req.Source = fmt.Sprintf("$ y_%d $", i)
		c.Put(req, art)
	}

	// Pruning happens at startup, which is when a new run picks the dir up.
	NewCache(CacheConfig{Dir: dir, CompilerVersion: "0.15.0", MaxDiskBytes: size * 3})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		total += info.Size()
	}
	if total > size*3 {
		t.Errorf("disk tier holds %d bytes after pruning, over the %d budget", total, size*3)
	}
	if total == 0 {
		t.Error("pruning removed everything; it should keep the newest entries")
	}
}

package render

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// CacheConfig holds the parts of the cache key that come from the environment
// rather than from a single request.
type CacheConfig struct {
	Dir string // on-disk tier; empty disables it

	// CompilerVersion invalidates every entry when the compiler changes. A
	// typst upgrade can alter glyph shapes and metrics, and without this the
	// cache would keep serving the previous release's pixels.
	CompilerVersion string

	// Fonts fingerprints the resolved font set. Math glyphs depend on it, so
	// two machines with different fonts must not share entries.
	Fonts string

	MaxBytes int64 // memory tier budget; <= 0 uses a default

	// MaxDiskBytes bounds the on-disk tier. Without it the directory grows
	// forever: entries are never overwritten, and every compiler upgrade
	// rotates to fresh keys and strands the previous release's files.
	MaxDiskBytes int64
}

const (
	defaultCacheBytes     = 32 << 20
	defaultDiskCacheBytes = 256 << 20
)

type cacheEntry struct {
	key string
	art Artifact
}

// Cache stores rendered artifacts in memory with an on-disk tier behind it, so
// a formula is compiled once per machine rather than once per view.
type Cache struct {
	cfg CacheConfig

	mu       sync.Mutex
	order    *list.List // most-recently-used at the front
	index    map[string]*list.Element
	memBytes int64
}

func NewCache(cfg CacheConfig) *Cache {
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = defaultCacheBytes
	}
	if cfg.MaxDiskBytes <= 0 {
		cfg.MaxDiskBytes = defaultDiskCacheBytes
	}
	c := &Cache{
		cfg:   cfg,
		order: list.New(),
		index: make(map[string]*list.Element),
	}
	// Prune once at startup rather than on every write: a session adds a few
	// kilobytes per formula, so the directory only meaningfully grows across
	// runs and upgrades, which is exactly when this runs.
	c.PruneDisk()
	return c
}

// PruneDisk drops the oldest cached files until the directory is inside its
// budget. Age is used rather than recency of use because the filesystem is the
// only record we keep — entries superseded by a compiler upgrade are, by
// construction, the oldest ones.
func (c *Cache) PruneDisk() {
	if c.cfg.Dir == "" {
		return
	}
	entries, err := os.ReadDir(c.cfg.Dir)
	if err != nil {
		return
	}

	type diskEntry struct {
		path string
		size int64
		mod  time.Time
	}
	var files []diskEntry
	var total int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, diskEntry{filepath.Join(c.cfg.Dir, e.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= c.cfg.MaxDiskBytes {
		return
	}

	slices.SortFunc(files, func(a, b diskEntry) int { return a.mod.Compare(b.mod) })
	for _, f := range files {
		if total <= c.cfg.MaxDiskBytes {
			return
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// Key derives the cache key. Every component is load-bearing: drop one and the
// cache serves a wrong or stale image. Dialect distinguishes identical-looking
// Typst and TeX sources; theme is baked into the glyph colour; width sets the
// line-break budget; format picks the payload shape; and the cell metrics are
// the scale, so a HiDPI render is a different entry from a standard one.
//
// The cell is keyed as raw metrics rather than as a derived resolution on
// purpose: cell *height* drives the export ppi while cell *width* drives the
// column box, and a cache shared by several renderers must not bake in any one
// renderer's scaling model.
func (c *Cache) Key(req Request) string {
	h := sha256.New()
	fmt.Fprintf(h, "dialect=%s\x00source=%s\x00compiler=%s\x00fonts=%s\x00ink=%s\x00dark=%t\x00width=%d\x00cellw=%d\x00cellh=%d\x00format=%d\x00",
		req.Dialect, req.Source,
		c.cfg.CompilerVersion, c.cfg.Fonts,
		req.Theme.Ink, req.Theme.Dark,
		req.WidthPx, req.Cell.WidthPx, req.Cell.HeightPx, req.Format,
	)
	return hex.EncodeToString(h.Sum(nil))
}

// Get returns a cached artifact, promoting it to most-recently-used. A miss in
// memory falls through to disk, which is what makes a warm deck open instantly
// after a restart.
func (c *Cache) Get(req Request) (Artifact, bool) {
	key := c.Key(req)

	c.mu.Lock()
	if el, ok := c.index[key]; ok {
		c.order.MoveToFront(el)
		art := el.Value.(*cacheEntry).art
		c.mu.Unlock()
		return art, true
	}
	c.mu.Unlock()

	data, err := os.ReadFile(c.path(key))
	if err != nil {
		return Artifact{}, false
	}
	art, err := artifactFromPNG(data, req)
	if err != nil {
		return Artifact{}, false
	}
	c.store(key, art)
	return art, true
}

// Put records an artifact in both tiers. Only rasters are worth storing; a text
// artifact is its own source and costs nothing to rebuild.
func (c *Cache) Put(req Request, art Artifact) {
	if art.Format != FormatPNG || len(art.Data) == 0 {
		return
	}
	key := c.Key(req)
	c.writeDisk(key, art.Data)
	c.store(key, art)
}

func (c *Cache) store(key string, art Artifact) {
	// An entry that cannot fit the budget would sit there busting it until the
	// next insert evicted it, so never admit one. The disk tier still has it.
	if int64(len(art.Data)) > c.cfg.MaxBytes {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if el, ok := c.index[key]; ok {
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(&cacheEntry{key: key, art: art})
	c.index[key] = el
	c.memBytes += int64(len(art.Data))

	// Evict least-recently-used until the tier is back inside its budget.
	for c.memBytes > c.cfg.MaxBytes && c.order.Len() > 0 {
		back := c.order.Back()
		ent := back.Value.(*cacheEntry)
		c.order.Remove(back)
		delete(c.index, ent.key)
		c.memBytes -= int64(len(ent.art.Data))
	}
}

func (c *Cache) path(key string) string {
	if c.cfg.Dir == "" {
		return ""
	}
	return filepath.Join(c.cfg.Dir, key+".png")
}

// writeDisk writes via a temp file and rename, so a crash mid-write cannot
// leave a truncated PNG that would later decode as a corrupt formula.
func (c *Cache) writeDisk(key string, data []byte) {
	if c.cfg.Dir == "" {
		return
	}
	if err := os.MkdirAll(c.cfg.Dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(c.cfg.Dir, "tmp-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, c.path(key)); err != nil {
		os.Remove(name)
	}
}

// artifactFromPNG rebuilds an artifact around cached bytes. Dimensions come
// from the image; the cell box and alt text come from the request, both of
// which are already pinned by the key.
func artifactFromPNG(data []byte, req Request) (Artifact, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Artifact{}, err
	}
	cols, rows := cellsFor(cfg.Width, cfg.Height, req.Cell)
	return Artifact{
		Format:   FormatPNG,
		Data:     data,
		WidthPx:  cfg.Width,
		HeightPx: cfg.Height,
		Cols:     cols,
		Rows:     rows,
		Source:   req.Source,
	}, nil
}

// flight is one in-progress compile that later callers wait on rather than
// duplicating.
type flight struct {
	done chan struct{}
	art  Artifact
	err  error
}

// CachingRenderer serves an inner renderer through a cache. It composes with
// Router and the compiler renderers without either knowing the cache exists.
//
// It also collapses concurrent requests for the same artifact into a single
// compile. That is not a refinement — prefetch dispatches a whole wave of
// renders at once and re-fires as the queue advances, so without it the same
// formula is compiled by every caller that missed the cache before the first
// one finished, and a fast reviewer can put dozens of subprocesses in flight.
// The cache alone only dedupes across time; this dedupes across callers.
type CachingRenderer struct {
	inner Renderer
	cache *Cache

	mu       sync.Mutex
	inflight map[string]*flight
}

func NewCachingRenderer(inner Renderer, cache *Cache) *CachingRenderer {
	return &CachingRenderer{inner: inner, cache: cache, inflight: make(map[string]*flight)}
}

func (c *CachingRenderer) Render(ctx context.Context, req Request) (Artifact, error) {
	if art, ok := c.cache.Get(req); ok {
		return art, nil
	}
	key := c.cache.Key(req)

	c.mu.Lock()
	if f, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-f.done // someone else is already compiling this exact artifact
		return f.art, f.err
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	f.art, f.err = c.inner.Render(ctx, req)
	if f.err == nil {
		c.cache.Put(req, f.art)
	}

	c.mu.Lock()
	delete(c.inflight, key)
	c.mu.Unlock()
	close(f.done)

	return f.art, f.err
}

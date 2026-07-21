# memento — Product & Architecture Spec (v1)

> **Supersedes the v0 prototype spec** at [`/Users/martinfan/devv/ankitui-prototype/SPEC.md`](../SPEC.md) for the real build. That file is kept as-is: it documents the throwaway prototype and the question it answered ("what should a Crush-style terminal Anki feel like, and does an SM-2-lite state model hold up under a real review loop?"). This document is the production spec — it elaborates from the canonical SEED brief and never contradicts it.
>
> Companion document: [`docs/DESIGN.md`](./DESIGN.md) — the canonical design system and interface mockups. This spec summarizes the design and links out; DESIGN.md is the source of truth for tokens, components, motion, and screens.

---

## 1. Overview & goals

memento is an **AI-native, beautiful terminal app for spaced repetition** — Anki, reimagined for the terminal in the Charm/Crush tradition. Keyboard-first, offline-first, gorgeous.

It is faithful to Anki's **data model and scheduler**, not its browser rendering model. The store mirrors Anki's feature shape (notes own content, cards own scheduling); the review loop runs fully local and instant; and the one place we invest in rich rendering is math, because math is the make-or-break feature for STEM decks.

### The two hard priorities (user-stated, in order)

1. **HIGHEST — Display math, in Typst, rendered beautifully.** New cards author math in **Typst**; imported Anki cards keep **TeX/MathJax**. Math compiles to a transparent raster/vector artifact placed in the terminal via the Kitty graphics protocol (Ghostty/Kitty first-class), degrading gracefully down a defined fallback chain. This is the architectural centerpiece — it is specified first (§4), not deferred to a roadmap footnote.
2. **Elegant Bubble Tea UX at the highest aesthetic standard.** The interface should be worth staring at: calm, deliberate, typographically precise, with real motion and focus discipline. See §7 and DESIGN.md.

### Non-goals (v1)

- **No rewrite off Go / Bubble Tea.** No Rust/Swift/TS port. Bubble Tea v1 + Bubbles + Lip Gloss v1 stay.
- **No embedded Typst via cgo/FFI.** Typst is a compiler *subprocess* (§4.1).
- **No full HTML/CSS card rendering.** The template language is a deliberate terminal subset (§6.2); math is the single rich exception, owned by the render adapter.
- **No browser-style Anki card editor / advanced browser / filtered decks / plugins** in the MVP. These are later work (§6.6).
- **No sync server on day one.** The op-log schema is present but dormant (§6.5).

### Load-bearing invariants

- **`srs/` stays a pure module**: `(card, grade, now) → card`. No I/O, no TUI, no renderer deps. It survives every rewrite above it. This is the keepable core.
- **Notes own content; cards own scheduling state.** Cards are never the sole source of truth — they regenerate from `(note, template_variant)` (§6.1).
- **Math is a replaceable rendering adapter.** It never enters `core`/`store`/scheduler contracts.
- **Imported source is preserved byte-for-byte** and never silently translated across dialects.
- **Anki import never destroys state**: modes `preserve | replay | fresh`, default `preserve`, original scheduling frozen in immutable import metadata.

---

## 2. Priorities & north star

| Rank | Priority | What "done" looks like |
|---|---|---|
| **#1** | **Display math in Typst, rendered beautifully** | On a math card, the question is a crisp Typst render; `space` flips; the answer's formula fades in from a warm-cached artifact placed via Kitty graphics, with four grade pills and next-interval previews beneath. This is *the demo*. |
| **#2** | **Elegant Bubble Tea UX** | Calm one-hero-per-screen layouts, disciplined palette, spring motion that never blocks input, always-visible modes and keys, a Crush-style command palette. |

**The signature moment** (SEED): the answer reveal on a math card. Everything in §4 exists to make that one interaction feel flawless.

**AI-native north star** (roadmap, not MVP): AI card generation/refinement, cloze suggestion, auto-grade typed answers, OCR ingestion, NotebookLM study, sync backend, export to `.apkg`/MD/CSV/JSON. The seams are designed now (command-palette scopes, import metadata, op-log) and built later.

---

## 3. Architecture overview

memento is a layered TUI. The scheduler at the bottom is pure; each layer above depends only downward; and the render pipeline is an adapter tree that the store and scheduler never import.

```
┌──────────────────────────────────────────────────────────────────────┐
│  Bubble Tea TUI  (Model / Update / View · Lip Gloss v1 · Bubbles)      │
│  screens: decks · review(Q⇄A) · cockpit · summary · palette · states   │
└───────────────┬──────────────────────────────────────────────────────┘
                │ tea.Msg / tea.Cmd (async, never blocking input)
┌───────────────▼──────────────────────────────────────────────────────┐
│  app / core                                                            │
│  session assembly · QueuePolicy · focus & mode state · prefetch        │
└──────┬─────────────────────────────────────────────┬─────────────────┘
       │                                              │
┌──────▼───────────────┐                    ┌─────────▼──────────────────┐
│  srs/  (PURE)         │                    │  store  (SQLite, local)    │
│  Scheduler interface  │                    │  notes·cards·decks·revlog   │
│  SM2Lite → FSRS       │                    │  media·import_meta·op-log   │
│  (card,grade,now)→card│                    └────────────────────────────┘
└──────────────────────┘
                │ card content (note fields) at render time
┌───────────────▼──────────────────────────────────────────────────────┐
│  render pipeline  (replaceable adapters — never imported by srs/store) │
│                                                                        │
│   Markdown ──► Glamour (width-aware terminal markdown)                  │
│   TeX/MathJax ─► TeX adapter  (MathJax → SVG)  ┐                        │
│   Typst ──────► typst CLI subprocess (PNG|SVG) ┘─► Artifact             │
│                                                     │                   │
│                              ┌──────────────────────▼───────────────┐  │
│                              │  artifact cache  (mem LRU + disk)     │  │
│                              │  key = dialect+source+version+fonts+  │  │
│                              │        theme+width+scale              │  │
│                              └──────────────────────┬───────────────┘  │
│                                                     │ Artifact          │
│                              ┌──────────────────────▼───────────────┐  │
│                              │  terminal transport (best-first)      │  │
│                              │  Kitty → iTerm2 → Sixel → Unicode →    │  │
│                              │  raw source                           │  │
│                              └──────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────────────┘
```

The boundary rule is non-negotiable: **the render pipeline is an adapter that can be ripped out and replaced without the scheduler noticing.** The scheduler operates on `(card, grade, now) → card` and knows nothing about pixels.

---

## 4. Math rendering pipeline (Typst-first)

This is priority #1 and the architectural centerpiece of memento — it is specified before scheduling, before sync, before every other subsystem. Formulas are make-or-break for STEM decks, and "render math beautifully in the terminal" is the single feature that separates memento from a nicer-looking Anki clone. New cards author math in **Typst**; imported Anki cards keep their **TeX/MathJax** exactly as written. Both dialects compile to a transparent raster/vector artifact that is placed into the terminal via the Kitty graphics protocol, degrading down a well-defined fallback chain when that protocol is unavailable.

The whole pipeline is one directional flow, and every stage is a replaceable adapter:

```
author source (Typst | TeX)
   │  MathDialectTypst / MathDialectTeX  — never cross-translated
   ▼
wrapper template  (theme fill + text size + display-math delimiters)
   ▼
compiler subprocess   typst compile  (os/exec, ctx timeout)
   │  --format png  → raster, for terminals
   └  --format svg  → vector, for export
   ▼
artifact cache   key = hash(dialect+source+version+fonts+theme+width+scale)
   ▼
terminal transport   Kitty → iTerm2 → Sixel → Unicode/ASCII → raw source
```

The pure `srs/` module never touches any of this. `core`/`store`/scheduler contracts never import the renderer. Math is an adapter that can be ripped out and replaced without the scheduler noticing.

### 4.1 Subprocess, not FFI — and the boundary rule

memento shells out to the official `typst` binary via `os/exec`. It does **not** embed Typst as a Rust library through cgo/FFI. This follows Research Report 1's verdict directly: embedding requires implementing Typst's `World` interface and owning fonts, file resolution, package loading, diagnostics, and memory *inside the Go process*, and buys a mini-TUI nothing but pain — cgo, a Rust toolchain in every build, cross-compilation friction, allocator-ownership rules, panic-vs-goroutine unwinding, and ABI versioning.

The subprocess boundary gives us, concretely:

- **No cgo, no Rust toolchain** in a normal `go build`. Cross-compilation stays trivial.
- **Fault isolation** — a Typst panic or OOM kills a child process, not memento. The renderer returns an error; the card falls back to source text.
- **Trivial timeout/cancel** — `context.WithTimeout` + `exec.CommandContext` kills a runaway compile deterministically.
- **Trivial upgrades** — bump the pinned `typst` binary; the Go side is unaffected (modulo the cache-key `compiler_version`, §4.6).
- **Clean licensing/packaging** — Typst ships as a separate executable, not linked into our binary.

**The boundary rule (non-negotiable):** *Typst may implement a replaceable rendering adapter. It must never enter `core`, `store`, or scheduler contracts.* The scheduler operates on `(card, grade, now) → card` and knows nothing about pixels. The later `typst-renderd` persistent helper (§4.5) sits behind the exact same adapter interface — it is a performance optimization, not an architectural change.

### 4.2 The Typst wrapper template

A math snippet is never compiled bare. memento wraps it in a small template that (a) makes the page crop tightly to the formula, (b) makes the background transparent so the terminal background shows through, and (c) bakes the theme's text color and size into the glyphs.

Two Typst facts make crop-to-content work: `page.width`/`page.height` accept `auto` to expand to fit content, and `margin` accepts `0pt`. And one gotcha drives the transparency handling: **Typst's default page fill (`auto`) resolves to `none` for PDF but to opaque `white` for PNG and SVG.** So for a transparent raster you must set `fill: none` *explicitly* — omitting it silently gives you a white box that looks broken on a dark terminal.

The canonical display-math template (`{{...}}` are substituted by Go before the bytes hit stdin):

```typst
// memento Typst math adapter — display/block math.
// Substituted by the Go renderer: SIZE_PT, TEXT_FILL, SOURCE.
#set page(
  width: auto,      // crop horizontally to the formula
  height: auto,     // crop vertically to the formula
  margin: 0pt,      // no page margins around the glyph box
  fill: none,       // transparent — REQUIRED; PNG/SVG default to white
)
#set text(size: {{SIZE_PT}}pt, fill: rgb("{{TEXT_FILL}}"))

$ {{SOURCE}} $
```

The surrounding spaces in `$ {{SOURCE}} $` are load-bearing Typst syntax: `$x$` is *inline* math, `$ x $` (whitespace-padded) is *display/block* math. memento starts with display/block only (§4.4), so the template always emits the padded form.

Theme wiring:

| Theme | `fill` (page) | `TEXT_FILL` (glyphs) |
| --- | --- | --- |
| Dark terminal | `none` (transparent) | `#EDEAF5` (canonical text token) |
| Light terminal | `none` (transparent) | a dark ink, e.g. `#1A1A1A` |

The page is always transparent; only the glyph ink flips with the theme. Because the ink color is baked into the pixels, theme is part of the cache key (§4.6) — a dark-theme raster must never be served to a light-theme card.

Imported TeX/MathJax does **not** flow through this template — it routes to a sibling `MathDialectTeX` adapter (its own compiler, its own cache namespace) and is never rewritten into Typst syntax. That adapter implements the same `Renderer` interface (§4.5) and emits the same `Artifact`; its internals (a MathJax→SVG step) are detailed in §5.

### 4.3 CLI invocation — PNG for terminals, SVG for export

Typst's CLI reads the source from **stdin** (`-`) and writes the artifact to **stdout** (`-`), so no temp files are needed on the hot path. Output format is `--format`/`-f` with values `pdf | png | svg | html | bundle`, or inferred from the output extension.

**PNG (raster) — the terminal hot path.** Resolution is `--ppi`, default `144`. We override it per-render so the formula matches the surrounding text size (below):

```bash
typst compile \
  --format png \
  --ppi 208 \                     # computed from terminal cell metrics
  --font-path ~/.cache/memento/fonts \
  - - < snippet.typ > out.png     # stdin → stdout, no temp files
```

**SVG (vector) — export / high-DPI / future inline scaling.** `--ppi` is irrelevant (vector):

```bash
typst compile --format svg - - < snippet.typ > out.svg
```

Note on multi-page output: SVG (like PNG) emits **one file per page**, and the `.svg` extension / `--format svg` selects it correctly. A plain `out.svg` only works because our snippets crop to a **single page** (`page: auto`, §4.2). For any document that renders to more than one page the output path **must** contain a page-number template — `{p}`, `{0p}` (zero-padded), or `{t}` (page count), e.g. `page-{0p}.svg` — or compilation fails. memento's math snippets are single-page by construction, so the template is not needed here; the caveat matters only if we ever compile a multi-page Typst document.

Typst's SVG **embeds glyph outlines rather than selectable text** — the math in the SVG "cannot be extracted automatically, for example by copy/paste or a screen reader." That is exactly why memento keeps the original source as alt text (§4.7) regardless of output format: the rendered artifact is never the accessible representation.

**Choosing `--ppi` from cell metrics** so math is the same visual size as the text around it. A Typst length of `X pt` renders to `X · ppi/72` pixels. We fix the template text size and solve for the `ppi` that maps one em onto the terminal's font pixel height:

```go
// One em of Typst text should land on the terminal's glyph pixel height, so
// rendered math sits at the same scale as surrounding cells. HiDPI-safe:
// the cell pixel height already reflects the display's scale factor.
func pickPPI(cell CellMetrics, textSizePt float64) float64 {
    // cell.HeightPx from ioctl TIOCGWINSZ (ws_ypixel / rows).
    // ~0.82 aligns the em box with the visible glyph rather than full leading.
    targetPxPerEm := 0.82 * float64(cell.HeightPx)
    return targetPxPerEm * 72.0 / textSizePt
}
```

Cell pixel size comes from `TIOCGWINSZ` (`ws_xpixel`/`ws_ypixel` divided by cols/rows). Some terminals report zero pixels there; fall back to the Kitty/`CSI 14 t` size query, else a sane default (~8×17). Because `ws_ypixel` is in physical pixels, Retina/HiDPI displays automatically drive a higher `ppi` and a crisper raster — no special-casing.

`--font-path` points Typst at a bundled math font (New Computer Modern Math ships with Typst; pin it so cache keys are stable across machines). `--root` is only needed if a snippet imports packages or files; MVP restricts authoring to built-in math, so a package cache / `--root` is a later concern.

### 4.4 Terminal transport chain

Start with **display/block math only.** Inline math sharing a text baseline is deliberately deferred — it forces hard problems with baseline alignment, row height, scrolling, and cursor interaction. A block image placed on its own rows sidesteps all of them.

The transport is a capability ladder, tried best-first and detected at startup:

| Tier | Protocol | Detect via | Payload | Fidelity |
| --- | --- | --- | --- | --- |
| 1 | **Kitty graphics** | `TERM=xterm-kitty`, `KITTY_WINDOW_ID`, Ghostty; or a graphics query | PNG, `f=100`, base64, chunked | Pixel-perfect |
| 2 | **iTerm2 inline** | `TERM_PROGRAM=iTerm.app`/WezTerm | OSC 1337 `File=…:<base64>` | Pixel-perfect |
| 3 | **Sixel** | DA1 (`CSI c`) reports attribute `4` | Quantized palette raster | Good, ≤256 colors |
| 4 | **Unicode/ASCII** | always available | half-block/braille downscale | Rough approximation |
| 5 | **Raw source** | always available | the `.typ`/TeX text itself | Text, always correct |

**Tier 1 — Kitty graphics protocol.** Images travel in an APC escape: `<ESC>_G<control keys>;<base64 payload><ESC>\`. We transmit PNG with `f=100` (PNG; the terminal auto-detects dimensions). The pixel data is base64-encoded **first**, then split into chunks of **at most 4096 bytes measured on the base64-encoded data** (not the raw image bytes). Two mandatory chunking rules apply: **every chunk except the last must be a multiple of 4 bytes**, and each non-final chunk is marked `m=1` with the final chunk `m=0`. The **full control keys** (`f`, `s`, `v`, `a`, `z`, …) travel **only on the first chunk**; subsequent chunks carry only `m` (and optionally `q`). `a=T` means transmit-and-display in one shot. For an image drawn beneath a card border or overlay, `z` sets the z-index and **negative `z` renders beneath text**; `C=1` suppresses the automatic cursor move after placement. Large payloads can be `o=z` (zlib) compressed, and for very large artifacts the `t` medium can switch from direct (`t=d`) to a temp file (`t=t`) or shared memory (`t=s`) instead of inlining megabytes of base64. Ghostty implements this protocol, so it and Kitty are the first-class targets named in the SEED.

**Tier 2 — iTerm2 inline images.** `<ESC>]1337;File=inline=1;width=<n>;height=<n>;preserveAspectRatio=1:<base64><BEL>`. `width`/`height` accept cells, pixels, percentages, or `auto`, so the same PNG we built for Kitty is reused; only the envelope differs.

**Tier 3 — Sixel.** A DCS sixel stream for terminals that answer the `CSI c` (DA1) query with attribute `4`. Lower color fidelity (palette-quantized) but still a real image; the same PNG is transcoded to sixel.

**Tiers 4–5 — graceful text degradation.** With no image protocol, downscale the raster to half-block/braille cells, or — the always-correct floor — pretty-print the original math source inline. Tier 5 is also the universal alt text (§4.7): the source is *always* attached, so even a perfect Kitty render carries its text twin for copy/search/export.

### 4.5 Go integration

The renderer is an interface with two implementations behind it (Typst subprocess now, `typst-renderd` helper later) plus the sibling TeX adapter — all producing the same `Artifact`:

```go
package mathrender

type Dialect int
const (
    DialectTypst Dialect = iota
    DialectTeX            // imported Anki notes — never translated to Typst
)

type Format int
const (
    FormatPNG Format = iota // raster, terminal hot path
    FormatSVG               // vector, export / high-DPI
)

// Request holds everything that determines the pixels — and therefore
// everything that feeds the cache key (§4.6).
type Request struct {
    Dialect  Dialect
    Source   string      // exact author source; preserved verbatim
    Theme    Theme       // page fill + glyph ink
    Cell     CellMetrics // terminal cell px (HiDPI-aware)
    WidthPx  int         // available columns × cell width — line-break budget
    Format   Format
}

// Artifact is protocol-agnostic; the transport layer (§4.4) frames it.
type Artifact struct {
    Format         Format
    Data           []byte // PNG bytes or SVG text
    WidthPx, HeightPx int
    Cols, Rows     int    // terminal cells the image occupies
    Source         string // pass-through alt text (§4.7)
}

type Renderer interface {
    // Render compiles synchronously; called by the cache-fill worker,
    // never on the Bubble Tea update goroutine.
    Render(ctx context.Context, req Request) (Artifact, error)
}
```

The subprocess implementation wraps `exec.CommandContext`, pipes the templated `.typ` to stdin, reads the artifact from stdout, and honors a context deadline:

```go
func (r *typstCLI) Render(ctx context.Context, req Request) (Artifact, error) {
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()

    src := renderTemplate(req)          // §4.2 wrapper substitution
    args := []string{"compile", "--format", formatFlag(req.Format)}
    if req.Format == FormatPNG {
        args = append(args, "--ppi", strconv.FormatFloat(
            pickPPI(req.Cell, textSizePt), 'f', 0, 64))
    }
    args = append(args, "--font-path", r.fontDir, "-", "-")

    cmd := exec.CommandContext(ctx, r.bin, args...)
    cmd.Stdin = strings.NewReader(src)
    var out, errb bytes.Buffer
    cmd.Stdout, cmd.Stderr = &out, &errb
    if err := cmd.Run(); err != nil {
        return Artifact{Source: req.Source}, fmt.Errorf("typst: %s: %w", errb.String(), err)
    }
    return decodeArtifact(out.Bytes(), req)
}
```

**Async, never blocking input.** Compilation happens off the Bubble Tea update loop, wrapped as a `tea.Cmd` that emits a `mathReadyMsg` (or `mathErrMsg`) when done — the SEED's motion/focus discipline demands input never stall on a compile:

```go
func renderCmd(rd Renderer, cache *Cache, req Request) tea.Cmd {
    return func() tea.Msg {
        if a, ok := cache.Get(req); ok {
            return mathReadyMsg{req: req, art: a}
        }
        a, err := rd.Render(context.Background(), req)
        if err != nil {
            return mathErrMsg{req: req, err: err} // → source fallback (§4.7)
        }
        cache.Put(req, a)
        return mathReadyMsg{req: req, art: a}
    }
}
```

**Prefetch.** When a review session starts, dispatch `renderCmd` for the current card *and the next N queue entries* (Yazi's async-preview pattern). By the time the user presses `space` to flip, the answer's formula is already a warm cache hit — the signature reveal moment feels instant.

**Later: `typst-renderd`.** Only once profiling shows process-startup cost is material, replace the per-render `exec` with one long-lived helper that owns the compiler and speaks length-prefixed JSON/MessagePack over stdin/stdout. It slots behind the same `Renderer` interface — zero churn above the adapter, and the compiler still never enters `core`/`store`/scheduler.

### 4.6 Artifact cache

Cache key: `hash(dialect + source + compiler_version + fonts + theme + render_width + scale)`. On disk under `$XDG_CACHE_HOME/memento/math/<hash>.<ext>`; in-memory LRU in front. Eviction is LRU by access time with a total-size cap (evict oldest until under budget); the on-disk tier survives restarts so warm decks re-open instantly.

Every key component is load-bearing — drop one and you serve a wrong or stale image:

| Component | Why it must be in the key |
| --- | --- |
| **dialect** | The *same source string* renders differently under Typst vs TeX. Without it, a Typst snippet and an identical-looking TeX snippet collide. |
| **source** | The formula itself. |
| **compiler_version** | Upgrading `typst` can change glyph shapes and metrics. A stale entry would show the *old* rendering after an upgrade. |
| **fonts** | Math glyphs depend on the resolved font (New Computer Modern Math). A different/updated font → different pixels. Fingerprint the font files, not just names. |
| **theme** | Glyph ink is baked into the raster (§4.2). A dark-theme image handed to a light card is unreadable. |
| **render_width** | Available column width sets the line-break budget for long display math; the same source wraps differently at 40 vs 120 columns, producing different pixels. |
| **scale** | The `ppi` derived from cell metrics (§4.3). HiDPI vs standard, or a different terminal font size, yields a different-resolution raster. |

The TeX dialect factors this same key across two stages (SVG compile, then PNG raster); see §5.

### 4.7 Accessibility & UX

**Source is always the alt text.** Because Typst SVG embeds glyph outlines (no selectable text) and PNG is opaque pixels, the rendered artifact is *never* the accessible form. memento carries the original `.typ`/TeX source alongside every artifact (`Artifact.Source`) so users always retain copy, search, screen-reader access, and export — even when the visible form is a flawless image. This is also the reason the transport chain's floor (Tier 5) is "raw source": the text twin already exists, so degrading to it is free.

**Theme-aware ink, transparent page.** The page is always `fill: none`; only glyph color flips between light and dark terminals (§4.2). memento never paints a full-screen background behind math — it respects the terminal background exactly as the SEED's visual language demands, and the transparent PNG lets that background show through around the formula.

**Error surface, never a blank.** A compile failure (`mathErrMsg`) resolves to the pretty-printed source plus a dim, one-line diagnostic (e.g. `⚠ typst: unexpected end of block`) rather than an empty card or a crash — the child-process isolation from §4.1 guarantees a bad formula degrades to readable text instead of taking down the session. Same path serves the "math-fallback" state named in the SEED's screen list.

**The signature moment.** On a math card the question sits calm and centered as a crisp Typst render; `space` flips; the answer's formula fades in from a *warm-cached* artifact (prefetched in §4.5), with the four grade pills and their next-interval previews beneath. The rendering pipeline exists to make exactly this interaction feel flawless — it is the demo.

---

## 5. TeX / MathJax dialect (Anki-compatible math)

Priority 1 in the SEED is display math rendered beautifully — and half of that math arrives as imported Anki content authored in **MathJax/TeX**, not Typst. TeX is therefore a **first-class dialect**, not a compatibility shim: it flows through the *same* render adapter, produces the *same* transparent-image artifact, hits the *same* cache, and rides the *same* Kitty→iTerm2→Sixel→text transport chain as Typst. The one inviolable rule from the SEED: **imported TeX source is preserved byte-for-byte and never silently translated to Typst.**

### 5.1 Three dialects, one artifact

Anki actually ships two math systems, so memento recognizes three dialects. All converge at the `Renderer` boundary; everything above it is dialect-agnostic.

| Dialect | Delimiters | Provenance | Engine |
|---|---|---|---|
| `Typst` | `$…$` / `$ … $` (note tagged typst) | native memento notes | `typst compile` subprocess |
| `TeX` (MathJax) | `\(…\)`, `\[…\]`, `$…$` (note tagged tex) | Anki built-in math | MathJax → SVG |
| `LaTeX` (legacy) | `[latex]…[/latex]`, `[$]…[/$]`, `[$$]…[/$$]` | Anki legacy LaTeX fields | tectonic + dvisvgm |

The `Typst` and `TeX` rows both accept a bare `$…$`. That collision is exactly why a **dialect tag is mandatory, not optional** (§5.4): the same delimiter means different math depending on the note's provenance.

### 5.2 Terminal rendering path for TeX

The MathJax dialect dominates imported content, so its engine choice sets the tone. "Lightest correct path" turns on what *correct* means: fidelity to **what Anki showed the user**, which was rendered by MathJax — not by a real LaTeX engine.

| Path | Fidelity to Anki | Weight / distribution | Output | Verdict |
|---|---|---|---|---|
| **MathJax → SVG** (`mathjax-full` `tex2svg`, headless liteDOM) | **Exact** — same engine, same macro subset, same fonts/spacing Anki used | JS runtime; but bundleable to one self-contained binary (`bun build --compile` / `deno compile`) or embeddable pure-Go via `goja` | self-contained SVG, transparent, font paths embedded (no font deps) | **Recommended for the `TeX` dialect** |
| **tectonic → XDV → dvisvgm** | Diverges — real LaTeX renders Computer Modern and a *different* macro/package model than MathJax; accepts/rejects different input | Heavy: large engine binary + on-demand package cache + dvisvgm; slow cold start | SVG with font outlines | **Only for the `LaTeX` legacy dialect**, where a real TeX engine is genuinely required |

**Recommendation.** Render the `TeX` dialect with **MathJax → SVG**, because it is the *only* path that reproduces what the user saw in Anki. Do **not** route MathJax content through tectonic — a full LaTeX engine is heavier *and* less faithful for this content (wrong fonts, different macro semantics). Reserve tectonic+dvisvgm strictly for the smaller `[latex]` legacy tail, gated behind opt-in and graceful degradation to source text when the engine is absent.

**Delivery, staged to preserve single-binary distribution** (Go's key strength per Report 2):

- **v1** — `memento-mathjax`, a MathJax `tex2svg` script compiled to one self-contained executable, invoked as a **subprocess** exactly like `typst` (honoring the SEED's "subprocess, not FFI" boundary). No system Node required.
- **later** — embed MathJax in-process via `goja` (pure Go, no cgo) once the `mathjax-full` bundle is transpiled to an ES-compatible single file, yielding a true single binary. Both implementations sit behind the same `Renderer` and emit identical SVG, so the swap touches nothing above the adapter.

Do not raster inline math first — start with **display/block** math (baseline, row-height, and scroll interactions for inline images are hard). The SEED's signature moment is a centered block formula; that is the correct first target.

### 5.3 Shared Renderer / adapter interface

Dialects converge here. `Typst`, `TeX`, and `LaTeX` each implement `Renderer`; the cache, rasterizer, and transport are written once and never learn which dialect produced a fragment.

```go
package render

type Dialect int
const (
    DialectTypst Dialect = iota
    DialectTeX   // MathJax: \(…\), \[…\], $…$
    DialectLaTeX // legacy Anki: [latex], [$], [$$]
)

// MathReq is one math fragment to compile. Source is preserved verbatim.
type MathReq struct {
    Dialect Dialect
    Source  string  // exact note bytes; also becomes AltText
    Display bool    // block vs inline
    Theme   Theme   // fg color, transparent bg — never a full background
}

// Artifact is the compiled, transport-neutral master (vector SVG).
type Artifact struct {
    SVG      []byte // transparent, theme-colored, self-contained
    WidthEx  float64
    HeightEx float64
    Baseline float64 // ex from top to baseline, for future inline alignment
    AltText  string  // == MathReq.Source: copy, search, export, final fallback
}

// Renderer compiles ONE dialect. One implementation per dialect.
type Renderer interface {
    Dialect() Dialect
    Version() string // engine id + compiler version -> part of the cache key
    Render(ctx context.Context, r MathReq) (Artifact, error)
}
```

The dispatcher owns the parts that must be identical across dialects:

```go
type Engine struct {
    renderers map[Dialect]Renderer
    compileC  ArtifactCache // key -> SVG   (dialect + source + version + theme)
    rasterC   RasterCache   // svgHash + pxPerEm -> transparent PNG
    transport Transport     // Kitty → iTerm2 → Sixel → Unicode → AltText
}
```

**Two-stage cache.** The canonical artifact is **SVG** (resolution-independent, transparent, theme-colored). Kitty/iTerm2/Sixel transport **raster**, so SVG is rasterized to a transparent RGBA PNG per display scale. Split the cache accordingly so a font-size change re-rasterizes without recompiling:

```
compile key = hash(dialect, source, renderer.Version(), theme)          -> SVG
raster  key = hash(svg, pxPerEm)                                        -> PNG (Kitty)
```

This is §4.6's cache key, factored across the two stages (`compiler_version` = `Version()`; `render_width`/`scale` = `pxPerEm`, a raster-stage concern). Because both stages key on `dialect + source`, a Typst fragment and a TeX fragment never collide, and each is compiled by its own engine yet cached, rasterized, placed, and (on a dumb terminal) fallen back to source through one shared path. `AltText == Source` guarantees copy, search, export, and the final text fallback all show the original math verbatim — for both dialects.

### 5.4 Dialect tag on cards

Dialect is a **rendering concern, so it stays out of `srs`** — the pure `(card, grade, now) → card` module keeps no renderer state (SEED constraint). The tag lives on the **note/field content model** in the store layer:

- `notes.math_dialect ∈ {typst, tex, latex}`, defaulted **by provenance**: native notes → `typst`; Anki-imported notes → `tex` (with `[latex]` fragments detected and routed to `latex`).
- The immutable **import metadata** records the original dialect and source permanently, alongside the preserved Anki scheduling fields and revlog.

The tag is what disambiguates the `$…$` collision: inside a `typst` note `$x^2$` is Typst; inside a `tex` note it is MathJax. The content scanner reads the note's tag, selects the delimiter grammar, and routes each fragment to the matching `Renderer`. A note may override per-fragment (e.g. a mostly-Typst note quoting one imported TeX proof), but the note-level tag is the default and the collision-breaker.

### 5.5 Migration: opt-in TeX → Typst, never auto

The SEED forbids silent translation, and for good reason: MathJax and Typst differ in fonts, spacing, macro availability, and package model — auto-conversion would change how a formula renders and could break a deck. So:

- **Default forever:** TeX renders as TeX. Nothing is rewritten on import.
- **Opt-in only:** a command-palette action *"Convert math to Typst"* runs a best-effort transpile over selected notes/deck. It writes a **new** Typst field and flips the dialect tag **only on user acceptance** (per-note or bulk-reviewed), never in place.
- **Reversible + auditable:** the original TeX survives in immutable import metadata; converted notes carry provenance `converted:tex→typst@<tool-version>`. Revert = drop the converted field and fall back to the preserved TeX. Conversion is explicitly lossy/best-effort and diffable before accept.

This keeps imported Anki decks rendering exactly as they did in Anki, while giving users a deliberate, reversible on-ramp to Typst's nicer authoring — the SEED's stated split ("new cards author Typst; imported cards keep TeX") without ever destroying the imported source.

---

## 6. Data model, scheduler & scope

### 6.1 Domain model

memento's store mirrors Anki's *feature shape* without copying its storage format. Ten entities carry the whole product; the split between them is governed by one rule that falls straight out of Anki's note→template→card model:

> **Notes own content; cards own scheduling state.** A note is the durable, editable fact. A card is one scheduled view of that fact. Editing a note never touches a card's interval; grading a card never touches note content. Cards are *never* the sole source of truth — they can always be regenerated from `(note, template_variant)`.

The current prototype violates this on purpose: `srs.Card` embeds `Front`/`Back` (content) directly for convenience (`data.go`, `srs.go`). The v1 refactor strips content out of `srs.Card`, leaving pure scheduling state, and joins `card.note_id → note` at render time (§6.3).

```mermaid
erDiagram
  DECKS ||--o{ CARDS : contains
  PRESETS ||--o{ DECKS : configures
  NOTE_TYPES ||--o{ TEMPLATE_VARIANTS : defines
  NOTE_TYPES ||--o{ NOTES : "typed by"
  NOTES ||--o{ CARDS : generates
  TEMPLATE_VARIANTS ||--o{ CARDS : "renders via"
  CARDS ||--o{ REVIEW_LOG : logs
  NOTES }o--o{ MEDIA : references
  IMPORT_JOBS ||--o{ NOTES : "produced (immutable meta)"
  SYNC_STATE ||--o{ CARDS : "revisions"
  SYNC_STATE ||--o{ NOTES : "revisions"
```

| Entity | Owns | Key fields | Notes |
|---|---|---|---|
| `decks` | grouping + display counts | `id, name, parent_id, preset_id` | Nested via `parent_id` (e.g. `Japanese::N5`). MVP renders the tree; deep filtered decks are post-MVP. |
| `presets` | deck-options / scheduling knobs | `id, name, queue_policy(json)` | Serialized `QueuePolicy` (§6.3). Ship one default preset; multiple presets later. |
| `note_types` | field schema + which variants exist | `id, name, kind(basic\|basic_reverse\|cloze), fields(json), math_dialect` | `math_dialect ∈ {typst, tex}` — Typst default for new notes, TeX for imports; never auto-translated. |
| `template_variants` | one card recipe | `id, note_type_id, ord, name, front_tmpl, back_tmpl` | Field-replacement templates (§6.2). Basic → 1, Basic+reverse → 2, cloze → N (per cloze index). |
| `notes` | **content** | `id, note_type_id, fields(json), tags, guid, mod, csum` | The editable fact. `guid`/`csum` support dedup + sync. |
| `cards` | **scheduling state** | `id, note_id, deck_id, template_ord, state, ef, stability, difficulty, interval, step, reps, lapses, last_review, due, fuzz_seed, import_meta(json, immutable)` | Superset of today's `srs.Card` minus content. `import_meta` is write-once (§6.4). |
| `review_log` | grade history (behavioral) | `id, card_id, ts, grade, state_before, ivl_before, ivl_after, ef/stab_before/after, elapsed, scheduler_id, fuzz_applied` | Append-only. Drives FSRS optimization + stats. Sensitive at rest (§6.5). |
| `media` | binary assets as files | `id, filename, csum, bytes, refcount` | Rows are metadata; bytes live on disk (§6.5). Orphan/missing detection like Anki's media check. |
| `sync_state` | per-entity revision / op-log | `entity, entity_id, usn, deleted, op_log` | Local-authoritative; enables later merge sync. Present in schema from day one, unused until sync ships. |
| `import_jobs` | provenance of an import run | `id, source, mode, started, finished, stats(json)` | Ties imported notes/cards back to their `.apkg`/CSV origin and the mode used. |

### 6.2 Note types & templates

Three note types cover credible "Anki-like" scope:

| `kind` | Cards per note | Generation rule |
|---|---|---|
| `basic` | 1 | single `front → back` variant |
| `basic_reverse` | 2 | forward + reverse variants (`ord 0`, `ord 1`) |
| `cloze` | N | one card per distinct cloze index `c1…cN` in the fields |

**Field replacement** is `{{FieldName}}` substitution into the `front_tmpl`/`back_tmpl` of a `template_variant`. **Cloze** uses `{{c1::text::hint}}` markers; card `ord = N` reveals `cN` and shows the rest as context.

The terminal template language is a deliberate **subset**, not a browser:

- `front` / `back` sections
- field replacement (`{{Field}}`)
- cloze markers (`{{cN::…}}`)
- simple style tokens only: emphasis, alignment hint, spacing, color-class name (mapped to the palette in the SEED — no arbitrary hex)

Explicitly **out of scope: full HTML/CSS.** Bubble Tea / Lip Gloss expose terminal layout primitives, not a DOM; a browser rendering engine is a second product problem bolted onto a study app. Math is the one rich exception and is owned by §4/§5: a field flagged `math_dialect` compiles through the Typst/TeX adapter to a Kitty-graphics image, with the original source preserved verbatim as alt text.

### 6.3 Scheduler

#### 6.3a Current — SM-2-lite (`srs/srs.go`, ships today)

Pure `(card, grade, now) → card`. No I/O, no TUI, no renderer deps. This is the keepable core and survives every rewrite above it.

Constants: learning steps `1m → 10m → 1d`; `startEF 2.5`, `floorEF 1.3`; `minReviewIv 1d`; new-card Easy graduates at `4d`; lapse relearn `10m`.

| From state | Again (1) | Hard (2) | Good (3) | Easy (4) |
|---|---|---|---|---|
| **New / Learning** | → Learning, step 0, `1m` | advance one step; graduate at last (`1d`) | advance one step; graduate at last (`1d`) | → Review, `4d` |
| **Review** | Lapses++, → Learning, `10m`, EF −0.2 | `max(1d, ivl×1.2)`, EF −0.15 | `max(1d, ivl×EF)` | `max(1d, ivl×EF×1.3)`, EF +0.15 |

`EF` is floored at `1.3` after every update. `Preview` runs all four grades without mutation to render the interval pills. Session assembly (`NewSession`) currently takes a bare `maxNew int` and orders *due review/learning first, then new up to cap*; `Again` requeues the card ~3 slots later rather than dropping it.

#### 6.3b Target — FSRS-class behind a `QueuePolicy`

The path forward keeps `srs` pure and swaps the algorithm behind an interface, while pacing (new/day, ordering, fuzz) moves *out* of the algorithm into policy. Per the M0 ruling: the "1-per-10 / new-per-day" default is acceptable but must live in `QueuePolicy`, **never encoded inside FSRS**.

```go
// Scheduler is swappable: SM2Lite today, FSRS later. Still pure.
type Scheduler interface {
    Apply(c Card, g Grade, now time.Time) (Card, ReviewEvent)
    Preview(c Card, now time.Time) [4]time.Duration
}

// Card gains FSRS fields; SM-2 fields stay for the SM2Lite path.
type Card struct {
    ID, NoteID, Variant int64
    State               State         // + StateRelearning
    EF                  float64       // SM-2-lite
    Stability           float64       // FSRS S (0 until first FSRS grade)
    Difficulty          float64       // FSRS D
    Interval            time.Duration
    Step, Reps, Lapses  int
    LastReview          time.Time     // FSRS needs elapsed days
    Due                 time.Time
    FuzzSeed            int64         // persisted; 0 ⇒ no fuzz (tests)
}

// QueuePolicy governs session assembly — not card math.
type QueuePolicy struct {
    NewPerDay        int             // pacing lives here, never in FSRS
    MaxReviewsPerDay int
    DesiredRetention float64         // FSRS target, e.g. 0.90
    LearningSteps    []time.Duration
    NewCardOrder     NewOrder        // sequential | random
    Fuzz             bool            // seeded; false in tests
}

// ReviewEvent is what the store writes to review_log — keeps srs pure
// while letting the store log without recomputing.
type ReviewEvent struct {
    Grade                       Grade
    StateBefore                 State
    IvlBefore, IvlAfter         time.Duration
    SchedulerID                 string  // "sm2lite" | "fsrs-v5"
    FuzzApplied                 time.Duration
}

func NewSession(cards []Card, now time.Time, p QueuePolicy) Session
```

Notes on the seams:

- **`Apply` returns `(Card, ReviewEvent)`** so the store can append a `review_log` row (and FSRS can later re-optimize on real history) without the scheduler ever touching the DB.
- **Fuzz is seeded and persisted, disabled in tests.** A process-global RNG is not replay-safe; the chosen fuzz is recorded per card (`fuzz_seed`) / per review op (`ReviewEvent.FuzzApplied`) so a re-run reproduces the same due date.
- **`DesiredRetention`** is an FSRS input, meaningless to SM2Lite — it lives in policy, ignored by the SM-2 path.
- Swapping schedulers is a preset choice; both implementations satisfy `Scheduler`, and `review_log.scheduler_id` records which one made each decision.

### 6.4 Import modes

Anki import must **never destroy state**. Three modes, default `preserve`:

| Mode | Behavior | When |
|---|---|---|
| `preserve` *(default)* | Copy Anki's scheduling fields + revlog verbatim into `cards.import_meta` (immutable) and adopt them as the live state. | Always safe; the default. |
| `replay` | Reset cards, then re-apply the imported revlog through memento's scheduler to derive fresh state. | Only when the user *wants* memento's algorithm to own history. |
| `fresh` | Discard all imported scheduling; every card starts `New`. | Re-learning a deck from zero. |

`import_meta` is **write-once**: the original ease/interval/due/reps/lapses and the raw revlog are frozen there regardless of mode, so `preserve` and `replay` can always be re-derived and a bad import is reversible.

**Why `replay` cannot be the default (it can't reliably reconstruct state):** replaying a revlog through a *different* scheduler does not yield Anki's numbers. It diverges on —

- scheduler-version differences (Anki SM-2 vs memento SM-2-lite vs FSRS),
- fuzz (Anki's randomization isn't in the log),
- manual reschedules / "set due date" actions that never appear as reviews,
- missing or truncated history,
- changed deck parameters (steps, ease, retention) between then and now.

So `replay` is offered explicitly, `preserve` is the safe default, and the immutable metadata guarantees no import is lossy.

### 6.5 Persistence

- **SQLite, local-first, single file.** The whole schema in §6.1 is one embedded DB; the review loop is fully local so it stays instant and offline. **Optional SQLCipher** for encrypted-at-rest storage when device theft is in scope — review logs are behavioral data and media can leak more than card text, so both warrant encryption when enabled.
- **Media as files on disk**, not blobs in the DB; `media` rows hold `filename + checksum + refcount` for orphan/missing detection. Cards reference by filename in fields.
- **Op-log / per-entity revision for later sync.** `sync_state` (with `usn`, `deleted`, `op_log`) is in the schema from day one but dormant. The design keeps a **local authoritative store** and records per-entity revisions for `notes`, `cards`, `decks`, `media`, `review_log`, enabling a later one-way bootstrap + incremental merge (Anki-shaped sync) — without a server on day one. Crash safety rides on SQLite transactions (mid-review crash, interrupted import).

### 6.6 MVP scope

Adapted from Research Report 2's parity table to memento's priorities — the one deliberate deviation is that **Typst display-math rendering is IN the MVP** (it's the make-or-break feature, per the SEED), whereas the generic Anki-parity plan would defer rich rendering.

| Feature | In MVP? | Effort |
|---|---|---|
| Deck CRUD, nested list, due/new/total counts | Yes | Low |
| Basic + Basic-reverse note types | Yes | Low |
| Cloze note type | Yes | Medium |
| Review loop: Again/Hard/Good/Easy, interval preview pills | Yes | Medium |
| SM-2-lite scheduler + `review_log` (ships today) | Yes | Done |
| `Scheduler` interface + `QueuePolicy` seam (SM-2-lite behind it) | Yes | Medium |
| Field-replacement templates + style-token subset | Yes | Medium |
| **Typst display-math → Kitty image (priority 1)** | **Yes** | High |
| TeX/MathJax dialect preserved for imports (no translation) | Yes | Medium |
| SQLite persistence (in-memory today) | Yes | Medium |
| Local media attach/reference, open externally | Yes | Medium |
| CSV/TSV import + export | Yes | Low |
| JSON full-backup export/import | Yes | Low |
| Command palette + fuzzy search | Yes | Medium |
| FSRS scheduler (behind the interface) | Later (soon) | High |
| `.apkg` import/export (with `preserve`/`replay`/`fresh` modes) | Later (soon after MVP) | High |
| SQLCipher encrypted store | Later | Low–Med |
| `.colpkg` collection import/export | Later | High |
| Sync server (metadata) + media sync | Later (design now) | High |
| Advanced browser, filtered decks, plugins, AI generation | Later | Med–High |

**Bottom line:** ship a fast local reviewer on the existing pure `srs` core, add SQLite + the note/card split, and land Typst math in the same MVP. Keep memento faithful to Anki's *data model and scheduler*, not its browser rendering model.

Files grounding this section: [`srs/srs.go`](../srs/srs.go) (current pure SM-2-lite core), [`data.go`](../data.go) (flat prototype `Deck`/`srs.Card`, content embedded — v1 splits it out), [`main.go`](../main.go) (session wiring the `QueuePolicy` refactor replaces), [`SPEC.md`](../SPEC.md) (v0 prototype contract).

---

## 7. Design system (summary)

Full reference: **[`docs/DESIGN.md`](./DESIGN.md)**. That document is canonical for tokens, components, motion, focus, states, and all six screens; the Figma and Claude Design explorations mirror it. This is the digest.

memento is a *calm instrument*. The terminal background is the paper; the ink is a narrow, disciplined palette of accents over three greys. **One hero per screen**, motion is felt but never watched, and the make-or-break moment — a rendered formula fading in on the answer side — is engineered as the centerpiece.

**Principles.** Calm over dense · one hero per screen · respect the terminal (never paint full-screen backgrounds) · keyboard-first · legible-first · motion serves meaning · async never blocks, source is never destroyed.

**Color.** One palette, two adaptations — *accents stay, greys/neutrals flip*.

| Token | Dark | Light | Role |
|---|---|---|---|
| `accent` | `#FF5FAF` | `#FF5FAF` | brand, focus, hero (Charm hot pink) |
| `accent2` | `#A550DF` | `#A550DF` | palette mode, correct (electric violet) |
| `text` / `dim` / `dimmer` | `#EDEAF5` / `#8B85A0` / `#2A2438` | `#221B2B` / `#6E667F` / `#C9C2D6` | reading / labels / separators |
| grade ramp | Again `#FF5FAF` · Hard `#8B85A0` · Good `#A550DF` · Easy `#00E5C0` | (same) | temperature ramp hot→cool |
| `success` / `warning` | `#ECFD65` / `#E0A458` | (same) | reward pop (streak) / soft caution |

The palette is **Charm Native** — Charm's own family (hot pink, electric violet, aqua, acid lime), deliberately off the Lip Gloss example purple `#7D56F4`, which every code model reaches for and which therefore reads as a template rather than a choice. The grade ramp is a hue journey (pink = attention/again/error *and* the brand hue; violet = correct), which is why `error` and `grade-again` reuse `accent` while `grade-good` reuses `accent2`; acid lime stays off the ramp and is spent only on reward moments (session complete, streak). These values live in [`theme/theme.go`](../theme/theme.go) as `lipgloss.AdaptiveColor` tokens, and every view in `ui.go` reads them rather than declaring its own color literal, so light terminals render correctly too. See [`docs/DESIGN.md`](./DESIGN.md).

**Hierarchy without font size.** Five levers — weight, brightness, hue, whitespace, enclosure — combined into a fixed emphasis ladder (`hero`, `wordmark`, `title`, `body`, `label`, `meta`, `ghost`, `state`). Full-strength emphasis (bold + accent) is spent on exactly one element per screen; section titles use bold-neutral so purple stays special.

**Spacing.** Unit = one terminal cell; named scale `s0…s4`. Reading measure capped at `min(availWidth·⅔, 72)` cells. Responsive breakpoints: `<60` narrow (Zen only, pills stack), `60–100` standard, `>100` wide; height floor at `<12` rows shows `terminal too small · needs ≥ 40×12`.

**Motion.** Only three events animate — reveal, progress, transition — via `harmonica` springs, ≤150ms perceived, ease-out, always interruptible, honoring reduce-motion. Never per-keystroke in lists; never blocks input.

**Focus & modes.** One focus owner draws the accent border; `esc` always pops outward one level. The status bar always shows the current mode chip and the keys valid in that mode (the Zellij lesson).

**The math image zone** (highest-priority component) reserves a `cols × rows` cell box, composites the raster over it (preferring Kitty Unicode placeholders so the image scrolls with text), and degrades through Kitty → iTerm2 → Sixel → Unicode → labeled source box — with identical geometry so nothing jumps.

---

## 8. Interface mockups

Full set (six screens with rationale) lives in **[`docs/DESIGN.md`](./DESIGN.md#interface-mockups)**. The chosen direction is **Calm-Zen as the canonical host**, with two grafts: **Cockpit's telemetry** demoted to a `v`-controlled density dial (spine → rail → footer) and **Editorial's typography** (small-caps labels, hairline rules, dot-leaders, figure caption) as the shared card-body/label system. The two most load-bearing screens:

**Review — question (Zen):**

```text
  memento · Calculus I                                    04·14  ◷ 6 due
  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈  ▓▓▓▓▓▓▓░░░░░░░  4/14  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈

              ╭──────────────────────────────────────────╮
              │                                          │
              │     Differentiate   f(x) = sin(x²)       │       ← prompt, text weight; card is focused
              │                                          │          (accent-purple border = live)
              ╰──────────────────────────────────────────╯
                     state rev · ef 2.36 · ivl 12d               ← folded telemetry spine (dim)

                    ─────  SPACE  TO  TURN  ─────                 ← the fold (dim small-caps label)

  space flip · 1–4 grade · v layout · / find · : palette · q quit
```

**Review — answer · the math hero (Zen):**

```text
  memento · Calculus I                                    04·14  ◷ 6 due
  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈  ▓▓▓▓▓▓▓░░░░░░░  4/14  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈

     Differentiate  f(x) = sin(x²)                              ← question, dimmed to a caption
     ──────────────────────  ANSWER  ──────────────────────           the fold resolved (purple hairline)
    ╭──────────────────────────────────────────────────────────╮
    │     ┌┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┐     │
    │          [ Kitty graphics: rendered Typst PNG ]          │   ← RESERVED IMAGE ZONE — fades in,
    │                    2x · cos(x²)                          │      transparent raster, sharp on your bg
    │     └┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┘     │
    │                    typst · display                       │   ← figure caption (dim)
    │     $ (d)/(d x) sin(x^2) = 2x dot cos(x^2) $             │   ← SOURCE FALLBACK (dimmer, alt-text)
    ╰──────────────────────────────────────────────────────────╯
                 state rev · ef 2.36 · ivl 12d ⇒ 28d                ← spine previews the Good delta (dim)

   ╭─ 1 Again ─╮   ╭─ 2 Hard ─╮   ╭─ 3 Good ─╮   ╭─ 4 Easy ─╮
   │    10m    │   │    14d   │   │    28d   │   │    36d   │        ← next-interval preview, srs.Preview
   ╰───────────╯   ╰──────────╯   ╰──────────╯   ╰──────────╯
     Again #FF5FAF   Hard #8B85A0   Good #A550DF   Easy #00E5C0      ← pills border-hued by grade ramp

  space flip · 1–4 grade · v layout · / find · : palette · q quit
```

Intervals are live off `srs.Preview` for the card (`ef 2.36`, `ivl 12d`): Again→lapse `10m`, Hard `×1.2 → 14d`, Good `×EF → 28d`, Easy `×EF×1.3 → 36d`. `1–4` is armed the instant the answer mounts, even mid-fade. Fallback path (no graphics): the dashed band collapses in place to the `dimmer` Typst/TeX source as monospace — same layout, same pills, one rung down the transport chain (Kitty → iTerm2 → Sixel → Unicode → source).

---

## 9. Milestones & ADR

### Milestones

| Milestone | Scope | Exit criteria |
|---|---|---|
| **M0 — Prototype** *(done)* | Bubble Tea shell, three review variants (Zen/Cockpit/Ticker), pure SM-2-lite `srs`, in-memory decks, interval-preview pills. | `go run .` reviews a deck; state model validated. This is the current commit. |
| **M1 — Persistence + data model** | SQLite store; note/card split (strip content out of `srs.Card`); ten-entity schema (§6.1); `Scheduler` interface + `QueuePolicy` seam with SM-2-lite behind it; `review_log`; op-log dormant. | Decks/notes/cards/revlog persist across restarts; scheduler swap is a preset field; `srs` stays pure. |
| **M2 — Typst math MVP (block math)** | Typst subprocess adapter (§4.1–4.3); wrapper template; PNG hot path; artifact cache (§4.6); Kitty transport + reserved-box layout; async `tea.Cmd` + prefetch; source fallback. | The signature moment works on Ghostty/Kitty: block Typst formula renders on the answer side from a warm cache; bad formula degrades to source, never a crash. |
| **M3 — TeX dialect + fallbacks + cache** | `memento-mathjax` subprocess (MathJax→SVG); dialect tag on notes; two-stage cache (§5.3); full transport ladder iTerm2 → Sixel → Unicode → source; light/dark theme wiring. | Imported TeX renders faithfully (byte-preserved, never translated); every terminal tier degrades cleanly; theme-correct ink. |
| **Later** | FSRS behind the interface; `.apkg`/`.colpkg` import-export with `preserve`/`replay`/`fresh`; SQLCipher; metadata + media sync; AI-native seams (generate/refine/OCR/study). | Per §6.6; seams designed now, built later. |

### ADR stub

> **ADR-001 — Math dialects, compiler process boundary, artifact cache, terminal transport**
>
> **Status:** Accepted (v1 architecture).
>
> **Context.** Priority #1 is beautiful terminal math; content arrives in two authoring dialects (native Typst, imported Anki TeX/MathJax) plus a legacy LaTeX tail. memento is a Go/Bubble Tea TUI that must stay a single, cross-compilable binary with a pure `srs` core.
>
> **Decision.** (1) **Two first-class math dialects** (Typst, TeX) — plus a gated LaTeX legacy path — behind one `Renderer` interface; imported source is preserved byte-for-byte and **never** auto-translated (opt-in, reversible conversion only). (2) **Compiler process boundary**: Typst and MathJax run as `os/exec` subprocesses with context timeouts, never cgo/FFI; a later `typst-renderd` helper sits behind the same interface. The renderer never enters `core`/`store`/scheduler. (3) **Artifact cache** keyed on `dialect + source + compiler_version + fonts + theme + width + scale`, factored into a two-stage SVG-compile / PNG-raster split, mem-LRU over disk. (4) **Terminal transport** is a best-first ladder: Kitty → iTerm2 → Sixel → Unicode → raw source, with source always retained as alt text.
>
> **Consequences.** No Rust toolchain in `go build`; fault isolation and trivial timeouts; trivial compiler upgrades (bump the pinned binary, bump `compiler_version`); single-binary distribution preserved (subprocess helpers bundled). Cost: process-startup latency until `typst-renderd` lands, and a cache whose correctness depends on every key component being present.
>
> **Alternatives rejected.** Embedding Typst via cgo (toolchain/ABI/allocator pain, no fault isolation); routing MathJax content through a real LaTeX engine (heavier *and* less faithful to what Anki showed); auto-converting TeX → Typst on import (lossy, could break decks — offered as opt-in instead).

---

## 10. Open questions

1. **Cell-metrics fallback quality.** When `TIOCGWINSZ` reports zero pixels and `CSI 14 t` is unsupported, the `~8×17` default may mis-scale math on unusual fonts/DPIs. Do we need a one-time calibration probe, or is "fall back to source sooner" acceptable?
2. **Kitty Unicode placeholders vs absolute placement** across the target terminal set. Placeholders scroll/reflow with text but need terminal support; absolute placement (Yazi-style) is fragile under scroll. Which is the default on Ghostty vs Kitty vs WezTerm, and where must we detect and switch?
3. **`typst-renderd` trigger.** What measured per-render startup cost justifies building the persistent helper — and does prefetch (§4.5) make it unnecessary for the MVP card counts?
4. **MathJax delivery in v1.** Ship `memento-mathjax` as a bundled self-contained binary (extra artifact per platform) or defer TeX rendering to source-only fallback until the `goja` in-process path is ready? Trade-off: import fidelity now vs. single-binary purity now.
5. **Cloze card generation timing.** Generate cards eagerly on note save, or lazily from `(note, template_variant)` at session assembly? Affects `cards` row churn and the note→card regeneration invariant (§6.1).
6. **FSRS parameter provenance.** When `replay` re-derives state, which FSRS parameters apply — deck defaults, or optimized-from-this-user's-revlog — and how do we surface the divergence from Anki's numbers to the user?
7. **Encryption default.** Is SQLCipher opt-in (per §6.5) sufficient, or should the review log — behavioral data — be encrypted by default given how much it reveals?
8. **Inline math roadmap.** Block-only is the correct MVP, but what is the concrete plan (baseline via `Artifact.Baseline`, row-height negotiation) for eventually supporting inline math without breaking the cell-grid layout?

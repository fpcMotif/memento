# memento — Design System (v1)

> The canonical visual and interaction reference for memento. Elaborated from the SEED brief; the Figma exploration and the Claude Design (`/design-sync`) system both mirror this document. It is the shared source of truth for `theme.go`, every Lip Gloss view, and every design surface. Where it goes beyond the SEED (focus, border, warning, overlay elevation, math geometry) it does so by extension, and those extensions are marked.
>
> Companion: [`docs/SPEC.md`](./SPEC.md) — product & architecture spec. The math rendering pipeline that this design depends on (transport chain, cache key, subprocess boundary) is specified there in §4–§5; §5 of this document (the math image zone) is the UI-side contract for it.

memento is a *calm instrument*. The terminal background is the paper; our ink is a narrow, disciplined palette of accents over three levels of grey. There is exactly one hero per screen, motion is felt but never watched, and the make-or-break moment — a rendered formula fading in on the answer side — is engineered as the centerpiece, not decoration.

## Principles

1. **Calm over dense.** Whitespace is a feature. Reach for a thin divider or a dim label before another border.
2. **One hero per screen.** Exactly one element earns full-strength emphasis (bold + primary accent). Everything else steps down.
3. **Respect the terminal.** Never paint a full-screen background. Honor the cell grid, adapt to light/dark, inherit the user's palette where we can.
4. **Keyboard-first.** Every action reachable without the mouse; the current mode and its keys are always visible (the Zellij lesson).
5. **Legible-first.** Cap line measure, hold contrast, prefer clarity to cleverness. A formula you can't read is a failed feature.
6. **Motion serves meaning.** Reveal, progress, and transition — nothing else animates, nothing blocks input, everything degrades to instant.
7. **Async never blocks; source is never destroyed.** Compiling math shows a placeholder, not a freeze. The original TeX/Typst is always preserved and always the fallback.

---

## 1. Color & theme

memento ships the **Charm Native** palette — one palette, two adaptations. Per the SEED: *accents stay, dim levels adapt.* Pink/violet/aqua/lime/grade-ramp/warning are constant across light and dark terminals; the greys and the border/selection neutrals flip.

> **Why not `#7D56F4`.** The earlier draft used the purple from the Lip Gloss examples. That hex is what every code model reaches for when asked for a "Charm-style TUI," so it signals *template*, not Charm. Charm Native stays in Charm's own family — hot pink, electric violet, aqua, and the acid lime — and deliberately drops the tutorial purple.

Two rules carry the identity: the greys are **violet-tinted, never neutral** (a pure `#666` reads as unconsidered), and **lime is spent once** per screen — it is the reward colour, not a decoration. The recommended terminal background is a violet-tinted near-black (`#16141F`), but memento still **never paints a full-screen background** — that is the user's terminal, not ours.

### Token table

| Token | Role | Dark | Light | Notes |
|---|---|---|---|---|
| `accent` | primary — brand, focus, hero | `#FF5FAF` | `#FF5FAF` | constant; Charm hot pink |
| `accent2` | secondary — palette mode, correct | `#A550DF` | `#A550DF` | constant; electric violet |
| `text` | primary reading | `#EDEAF5` | `#221B2B` | adaptive |
| `dim` | labels, counts, help keys | `#8B85A0` | `#6E667F` | adaptive; violet-tinted |
| `dimmer` | separators, disabled, ghosts | `#2A2438` | `#C9C2D6` | adaptive |
| `track` | unfilled run of a progress rule | `#4A4160` | `#B3A9C4` | adaptive; **must stay visible** — see Progress bar |
| `border-idle` | resting / unfocused border | `#2A2438` | `#C9C2D6` | adaptive |
| `border-focus` | focused / hero border | `#FF5FAF` | `#FF5FAF` | = `accent` |
| `grade-again` | grade 1 | `#FF5FAF` | `#FF5FAF` | hot; = `accent` |
| `grade-hard` | grade 2 | `#8B85A0` | `#8B85A0` | neutral; = `dim` |
| `grade-good` | grade 3 | `#A550DF` | `#A550DF` | = `accent2` |
| `grade-easy` | grade 4 | `#00E5C0` | `#00E5C0` | cool aqua |
| `success` | streak, session complete, "all caught up" | `#ECFD65` | `#ECFD65` | acid lime — the single reward pop |
| `warning` | reschedule / soft caution | `#E0A458` | `#E0A458` | **extension** |
| `error` | hard failure, compile error bar | `#FF5FAF` | `#FF5FAF` | = `accent` |
| `info` | links, hints | `#00E5C0` | `#00E5C0` | = `grade-easy` |
| `match` | fuzzy-match runes in palette | `#FF5FAF` | `#FF5FAF` | = `accent`; bold over `dim` |
| `sel-row` | single active-row fill (lists/palette only) | `#241B2E` | `#FBE7F3` | **extension**, adaptive, row-only |

### `theme.go` — the canonical token module

```go
package theme

import "github.com/charmbracelet/lipgloss"

// adapt is shorthand for a dark/light pair. Accents pass the same value twice.
func adapt(dark, light string) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Dark: dark, Light: light}
}

var (
	Accent  = adapt("#FF5FAF", "#FF5FAF") // Charm hot pink
	Accent2 = adapt("#A550DF", "#A550DF") // electric violet

	Text   = adapt("#EDEAF5", "#221B2B")
	Dim    = adapt("#8B85A0", "#6E667F")
	Dimmer = adapt("#2A2438", "#C9C2D6")

	BorderIdle  = adapt("#2A2438", "#C9C2D6")
	BorderFocus = Accent

	Grade = [4]lipgloss.AdaptiveColor{
		Accent,                       // again — hot pink
		Dim,                          // hard  — neutral
		Accent2,                      // good  — violet
		adapt("#00E5C0", "#00E5C0"),  // easy  — aqua
	}

	Success = adapt("#ECFD65", "#ECFD65") // acid lime — spent once
	Warning = adapt("#E0A458", "#E0A458")
	Error   = Accent
	Info    = Grade[3]
	SelRow  = adapt("#241B2E", "#FBE7F3")
)
```

Migration note: this module now lives at [`theme/theme.go`](../theme/theme.go), and every Lip Gloss view reads its tokens (`theme.Accent`, `theme.Dim`, `theme.Grade`, …) instead of declaring `lipgloss.Color(...)` literals. It also carries `Track` — the progress rule's unfilled run — which this table specifies but the earlier illustrative snippet omitted.

### Grade ramp is a temperature ramp

The four grades are ordered as a deliberate hue journey, so a glance reads the axis before the words do:

```
Again ──────── Hard ──────── Good ──────── Easy
#FF5FAF        #8B85A0       #A550DF       #00E5C0
hot/penalty    neutral       correct        cool/light
```

Pink = "attention / again / error" **and** the brand hue for focus and the wordmark; violet = "correct." This is why `error` and `grade-again` both reuse `accent`, and `grade-good` reuses `accent2`: fewer hues, more meaning per hue. The one deliberate tradeoff is that the hero's focus border shares pink with the Again pill — they never compete, because the border frames the content region while the pill sits inside it. Lime appears nowhere on this ramp: it is reserved for the reward moments (session complete, streak), so it keeps its impact.

### Light/dark adaptation rules

- **Accents never flip.** All eight brand/semantic hues render identically; they're chosen to hold contrast on both `#FFFFFF`-ish and `#1E1E2E`-ish terminals.
- **Only greys and neutrals flip**, via `AdaptiveColor`. `text` inverts near-black↔near-white; `dim` stays mid-grey (reads as secondary on both); `dimmer`/`border-idle` invert dark-charcoal↔light-grey so a resting border stays *quiet*, not *black*, on a white terminal.
- **Detect once.** Resolve the terminal's dark/light via `lipgloss.HasDarkBackground()` at startup and on `SIGWINCH`; Lip Gloss reads the resolved profile automatically for `AdaptiveColor`.

### The "never paint full-screen background" rule

We never set a background on the root frame, a screen, or a pane. Contrast comes from **border + brightness + whitespace**, not fills. This keeps memento transparent over the user's terminal theme, blur, and image backgrounds.

Backgrounds are permitted in exactly three places, each a *single* run of cells, never a region:

1. **Active row highlight** — one selected line in a list or the command palette gets `sel-row` (`#241F38` dark / `#ECE7FB` light). One row, full width of the list, nowhere else.
2. **Mode chip** — the Zellij-style mode indicator in the status bar (a few cells).
3. **Inline code spans** inside card Markdown (delegated to Glamour's theme).

Everything else — cards, panes, overlays, the math zone — is transparent with a border.

---

## 2. Typography & hierarchy

The terminal gives us one glyph size. Hierarchy is therefore manufactured from **five levers**, never font size:

| Lever | Values | Primary use |
|---|---|---|
| Weight | regular · **bold** | promote one element |
| Brightness | `text` · `dim` · `dimmer` | recede vs. advance |
| Hue | neutral vs. accent/grade | categorize, signal state |
| Whitespace | 0–4 cells | group and separate |
| Enclosure | none · divider · border · pill | elevate to an object |

### Emphasis tiers

Combine weight × brightness × hue into a fixed ladder. Do not invent tiers per view.

| Tier | Style | Foreground | Use | Budget / screen |
|---|---|---|---|---|
| `hero` | bold | `accent` (or answer color) | the answer / primary action | **exactly 1** |
| `wordmark` | bold | `accent` | `memento` brand mark | fixed, **exempt** |
| `title` | bold | `text` | section headers ("session", "card") | a few |
| `body` | regular | `text` | card content, primary reading | unlimited |
| `label` | regular | `dim` | field labels, counts, deck name | many |
| `meta` | regular | `dim` | help keys, timestamps, mode text | chrome only |
| `ghost` | regular | `dimmer` | dividers, disabled, placeholders | structural |
| `state` | regular/bold | grade/semantic hue | pills, badges, diagnostics | categorical |

### The one-hero rule (and how the Cockpit obeys it)

Full-strength emphasis = **bold + primary accent `#FF5FAF` at full brightness**. It is reserved for the single most important thing in the *content region* of each screen:

- Deck list → the cursored deck row.
- Review/question → the question (as `body` bold, not accent — the border carries focus).
- Review/answer → the **answer** and its rendered formula.
- Summary → the headline count.

The `memento` wordmark is a persistent brand mark, rendered `accent` bold, and **does not count** against the budget.

Categorical hues (grade ramp, success, warning) are not "emphasis" — a pill may be magenta without spending the hero. **Section titles use `title` (bold neutral), not bold-purple**, so purple stays special. Worked example — the Cockpit's `session`/`card` pane headers should be **bold `text`**, and the *focused pane's border* carries `accent`; this replaces the prototype's bold-purple/bold-magenta headers, which spent the hero budget twice.

### Case & title treatment

- **Chrome is lowercase.** Labels, section titles, help, mode names: `session`, `variant b · cockpit`, `all caught up`. Lowercase is the calm Charm register.
- **Card content preserves the author's casing** verbatim — it's data, not chrome.
- **Wordmark**: `memento`, lowercase, `accent` bold; optional trailing deck name as `label`. Never all-caps, never a box around the title.

---

## 3. Spacing & layout grid

The unit is **one terminal cell**. An 8-step *feel* (SEED) expressed as a small, named scale — use tokens, not literals.

### Spacing scale

| Token | Cells | Feel | Applied to |
|---|---|---|---|
| `s0` | 0 | flush | inline runs |
| `s1` | 1 | tight | list rows, label↔value gap |
| `s2` | 2 | body | card horizontal padding, pane gutter |
| `s3` | 3 | roomy | hero card horizontal padding |
| `s4` | 4 | generous | margins around the Zen hero |

Vertical rhythm is coarser: **blank line = 1 row**. Sections separate by 1 row; the hero separates from chrome by 2 rows. Card vertical padding is 1 row (never 0 — text needs air inside a border).

### Padding & gutter reference

| Surface | Padding `(v,h)` | Border | Source of accent |
|---|---|---|---|
| Zen hero card | `(1,3)` | rounded | focus/hero |
| Cockpit pane | `(1,2)` | rounded | focused pane only |
| Grade pill | `(0,2)` | rounded | grade hue |
| Command palette | `(1,2)` | thick (elevated) | `accent2` |
| Toast | `(0,2)` | rounded | semantic hue |
| Pane gutter (horizontal) | `s2` (2 cells) wide, `s1` on narrow | — | — |
| Content ↔ status bar | 1 blank row, then bar pinned to bottom | — | — |

### Measure cap (legible-first)

Reading columns are capped even on ultra-wide terminals: **card/answer text wraps at `min(availWidth·⅔, 72)` cells**, centered, the rest is breathing margin. Long lines are a legibility bug, not a use of space.

### Responsive breakpoints

Two axes: width (cols) and height (rows). Below the floor, we render a single honest message rather than a broken layout.

| Width | Class | Layout behavior |
|---|---|---|
| `< 60` | narrow | Force **Zen only** (Cockpit/Ticker disabled). Grade pills **stack vertically** or collapse to a single-line segmented bar. Header drops the deck name. Help bar truncates to `space · 1-4 · q`. Math targets a smaller scale; falls back to source sooner. Measure = full width − `s2`. |
| `60–100` | standard | Default. All three variants available. Pills horizontal. Cockpit right pane = ~34% (min 16 cols). Measure ≤ 64. |
| `> 100` | wide | Generous outer margins; content column capped (measure ≤ 72) and centered. Cockpit gains full telemetry rows. Math renders at higher scale. Gutter widens to `s2`+. |

| Height | Behavior |
|---|---|
| `< 12` | Below floor → single centered line: `terminal too small · needs ≥ 40×12`. |
| `12–20` | short: drop the progress bar and any blank "generous" rows; hero shrinks vertical padding to `(0,3)`; math box height is clamped and may fall back to source. |
| `≥ 20` | full rhythm. |

Collapse is driven off the `tea.WindowSizeMsg` already in `Update`; the current `termSize`/`clampMin` helpers are the seam — they gain a `layoutClass(w,h)` companion that views branch on.

---

## 4. Component library

Each component: anatomy → tokens → Lip Gloss recipe → states. Recipes are illustrative Lip Gloss v1 (matching the prototype's imports).

### Header / wordmark bar

```
memento  go stdlib
└hero-exempt┘ └label┘
```
- `wordmark` (`accent` bold) + `s2` gap + deck name as `label`. No border, no bg, sits on row 0.
- On narrow, drop the deck name. Never wraps.

```go
func Header(deck string) string {
	title := lipgloss.NewStyle().Bold(true).Foreground(theme.Accent).Render("memento")
	if deck != "" {
		title += "  " + lipgloss.NewStyle().Foreground(theme.Dim).Render(deck)
	}
	return title
}
```

### Status / help bar (mode-aware — the Zellij lesson)

```
 review  space flip · 1-4 grade · v variant · : palette · esc decks · q quit
└chip──┘ └───────────────────────── meta keys for THIS mode ────────────────┘
```
- Pinned to the bottom row, full width, single line. Left: a **mode chip** (few cells, `sel-row`-style fill in the mode's hue, bold). Right: the keys valid *in the current mode only* — the hint set changes with the mode.
- Mode → chip hue: `normal` `dim` · `review` `accent` · `palette` `accent2` · `search` `info` · `insert` `success`.
- Truncate right-to-left on narrow; the chip never truncates.

```go
func StatusBar(w int, mode Mode, keys string) string {
	chip := lipgloss.NewStyle().Bold(true).Padding(0, 1).
		Foreground(theme.Text).Background(mode.Hue()).Render(mode.Name())
	rest := lipgloss.NewStyle().Foreground(theme.Dim).Render(keys)
	return lipgloss.NewStyle().Width(w).Render(chip + " " + rest)
}
```

### Deck row

```
▸ go stdlib          due 4   new 6   total 10
  japanese n5        due 3   new 8   total 11
```
- Cursored row: `▸ ` prefix + `hero` (bold accent) + full-width `sel-row` fill. Idle rows: 2-space prefix, `body` name, `label` counts.
- Counts are color-coded state: `due` in `accent` when > 0 (else `dim`), `new` in `info` when > 0 (else `dim`), `total` always `dim`. A deck with nothing due reads all-grey — instantly scannable.

### Hero card + border/focus states

The centerpiece frame (Zen). Rounded border, `(1,3)` padding, width = capped measure, centered via `lipgloss.Place`.

| State | Border | Content |
|---|---|---|
| question | `border-focus` (accent) | question `body`, centered |
| answer | `border-focus` (accent) | question dimmed to `label` on top, `s2`, answer as `hero`, math zone below |
| idle/unfocused (Cockpit non-active pane) | `border-idle` | as-is |

Elevation without shadows: **resting = idle border; focused = accent border; overlay = thick border.** That's the whole z-axis.

```go
hero := lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(theme.BorderFocus).
	Padding(1, 3).
	Width(measure).
	Align(lipgloss.Center)
```

### Grade pills with interval preview

```
╭─────────╮ ╭─────────╮ ╭─────────╮ ╭─────────╮
│ 1 again │ │ 2 hard  │ │ 3 good  │ │ 4 easy  │
│  10m    │ │  1.2d   │ │  4d     │ │  6d     │
╰─────────╯ ╰─────────╯ ╰─────────╯ ╰─────────╯
```
- Four pills, `(0,2)` padding, border in the grade hue, label + `srs.FormatIvl(preview[i])` on line two (`meta`).
- Primary interaction is **direct `1`–`4`** (immediate). An optional focus ring lets `←/→` traverse pills and `enter` commit — for discoverability; the traversed pill fills with `sel-row` and its border brightens.
- Appear on answer reveal (see Motion). On narrow, stack vertically or collapse into the segmented bar.

### Cockpit stats pane

- Right pane, rounded, `(1,2)`, `border-idle` unless focused. Two labeled groups (`session`, `card`) as **bold `text`** headers (not purple — see one-hero rule). Rows are `label` name + right-aligned `body` value. Per-grade tallies use grade hues as tiny inline `state` markers.
- Numbers are the point here; align them on a column so the eye scans a ledger, not prose.

### Segmented grade bar (Ticker)

```
[ 1 again 10m │ 2 hard 1.2d │ 3 good 4d │ 4 easy 6d ]
```
- One full-width line. Brackets and separators `│` in `ghost`; each segment in its grade hue. This is the narrow/retro collapse of the pills — same data, one row.

### Progress bar

```
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ 7/18
```
- **A thin rule, not a row of blocks.** Filled and unfilled use the *same* glyph `━`, differing only in colour — filled in `accent`, unfilled in `track`. The rule therefore keeps constant weight along its length and colour alone carries progress.
- The unfilled run uses `track`, **not** `dimmer`. `dimmer` sits a hair off the terminal ground, which is correct for hairlines and wrong here: a track that vanishes turns a proportion back into a bare quantity, and the bar reads as a slab floating in space.
- Width = the **outer** width of the element it describes, so the two are flush. On a bordered card that is the content width plus one column per border edge.
- The `done/total` count is **part of the component**, not an optional trailing extra. A bar alone shows a proportion but not a position.
- Rounding never misreports: any progress at all fills at least one cell, and anything short of completion leaves at least one cell unfilled. An off-by-one cell is a smaller lie than "not started" or "finished".
- Animates on answer (Motion §6).

> **Why not `█░`.** This component was first specified as filled `█` against `░` in `dimmer`, transcribed from the browser mockups where the bar is a rounded sliver a few pixels tall. On a character grid a cell is a whole line, so `█` lands at roughly four times the intended weight — it outshouted the formula it sat above — while `░` in `dimmer` disappeared into the background. **A design validated as pixels needs its weights re-chosen for the cell grid, not transcribed.** The palette translated cleanly; the geometry did not.

### Command palette (Crush-style fuzzy)

```
┏━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓
┃ : add card                      ┃  ← input, accent2 caret
┠──────────────────────────────────┨
┃ ▸ add card            new note   ┃  ← active row, sel-row fill
┃   switch deck                    ┃
┃   change layout       v          ┃
┃   ai · refine card    ⌘          ┃
┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛
```
- Overlay, **thick border** in `accent2` (elevated above content), centered, ~48 cols. Input row on top with a magenta caret; ranked results below.
- **Fuzzy match highlighting**: matched runes rendered `match` (bold accent) over `dim` text — the classic Crush/Posting look. Active row gets `sel-row` + `▸`. Right-aligned key hint in `meta`.
- Opened by `:` or `ctrl+k`; `esc` pops back to the previous mode (focus discipline §7). Scopes (add / deck / layout / ai) are the seams for the AI-native roadmap.

### Toast / notification

```
  ╭ ✓ card added ─────────╮
  ╰───────────────────────╯
```
- Transient, bottom-right, rounded, hue = semantic (`success`/`warning`/`error`). One line, auto-dismiss ~2.5s, slides up on enter / down on exit. Never steals focus, never blocks a key. Errors that need a decision become a modal, not a toast.

### Spinner + async-preview placeholder

- Spinner: a `bubbles/spinner` (dot or line) in `dim`, paired with a `label`, e.g. `⠋ compiling…`.
- **Async-preview placeholder**: occupies the *exact reserved geometry* of the thing loading (a math box, a card body) so nothing jumps when the real content arrives. Fill with `ghost` shimmer (`░`/`·`) + centered spinner. This is the Yazi pattern — reserve first, fill later.

---

## 5. The math image zone (HIGHEST priority)

The formula is the make-or-break feature. It must sit inside a Lip Gloss layout as cleanly as text, survive resize and scroll, and degrade to readable source. This is the one place terminal graphics and cell-grid layout meet, so its contract is explicit. The pipeline that produces the artifact this zone displays is specified in [`SPEC.md`](./SPEC.md) §4–§5 (subprocess boundary, transport chain, cache key); this section is the UI-side contract.

### The reserved-box contract

Lip Gloss lays out *cells* and knows nothing about image pixels. So the layout **reserves a cell box**; the terminal composites the raster over those cells.

```
cols = ceil(img_px_w / cell_px_w)
rows = ceil(img_px_h / cell_px_h)
```

- `cell_px_w × cell_px_h` come from a terminal query at startup (Kitty graphics query / `CSI 14 t`); fallback assume `10×20`, re-query on `SIGWINCH`.
- The compiler is asked to render at a **target scale** chosen so `rows ≤ rows_budget` (the hero's inner height). If a formula is too tall, scale down; if still over budget after min scale, fall back to source.
- The reserved box is a Lip Gloss box of `cols × rows` **spaces** (transparent — no bg), centered inside the hero card. This makes surrounding text flow correctly whether or not the image has arrived yet.

```
╭──────────────────────────────╮
│                              │
│      ┌────────────────┐      │  ← reserved cols×rows box,
│      │  (image over   │      │    filled with spaces,
│      │   these cells) │      │    centered in the hero
│      └────────────────┘      │
│                              │
╰──────────────────────────────╯
```

### Placement: two methods, prefer placeholders

1. **Preferred — Kitty Unicode placeholders.** Fill the reserved cells with the placeholder codepoint `U+10EEEE` carrying row/column diacritics; the terminal draws the image anchored to those cells. The image then **scrolls and reflows with the text** — no manual cursor math, survives layout changes. This is the robust path on Ghostty/Kitty.
2. **Fallback — absolute cursor placement (Yazi pattern).** Render the frame with Lip Gloss, compute the reserved box's absolute origin `(x,y)` from the composed layout, and after `tea` prints the frame, emit the Kitty graphics escape positioned at `(x,y)`. Simpler, but must be re-emitted on every repaint and is fragile under scroll — use only where placeholders aren't supported.

Either way, the **escape sequence is emitted out-of-band from the Lip Gloss string** — Lip Gloss only ever sees the space box.

### Fallback ladder (a first-class state, not a failure)

```mermaid
flowchart LR
  A[Kitty graphics] --> B[iTerm2 inline] --> C[Sixel] --> D[Unicode approx] --> E[Source text box]
```

The terminal is probed once; the first supported transport wins. When none is available — or the compile is pending/failed — we show the **source box**:

```
┌ typst ─────────────────────╮
│ integral_0^1 x^2 dif x      │   ← body, mono; label in dim; identical
╰─────────────────────────────╯      geometry so no jump when image lands
```

- Labeled by dialect (`typst` / `tex`) in `label`, so the reader knows the source language.
- **Same reserved geometry** as the image, so swapping placeholder → image → source never shifts the layout.
- Source is *always* retained regardless of transport — it's copy, search, accessibility, and export (SEED: preserve imported source exactly, never translate dialects).

### Loading & swap

While the compiler subprocess runs (async `tea.Cmd`, context timeout), the box shows the **shimmer placeholder + `⠋ compiling…`** at the exact reserved size. When the artifact message arrives, swap in place. Upcoming cards are **prefetched** and cached by `hash(dialect + source + compiler_version + fonts + theme + width + scale)`. Input is never blocked — grade keys work even while a formula is still compiling.

---

## 6. Motion

Motion exists for three events only: **reveal**, **progress**, **transition**. Everything else is instant. Cursor movement in lists never animates.

| Event | Technique | Duration | Curve |
|---|---|---|---|
| **Flip / answer reveal** | answer block unfolds via `harmonica` spring on height; text brightness ramps `dim → text` over 2–3 frames; grade pills stagger in ~40ms apart; math placeholder → image cross-swaps | ~120ms | ease-out spring |
| **Progress fill** | bar animates old→new fraction with a spring; filled `█` grows | ~180ms | ease-out spring |
| **Screen transition** | short horizontal slide (8–12 cols) + brightness fade between decks↔review↔summary | ~150ms | `harmonica` spring, low freq |
| **Toast** | slide up on enter, down on exit | ~150ms | ease-out |

`harmonica` (`harmonica.NewSpring(harmonica.FPS(60), freq, damping)`) drives height/offset/fraction; a `tea.Tick` at ~60fps steps it, and the animation cancels the instant a new key arrives.

**Rules.** Never block input — the state flips on keypress; animation is cosmetic and interruptible. Target ≤150ms *perceived*. Ease-out (things arrive, they don't launch). Honor a `--no-anim` / reduce-motion setting and auto-degrade to instant on slow/CI terminals. Never animate per-keystroke in lists.

---

## 7. Focus & modes

**One focus owner.** The model holds a single `focus` field; exactly one component draws the accent (`border-focus`) border at a time, all others draw `border-idle`. No ambiguous double-highlight, ever. In Zen there is one focus target; in Cockpit, `tab`/`shift+tab` cycle panes and the active pane gets the accent border (its title stays neutral).

**Modes are visible (Zellij lesson).** The status bar always shows the current mode chip *and the keys valid in that mode*. Modes:

```mermaid
stateDiagram-v2
  [*] --> normal
  normal --> review: enter deck
  review --> normal: esc
  normal --> palette: : / ctrl+k
  review --> palette: : / ctrl+k
  palette --> normal: esc / run
  normal --> search: /
  search --> normal: esc
  review --> insert: e (edit)
  insert --> review: esc
```

**Focus moves predictably.** `esc` always pops *outward* one level (palette → review → decks); it never quits from a nested state. Overlays (palette, modal) capture focus while open and restore the prior owner on close. Roadmap: Posting-style jump mode (`f` labels focus targets) for large decks.

---

## 8. States

Every screen designs its empty, loading, error, and fallback states — they are product, not edge cases.

| State | Treatment |
|---|---|
| **Empty deck** (nothing due, nothing new) | Not an error. Centered, calm: `✓ all caught up` in `success`, next-due time in `label`, streak in `meta`. `esc` back. |
| **Loading / compiling math** | Reserved-box shimmer + `⠋ compiling…` (§5). Input stays live. Never a full-screen spinner. |
| **Error — compile** | Source shown in the fallback box, plus a one-line diagnostic (first error line) under it in `error` (`accent2`), prefixed by a magenta bar. No stack trace, no raw subprocess dump. |
| **Error — app** | Transient issues → toast; issues needing a decision → a bordered modal with explicit choices. |
| **Math-fallback** | Labeled source box (`typst`/`tex`), same geometry (§5). A supported *state*, styled with care — not a broken-image glyph. |
| **Below-floor terminal** | Single centered line: `terminal too small · needs ≥ 40×12`. |

---

## 9. What to steal (and from where)

| Source | Steal | Where it lands |
|---|---|---|
| **Crush** | Visual language, command palette, fuzzy-match highlighting, focus hierarchy, streaming/async states | Palette, header, accent discipline, toast |
| **Glow / Glamour** | Width-aware terminal Markdown, reusable style definitions | Card body rendering, inline code spans, measure cap |
| **Yazi** | Async preview pipeline, image protocols, reserve-then-fill placeholders, task status, responsive narrow layouts | Math image zone, spinner placeholder, breakpoints |
| **Zellij** | Always-visible modes + per-mode key hints, clear focus state, floating panes | Status bar mode chip, focus rules, palette overlay |
| **Posting** | Pane design, command palette, jump mode, theming | Cockpit panes, palette, roadmap jump mode |
| **OpenCode** | Calm loading and screen transitions, dense-but-quiet full-screen layout | Motion curves, transition feel, Cockpit density |

---

## Interface mockups

**Chosen direction — Calm-Zen as the canonical host, with two grafts.** Zen wins as the default posture (the SEED assigns it the math hero, and one-thing-at-a-time whitespace is the only frame that lets a typeset formula land). Onto it we graft **Cockpit's telemetry** — not as a rival app but as a *density dial* on `v`: Zen folds the rail to a single dim spine line, Cockpit unfolds it to the full two-pane instrument stack, Ticker stretches it into a footer. And we graft **Editorial's typography** as the shared card-body/label system: letterspaced small-caps section labels, hairline rules instead of heavy boxes, dot-leaders in the deck list, and a figure caption under the math plate. All three read as the same app in the same voice; only information density changes.

| Grafted from | What it becomes in Zen | Where it lives in code |
|---|---|---|
| Cockpit → telemetry | one-line dim **spine** under the card; full rail only at `v`→Cockpit | reads `srs.Card` fields + `srs.Preview`, no new coupling |
| Editorial → type | small-caps labels, `┈` hairlines, dot-leaders, plate caption | Glamour stylesheet `memento-editorial` on card body |
| Zen (native) | centered `RoundedBorder` card, accent-border focus, the math hero | `renderZen` / `lipgloss.Place` |

---

### (1) Deck list — the contents page

```text
  memento                                                       2026·07·21
  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈

  ▸ Calculus I      ·····················   6 due   3 new   14
      rev 8 · young 3 · retention 92% · next due 2h            ← cursor row unfolds a dim vitals spine
    Japanese N5     ·····················   3 due   7 new   11
    Go stdlib       ·····················   3 due   0 new   10
    Unix flags      ·····················   4 due   0 new   12

  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
  16 due · 10 new · 4 decks                       today ▓▓▓▓▓░░░ 41%

  ↑↓/jk move · enter study · a add · / find · : palette · q quit
```

- **Not a table.** Deck *name* leads in text weight; the dim dot-leader bridges to right-set counts. Only `due` carries any weight — `new` is dim, `total` dimmer. No column rules, no row borders.
- **Cursor** is a single accent `▸`; the active row brightens to bold-purple and unfolds *one* dim vitals line (the Cockpit telemetry graft, at deck altitude). Everything else stays quiet.
- **Folio** at the foot totals all decks + today's load gauge. The cursor sits on `Calculus I` so the flow below is a math deck.

---

### (2) Review — question (Zen)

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

- One object on screen: the prompt, floated in whitespace on the terminal background. Header whispers the deck; a hairline progress bar sits two rows up; nothing below the card but the folded spine and the fold rule.
- The spine is the whole Cockpit rail collapsed to a single dim line — `state · ef · ivl` read straight off `srs.Card` *before* you commit, no destination shown yet.

---

### (3) Review — answer · the math hero (Zen)

```text
  memento · Calculus I                                    04·14  ◷ 6 due
  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈  ▓▓▓▓▓▓▓░░░░░░░  4/14  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈

     Differentiate  f(x) = sin(x²)                              ← question, dimmed to a caption
     ──────────────────────  ANSWER  ──────────────────────           the fold resolved (purple hairline)
    ╭──────────────────────────────────────────────────────────╮
    │                                                          │
    │     ┌┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┐     │
    │          [ Kitty graphics: rendered Typst PNG ]          │   ← RESERVED IMAGE ZONE — fades in,
    │                    2x · cos(x²)                          │      transparent raster, sharp on your bg
    │     └┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┘     │
    │                    typst · display                       │   ← figure caption (dim)
    │     $ (d)/(d x) sin(x^2) = 2x dot cos(x^2) $             │   ← SOURCE FALLBACK (dimmer, alt-text:
    │                                                          │      copy / search / export / degrade
    ╰──────────────────────────────────────────────────────────╯      target)
                 state rev · ef 2.36 · ivl 12d ⇒ 28d                ← spine previews the Good delta (dim)

   ╭─ 1 Again ─╮   ╭─ 2 Hard ─╮   ╭─ 3 Good ─╮   ╭─ 4 Easy ─╮
   │    10m    │   │    14d   │   │    28d   │   │    36d   │        ← next-interval preview, srs.Preview
   ╰───────────╯   ╰──────────╯   ╰──────────╯   ╰──────────╯
     Again #FF5FAF   Hard #8B85A0   Good #A550DF   Easy #00E5C0      ← pills border-hued by grade ramp

  space flip · 1–4 grade · v layout · / find · : palette · q quit
```

- **The developing photograph.** `space` dims the question to a caption, resolves the fold rule to `─ ANSWER ─`, and the Typst artifact springs (harmonica) into the reserved dashed band as a real typeset image placed via the Kitty graphics protocol. The four grade pills stagger in beneath, Again→Easy.
- The dashed band **is** the image region; the ASCII `2x · cos(x²)` inside stands in for the rasterized PNG. Directly under it, the exact Typst source is retained as `dimmer` alt-text — the graceful-degradation target and the copy/search/export handle.
- **Intervals are live** off `srs.Preview` for this card (`ef 2.36`, `ivl 12d`): Again→lapse `10m`, Hard `×1.2 → 14d`, Good `×EF → 28d`, Easy `×EF×1.3 → 36d`. `1–4` is armed the instant the answer mounts, even mid-fade.

*Fallback path (no graphics):* the band collapses in place to the `dimmer` Typst/TeX source rendered as monospace — same layout, same pills, caption and pill row never move. It degrades one rung down the transport chain: **Kitty → iTerm2 → Sixel → Unicode → source**.

---

### (4) Cockpit variant (`v` → B) — answer side, full instrument stack

```text
┌ memento · Calculus I ───────────────────────────────┬─ THIS CARD ──┐
│  Differentiate f(x) = sin(x²)          question dim  │  state  rev  │  ← rail reads srs.Card
│  ─────────────────────  ANSWER  ──────────────────── │  ef    2.36  │     live, repaints free
│    ┌┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┐          │  ivl    12d  │
│         [ Kitty graphics: Typst PNG ]     │          │  reps     8  │
│                 2x · cos(x²)              │          │  lapses   0  │
│    └┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┘          ├──────────────┤
│    typst·display   $ 2x dot cos(x^2) $               │  done  4/14  │  ← SESSION
│                                                      │  again    1  │
│    ╭1 Again╮  ╭2 Hard╮  ╭3 Good╮  ╭4 Easy╮           │  retn   92%  │
│    │  10m  │  │  14d │  │  28d │  │  36d │           │  ef Δ  +.00  │  ← delta each grade would apply
│    ╰───────╯  ╰──────╯  ╰──────╯  ╰──────╯           │  ivl→   28d  │     (gauge that moves = only
├──────────────────────────────────────────────────────┴──────────────┤     bold+accent element)
│ B · Cockpit   space flip · 1-4 grade · v layout · : palette · q quit │
└──────────────────────────────────────────────────────────────────────┘
```

- **Windshield left**, dim `RoundedBorder` **rail right**, split `THIS CARD` / `SESSION`. Only the windshield's math image is expensive — cached by `hash(dialect+source+compiler+theme+width+scale)`, recomposited on card change; the rail is plain lipgloss text.
- **Needle snap:** on `1–4`, the `ef`/`ivl→` gauges spring from old→new reading *as* the next card's Typst image fades up — `ivl 12d ⇒ 28d` before the graded card is gone. You watch the scheduler think.

---

### (5) Summary — the colophon

```text
              ╭────────────────────────────────────────────╮
              │                                            │
              │   SESSION  COMPLETE                        │   ← small-caps, letterspaced
              │   Calculus I · 14 cards · 6m 12s           │
              │   ────────────────────────────────         │
              │   again   ····························   1  │   ← per-grade ledger, ramp-hued,
              │   hard    ····························   2  │      dot-leaders (Editorial)
              │   good    ····························   8  │
              │   easy    ····························   3  │
              │   ────────────────────────────────         │
              │   again-rate  ····················   7%    │
              │   retention   ····················  93%    │
              │   streak      ····················  12  ◆  │   ← streak: acid lime #ECFD65, spent once
              │                                            │      ◆ end mark: purple, spent once
              ╰────────────────────────────────────────────╯

  enter back to decks · s stats · q quit
```

- One centered card, breathing room around it. The screen exhales: a short ledger in the grade-ramp colors, again-rate and retention, and the streak — the single soft-green accent — closed by a lone purple `◆`.

---

### (6) Command palette overlay (`:` / `ctrl+k`)

```text
  memento · Calculus I                                              ← backdrop DIMS (never repainted —
  ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈       dim contrast only, per SEED)

        ╭──────────────────────────────────────────────────╮
        │ ›  add_                                           │       ← fuzzy input, accent caret
        ├──────────────────────────────────────────────────┤
        │ ▸ Add card…                            new    ⏎   │       ← selected: bold+accent, ▸ marker
        │   Add deck…                            new        │
        │   Add card with AI…                    ai     ✦   │       ← AI actions marked ✦ (north-star
        │   ┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈       │          seam, roadmap not MVP)
        │   Switch deck…                         go     →   │
        │   Change layout   Zen · Cockpit · Ticker   v     │
        │   Import .apkg…                        io         │
        │   Export deck   md · csv · json · apkg  io        │
        ╰──────────────────────────────────────────────────╯
          ↑↓ move · ⏎ run · esc close · type to filter

  space flip · 1–4 grade · v layout · / find · : palette · q quit
```

- Crush-style floating palette over a **dimmed** (not painted) screen. Fuzzy input with accent caret; results ranked, one bold-accent selection, category tags right-aligned (`new · ai · go · io`), keycap hints trailing.
- A hairline separates authoring from navigation. AI actions carry `✦` — the palette is where the AI-native seams (generate/refine/OCR/study) surface later without disturbing the review loop.

---

### Rationale (the choice, in four lines)

1. **The math hero only survives in whitespace** — a typeset formula placed via Kitty graphics needs an uncluttered frame to read as *sharp*, so Zen's one-thing-centered posture must be the default, not an option.
2. **Cockpit's telemetry is too good to lose but too dense to lead** — demoting it to a `v`-controlled density dial (spine → rail → footer) keeps the power-user's flight state one keystroke away without ever crowding the reveal.
3. **Editorial's type is the connective tissue** — small-caps labels, hairlines, dot-leaders and figure captions give all three altitudes one voice, and honor the SEED's "never paint full-screen backgrounds; frame with dim contrast" rule for free.
4. **Everything stays cheap and true to the core** — the rail reads `srs.Card` + `srs.Preview` with zero new coupling; only the windshield PNG is expensive, and it's cached and degrades cleanly down the transport chain (Kitty → iTerm2 → Sixel → Unicode → source).

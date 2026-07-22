# memento

> _Latin: **"remember!"**_ — a command to your future self.

An **AI-native, beautiful terminal app for spaced repetition** — Anki, reimagined for the
terminal in the [Charm](https://charm.sh) tradition. Study decks, grade recall, and let
an SM-2-lite scheduler decide what you see next — all without leaving your keyboard.

> **Status: early prototype (v0).** The review loop, three UI variants, and the scheduling
> core work today. Everything under [Roadmap](#roadmap) is where it's headed. In-memory
> only for now — no persistence yet.

## Quick start

```bash
go run .
```

Requires Go 1.26+. Built on [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles), and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

## Keys

| Key       | Action                        |
| --------- | ----------------------------- |
| `space`   | flip card                     |
| `1`–`4`   | grade (Again / Hard / Good / Easy) |
| `a`       | ask for an explanation of the current card |
| `v`       | cycle review layout           |
| `↑↓` / `jk`| move in deck list            |
| `esc`     | back to decks                 |
| `q`       | quit                          |

Asking for an explanation (`a`) shows exactly what would be sent and waits for confirmation
before anything leaves the machine. It opens beside the card rather than replacing it, never
grades or advances the session, and any card scheduling state is untouched either way.
Configure the assistant via `MEMENTO_EXPLAIN_CMD` (binary + args, e.g. `claude -p`); with it
unset, asking shows a plain "no assistant configured" message and review continues normally.

## Three review layouts

Cycle live with `v`:

- **A · Zen** — centered, whitespace-heavy, minimal chrome.
- **B · Cockpit** — two panes; card on the left, live session stats on the right.
- **C · Ticker** — full-width stacked, segmented grade bar. Dense and retro.

## Architecture

```
srs/srs.go   — pure scheduling logic (SM-2 lite). No I/O, no TUI deps. The keepable core.
main.go      — Bubble Tea model, update loop, screen routing.
ui.go        — all views (deck list, 3 review variants, summary), styled with Lip Gloss.
data.go      — sample decks.
_driver/     — standalone verification harness for the srs package.
```

The `srs` package is deliberately a **pure module** — `(card, grade, now) → card`. It has no
dependency on the UI, storage, or AI layers, so it survives every rewrite above it. See
[`SPEC.md`](SPEC.md) for the full scheduling contract.

## Roadmap

The prototype answers one question — _what should a Crush-style terminal Anki feel like?_
The project answers a bigger one: **what does spaced repetition look like when it's
AI-native, beautiful, and plugged into the tools you already think in?**

### 🎨 Feel — a TUI worth staring at

- [ ] **Beautiful by default.** Polish the Charm/Crush aesthetic; learn from `crush` and the
      best terminal markdown renderers (Glamour and friends) for rich card bodies.
- [ ] **Elegant math.** First-class **Typst** / **TeX** / **MathJax** rendering so formulas
      display beautifully — the make-or-break feature for STEM decks.

### 🧠 Intelligence — AI-native, not AI-bolted-on

- [x] **"Explain this card"** — ask for an explanation without leaving the review session (`a`);
      grounding an explanation in a card's own imported notebook is still open.
- [ ] **AI card generation & refinement** — turn notes, PDFs, and prose into good cards; cloze
      suggestions; auto-grading of typed answers.
- [ ] **OCR ingestion** — pull cards from images, screenshots, and scanned handwriting.
- [ ] **NotebookLM integration** — study directly from
      [NotebookLM](https://notebooklm.google) notebooks and generated material (via `notebooklm-py`).

### 🗄️ Data — yours, everywhere, and portable

- [ ] **Backend** — a real sync/storage backend (evaluating [Convex](https://convex.dev)).
- [ ] **Cloud sync** — Google Drive / Dropbox / iCloud so decks and review history follow you.
- [ ] **Easy export** — clean export to Anki `.apkg`, Markdown, CSV, and JSON. No lock-in.
- [ ] **App integrations** — play well with knowledge tools like
      [DEVONthink](https://www.devontechnologies.com/apps/devonthink).

_Roadmap is intentionally ambitious and will move. The pure `srs` core stays stable
underneath it all._

## License

MIT — see [`LICENSE`](LICENSE).

# `fractty` Demo Authoring Handoff (`demo-mode` branch)

This directory (`/work/`) is gitignored and holds local JSONL storyboards, rendered demo artifacts, and working notes.

## Current Branch State

- **Branch:** `demo-mode` (based on `main` `056ed08`)
- **Tracked changes:**
  - `internal/config/config.go`: undocumented authoring flags `--last`, `--play`, `--cast`, plus `SetFlags` tracking
  - `internal/ui/keyframe.go` & `keyframe_test.go`: JSONL keyframe recorder (`k`/`K`), loader, and `--last` state restoration with CLI overrides
  - `internal/ui/input.go` & `internal/ui/runner.go`: `k`/`K` keybinding and `--last` startup path
  - `internal/ui/play.go` & `play_test.go`: parallel precomputing player (`--play`) and headless asciicast v2 exporter (`--cast`) with run-based ANSI diffing
  - `main.go`: `--last`, `--play`, and `--cast` wiring
- **Important constraint:** `--last`, `--play`, and `--cast` are intentionally omitted from `fs.Usage`, `fractty.1`, and shell completions so `manpage_test.go` and `cmd/gen-completions/main_test.go` stay green.

## Files Currently in `work/`

| File | Description |
|---|---|
| `demo.jsonl` | 25-keyframe 4-act storyboard (trimmed Act 1 mono/grayscale, Act 2 CRT/GameBoy/CGA, Act 3 truecolor highlights, Act 4 spiral dive + decay + exact `#1` bookend snap). |
| `beat-demo.jsonl` | 20 FPS 360° spinning Rabbit P4 minibrot showcase with locked `AutoColorScale`, independent beat-timed rotation-friendly styles (`ascii`, `shade`, `half`, `quad`, `mosaic`, `braille`), and a non-rotating upright cool-down/devolve (`line` with `Sunset` color density ramp-down, glow & no-glow, static `GameBoy`/`CGA`, `ascii-hd`, mono `ascii`, P1 Main bookend). |
| `foo.jsonl` | Local scratch storyboard copy. |
| `demo.cast` | Asciicast v2 export of `demo.jsonl` (180 frames, 80×23, 35.1s, 7.76 MB, `--bg 282a36`). |
| `demo-v3.cast` | Asciicast v3 conversion of `demo.cast` via WSL `asciinema convert`. |
| `demo.gif` | 15 FPS `agg` render of `demo.cast` (9.41 MB). |
| `demo.mp4` | H.264 `yuv420p` + `faststart` encode of `demo.gif` (812×432, 5.71 MB). |
| `demo.svg` | `asg` vector render of `demo-v3.cast` (132 frames, 14.0 MB). |

## Interactive Authoring Workflow

- **Record keyframes:** Run `.\fractty.exe` and press `k` / `K` to append the current frame to `keyframes.jsonl` in the repo root (move any existing `keyframes.jsonl` into `work/` first to start fresh).
- **Resume with CLI overrides:**
  ```powershell
  .\fractty.exe --last --palette GameBoy --glyphs quad
  ```
- **Preview a storyboard:**
  ```powershell
  .\fractty.exe --play work\beat-demo.jsonl
  ```
  Controls: `Space` (pause/resume), `r`/`R` (replay), `q`/`Esc`/`Ctrl+C` (quit).
- **Optional per-line JSONL timing fields:**
  - `"hold_ms"`: override default `1000ms` beat hold
  - `"tween_ms"`: override default `500ms` hop duration
  - `"snap": true`: jump directly with zero tween frames (used for beat-synced slideshows and exact bookend returns)

## Export Pipeline (Windows + WSL)

Always pass `--bg 282a36` when exporting casts meant for [`agg`](https://github.com/asciinema/agg)'s default theme or [`asg`](https://github.com/kingsword09/asg) `--theme dracula` so glow backgrounds blend seamlessly.

```powershell
# 1. Headless asciicast v2 export (20 FPS, run-based ANSI diffing)
.\fractty.exe --bg 282a36 --play work\demo.jsonl --cast work\demo.cast

# 2. Render GIF with agg
$env:LOCALAPPDATA\Microsoft\WinGet\Links\agg.exe `
  --font-size 18 --line-height 1.0 --fps-cap 20 `
  --text-font-family "Cascadia Mono,JetBrains Mono,Consolas,DejaVu Sans Mono" `
  work\demo.cast work\demo.gif

# 3. Encode web-ready MP4 with ffmpeg (C:\msys64\ucrt64\bin\ffmpeg.exe)
ffmpeg -y -i work\demo.gif -movflags +faststart -pix_fmt yuv420p `
  -vf "pad=ceil(iw/2)*2:ceil(ih/2)*2" -c:v libx264 -crf 18 -preset slow work\demo.mp4

# 4. Convert v2 -> v3 in WSL (note: full path required for non-login shells)
wsl.exe -e sh -c '$HOME/.cargo/bin/asciinema convert --overwrite work/demo.cast work/demo-v3.cast'

# 5. Render animated or static SVG with asg
$env:USERPROFILE\.cargo\bin\asg.exe work\demo-v3.cast work\demo.svg `
  --window --no-cursor --line-height 1.0 --fps 20 --theme dracula -v
```

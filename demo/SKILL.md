---
name: fractty-demo
description: >-
  Use this skill when choreographing, modifying, playing back, or exporting
  fractty demo recordings (keyframes JSONL, --play, --cast, agg GIF, ffmpeg MP4,
  WSL asciinema v2-to-v3 conversion, or ASG SVG renders).
---

# fractty Demo Authoring & Export

## Guardrails

- **Keep authoring flags undocumented.** Do not add `--last`, `--play`, or
  `--cast` to `fs.Usage`, `fractty.1`, or shell completions; `manpage_test.go`
  and `cmd/gen-completions/main_test.go` fail if `--help` lists undocumented flags.
- **CLI rotation flag is `--rotate <deg>`**, not `--angle`.
- **Avoid photosensitive strobing.** Do not flip `invert` or alternate sharply
  contrasting dark/bright palettes frame-to-frame at high BPMs. At fast tempos
  (140–250 BPM), group palettes into cohesive runs of 3–6 frames.
- **Palette & location preferences:**
  - Prefer: `Ocean`, `Sunset`, `Spectrum`, `Aurora`, `Twilight`, `Emerald`,
    `AmberCRT`, `GreenCRT`, `GameBoy`, `CGA`, `PICO8`, `Grayscale`.
  - Skip unless explicitly requested: `Fire`, `C64`, `ANSI16`, `Inferno`,
    `Viridis`, `Plasma`, and Seahorse Valley.
- **Camera choreography:**
  - When opening from the filled 1978 `[ *]` overview, keep Beat 1 and Beat 2
    on the exact same camera before starting motion/zoom.
  - Use `"snap": true` for beat-synced slideshows and exact bookend returns
    (zero tween frames).
  - Never switch glyphs mid-tween during camera flights.

## Verified Non-Seahorse Upright Minibrots (Silhouette-Calibrated to P1 `-0.50`)

| Name | `re` | `im` | Base Zoom | Base Angle |
|---|---|---|---|---|
| P1 Overview | `-0.50` | `0.0` | `1.28` | `0°` (`iter: 100`, manual) |
| P3 Real-axis | `-1.763896864350764` | `0.0` | `68.8731` | `0°` |
| P5 Real-axis | `-1.627426060249578` | `0.0` | `316.9288` | `0°` |
| P6 Real-axis | `-1.478475978166794` | `0.0` | `251.8965` | `0°` |
| P4 Real-axis | `-1.941291012195387` | `0.0` | `1296.9061` | `0°` |
| Rabbit P4 | `-0.159981715159505` | `1.034622069508045` | `154.2794` | `38.2006°` |
| Feigenbaum P24 | `-1.404644943217024` | `0.0` | `5847.6140` | `0°` |

## Export Pipeline (Windows + WSL)

Always pass `--bg 282a36` when exporting casts intended for `agg`'s default
theme or `asg --theme dracula` so glow cells blend cleanly without dark boxes.

1. **Export asciicast v2:**
   ```powershell
   .\fractty.exe --bg 282a36 --play keyframes.jsonl --cast demo.cast
   ```
2. **Render GIF with `agg`:**
   ```powershell
   $env:LOCALAPPDATA\Microsoft\WinGet\Links\agg.exe `
     --font-size 18 --line-height 1.0 --fps-cap 20 `
     --text-font-family "Cascadia Mono,JetBrains Mono,Consolas,DejaVu Sans Mono" `
     demo.cast demo.gif
   ```
3. **Encode compact MP4 with `ffmpeg` (`C:\msys64\ucrt64\bin\ffmpeg.exe`):**
   ```powershell
   ffmpeg -y -i demo.gif -movflags +faststart -pix_fmt yuv420p `
     -vf "pad=ceil(iw/2)*2:ceil(ih/2)*2" -c:v libx264 -crf 18 -preset slow demo.mp4
   ```
4. **Convert v2 → v3 in WSL (requires `BypassSandbox: true` and full path):**
   ```powershell
   wsl.exe -e sh -c '$HOME/.cargo/bin/asciinema convert --overwrite demo.cast demo-v3.cast'
   ```
5. **Render SVG with `asg`:**
   ```powershell
   $env:USERPROFILE\.cargo\bin\asg.exe demo-v3.cast demo.svg `
     --window --no-cursor --line-height 1.0 --fps 20 --theme dracula -v
   ```

## JSONL Authoring Reminders

- `k` / `K` always appends to `keyframes.jsonl`; move the file aside before
  starting a fresh recording.
- `--last` resumes from the last line of `keyframes.jsonl` with CLI overrides.
- Optional per-line fields: `hold_ms`, `tween_ms`, `snap`.

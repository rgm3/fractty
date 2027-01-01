import json

P1_MAIN = {
    "re": -0.50,
    "im": 0.0,
    "zoom": 1.06,
    "base_angle": 0.0,
    "max_iter": 100,
}

# Rabbit P4: crisp dead-center minibrot with dramatic high-contrast radial dendrite arms,
# zero Seahorse Valley, fast rendering, smooth exterior gradients.
RABBIT_P4 = {
    "re": -0.159981715159505,
    "im": 1.034622069508045,
    "zoom": 128.0,
    "base_angle": 38.2006,
    "max_iter": 900,
}

FRAME_MS = 50  # 20 FPS

# Beat schedule for the 360-degree rotation (~26.5s, 62 beats: 75 -> 140 -> 240 -> 85 BPM).
# Only rotation-friendly isotropic glyphs (ascii, shade, half, quad, mosaic, braille)
# and smooth continuous palettes (no discrete CGA/GameBoy/PICO8 during rotation).
# Palette runs of 4-8 beats avoid photosensitive strobing at fast tempos.
SPIN_BEATS = [
    # Act A: Monochrome & CRT warmup (75 -> 110 BPM)
    {"bpm": 75,  "color": "mono",      "palette": "Grayscale", "glyphs": "ascii",   "glow": "off", "dither": "none",  "cs": 1.0},
    {"bpm": 80,  "color": "mono",      "palette": "Grayscale", "glyphs": "shade",   "glow": "off", "dither": "none",  "cs": 1.0},
    {"bpm": 85,  "color": "mono",      "palette": "Grayscale", "glyphs": "half",    "glow": "off", "dither": "bayer", "cs": 1.0},
    {"bpm": 90,  "color": "mono",      "palette": "Grayscale", "glyphs": "quad",    "glow": "off", "dither": "bayer", "cs": 1.0},
    {"bpm": 95,  "color": "mono",      "palette": "Grayscale", "glyphs": "braille", "glow": "off", "dither": "bayer", "cs": 1.0},
    {"bpm": 100, "color": "truecolor", "palette": "Grayscale", "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 105, "color": "truecolor", "palette": "Grayscale", "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 110, "color": "truecolor", "palette": "AmberCRT",  "glyphs": "ascii",   "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 115, "color": "truecolor", "palette": "AmberCRT",  "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 120, "color": "truecolor", "palette": "AmberCRT",  "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 125, "color": "truecolor", "palette": "GreenCRT",  "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 130, "color": "truecolor", "palette": "GreenCRT",  "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.0},
    {"bpm": 135, "color": "truecolor", "palette": "GreenCRT",  "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.0},

    # Act B: Truecolor acceleration (140 -> 200 BPM), cohesive 5-beat palette runs
    {"bpm": 140, "color": "truecolor", "palette": "Ocean",     "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 145, "color": "truecolor", "palette": "Ocean",     "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 150, "color": "truecolor", "palette": "Ocean",     "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 155, "color": "truecolor", "palette": "Ocean",     "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 160, "color": "truecolor", "palette": "Ocean",     "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.05},

    {"bpm": 165, "color": "truecolor", "palette": "Aurora",    "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 170, "color": "truecolor", "palette": "Aurora",    "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 175, "color": "truecolor", "palette": "Aurora",    "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 180, "color": "truecolor", "palette": "Aurora",    "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 185, "color": "truecolor", "palette": "Aurora",    "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.1},

    {"bpm": 190, "color": "truecolor", "palette": "Emerald",   "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 195, "color": "truecolor", "palette": "Emerald",   "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 200, "color": "truecolor", "palette": "Emerald",   "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 205, "color": "truecolor", "palette": "Emerald",   "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 210, "color": "truecolor", "palette": "Emerald",   "glyphs": "ascii",   "glow": "on",  "dither": "none",  "cs": 1.1},

    # Act C: High-tempo climax (220-240 BPM), cohesive 6-beat palette runs
    {"bpm": 220, "color": "truecolor", "palette": "Spectrum",  "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 225, "color": "truecolor", "palette": "Spectrum",  "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 230, "color": "truecolor", "palette": "Spectrum",  "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 235, "color": "truecolor", "palette": "Spectrum",  "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Spectrum",  "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Spectrum",  "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.15},

    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 240, "color": "truecolor", "palette": "Sunset",    "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.15},

    {"bpm": 240, "color": "truecolor", "palette": "Twilight",  "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 235, "color": "truecolor", "palette": "Twilight",  "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 230, "color": "truecolor", "palette": "Twilight",  "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 220, "color": "truecolor", "palette": "Twilight",  "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.15},
    {"bpm": 210, "color": "truecolor", "palette": "Twilight",  "glyphs": "shade",   "glow": "on",  "dither": "none",  "cs": 1.15},

    # Act D: Smooth deceleration into upright landing (200 -> 85 BPM), ending in Sunset
    # so the jump cut into Sunset line cooldown has seamless color continuity.
    {"bpm": 195, "color": "truecolor", "palette": "Ocean",     "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 180, "color": "truecolor", "palette": "Ocean",     "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 165, "color": "truecolor", "palette": "Ocean",     "glyphs": "mosaic",  "glow": "on",  "dither": "none",  "cs": 1.1},
    {"bpm": 150, "color": "truecolor", "palette": "Aurora",    "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 135, "color": "truecolor", "palette": "Sunset",    "glyphs": "half",    "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 120, "color": "truecolor", "palette": "Sunset",    "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 105, "color": "truecolor", "palette": "Sunset",    "glyphs": "braille", "glow": "on",  "dither": "none",  "cs": 1.05},
    {"bpm": 90,  "color": "truecolor", "palette": "Sunset",    "glyphs": "quad",    "glow": "on",  "dither": "none",  "cs": 1.0},
]

# Main overview camera matched to P1_MAIN so the silhouette stays the exact same
# perceptual size from opening -> Rabbit P4 spin -> line cooldown -> bookend.
COOLDOWN_OVERVIEW = {
    "re": -0.50,
    "im": 0.0,
    "zoom": 1.06,
    "base_angle": 0.0,
    "max_iter": 520,
}

# Tight 12-frame line contraction (Sunset -> CGA -> GameBoy -> mono, 3 frames each)
# at 160ms/frame (~1.92s total), keeping a smooth -0.03 color_scale step per frame.
COOLDOWN_LINE_STEPS = [
    ("truecolor", "Sunset",  "none",  "auto", 1.00),
    ("truecolor", "Sunset",  "none",  "auto", 0.97),
    ("truecolor", "Sunset",  "none",  "auto", 0.94),
    ("truecolor", "CGA",     "bayer", "off",  0.91),
    ("truecolor", "CGA",     "bayer", "off",  0.88),
    ("truecolor", "CGA",     "bayer", "off",  0.85),
    ("truecolor", "GameBoy", "bayer", "off",  0.82),
    ("truecolor", "GameBoy", "bayer", "off",  0.79),
    ("truecolor", "GameBoy", "bayer", "off",  0.76),
    ("mono",      "GameBoy", "bayer", "off",  0.73),
    ("mono",      "GameBoy", "bayer", "off",  0.70),
    ("mono",      "GameBoy", "bayer", "off",  0.67),
]

COOLDOWN_BEATS = [
    {
        "hold_ms": 160,
        "color": color,
        "palette": pal,
        "glyphs": "line",
        "glow": glow,
        "dither": dither,
        "cs": cs,
    }
    for color, pal, dither, glow, cs in COOLDOWN_LINE_STEPS
]
COOLDOWN_BEATS.extend([
    {"hold_ms": 550, "color": "truecolor", "palette": "Grayscale", "glyphs": "ascii-hd",   "glow": "off", "dither": "none", "cs": 1.0},
    {"hold_ms": 350, "color": "mono",      "palette": "Grayscale", "glyphs": "ascii-fine", "glow": "off", "dither": "none", "cs": 1.0},
    {"hold_ms": 350, "color": "mono",      "palette": "Grayscale", "glyphs": "ascii",      "glow": "off", "dither": "none", "cs": 1.0},
    {"hold_ms": 350, "color": "mono",      "palette": "Grayscale", "glyphs": "shade",      "glow": "off", "dither": "none", "cs": 1.0},
])


def make_frame(idx, loc, angle_deg, color, pal, glyphs, glow, dither, cs, hold_ms, manual_iter=False, custom_glyphs=None):
    ang = round(angle_deg % 360.0, 4)
    kf = {
        "index": idx,
        "timestamp": "2026-12-31T22:15:00Z",
        "re": f"{loc['re']:.30f}",
        "im": f"{loc['im']:.30f}",
        "zoom": loc["zoom"],
        "max_iter": loc["max_iter"],
        "color": color,
        "palette": pal,
        "dither": dither,
        "glyphs": glyphs,
        "attrs": True,
        "glow": glow,
        "color_scale": cs,
        "auto_color_scale": 1,
        "aspect": 0.5,
        "screen_w": 80,
        "screen_h": 23,
        "hold_ms": hold_ms,
        "snap": True,
    }
    if ang != 0.0:
        kf["angle_deg"] = ang
    if manual_iter:
        kf["manual_iter"] = True
    if custom_glyphs:
        kf["custom_glyphs"] = custom_glyphs
    return kf


out = []
idx = 1

# Opening: Beat 1 & Beat 2 hold static on exact same P1 Main camera (0 deg)
out.append(make_frame(idx, P1_MAIN, 0.0, "mono", "Grayscale", "custom", "off", "none", 1.0, 850, manual_iter=True, custom_glyphs=" *"))
idx += 1
out.append(make_frame(idx, P1_MAIN, 0.0, "mono", "Grayscale", "ascii", "off", "none", 1.0, 850, manual_iter=True))
idx += 1

# Spinning section: smooth 20 FPS rotation around Rabbit P4 from 0 -> 360 deg
# Angular velocity is coupled to smoothed BPM^1.35 with a soft ease-in and
# a cubic ease-out landing tail so it coasts smoothly into the upright cooldown.
beat_frame_counts = [max(1, round((60000.0 / b["bpm"]) / FRAME_MS)) for b in SPIN_BEATS]
total_spin_frames = sum(beat_frame_counts)

# Build per-frame raw angular velocity from each beat's BPM
raw_bpm = []
for b, n_frames in zip(SPIN_BEATS, beat_frame_counts):
    raw_bpm.extend([b["bpm"]] * n_frames)

# Smooth velocity with a moving average (radius = 15 frames = 0.75s)
radius = 15
smoothed_w = []
for i in range(total_spin_frames):
    lo = max(0, i - radius)
    hi = min(total_spin_frames, i + radius + 1)
    avg_bpm = sum(raw_bpm[lo:hi]) / (hi - lo)
    w = (avg_bpm / 75.0) ** 1.35
    u = (i + 0.5) / total_spin_frames
    # Gentle ease-in over first 10%
    if u < 0.10:
        t = u / 0.10
        w *= 0.20 + 0.80 * (t * t * (3.0 - 2.0 * t))
    # Longer cubic ease-out landing over final 18% (coasts down to a near-stop)
    elif u > 0.82:
        t = (u - 0.82) / 0.18
        w *= (1.0 - t) ** 3 + 0.04 * (1.0 - t)
    smoothed_w.append(w)

# Normalize cumulative integral to 360.0 deg across (total_spin_frames + 1) steps
# so the first cooldown frame lands cleanly at 360.0 (= 0.0 mod 360).
total_w = sum(smoothed_w)
cum_deg = []
acc = 0.0
for w in smoothed_w:
    acc += w
    cum_deg.append((acc / total_w) * 360.0 * (total_spin_frames / (total_spin_frames + 0.05)))

spin_f = 0
for b, n_frames in zip(SPIN_BEATS, beat_frame_counts):
    for _ in range(n_frames):
        angle = RABBIT_P4["base_angle"] + cum_deg[spin_f]
        spin_f += 1
        out.append(make_frame(
            idx, RABBIT_P4, angle,
            b["color"], b["palette"], b["glyphs"], b["glow"], b["dither"], b["cs"],
            FRAME_MS,
        ))
        idx += 1

deltas = [cum_deg[0]] + [cum_deg[i] - cum_deg[i - 1] for i in range(1, len(cum_deg))]
print(
    f"Rotation speed (deg/frame): start={deltas[0]:.3f}, "
    f"peak={max(deltas):.3f}, end={deltas[-1]:.3f}"
)

# Jump cut from Rabbit P4 to the main overview for the non-rotating cool-down / devolve section
for b in COOLDOWN_BEATS:
    out.append(make_frame(
        idx, COOLDOWN_OVERVIEW, COOLDOWN_OVERVIEW["base_angle"],
        b["color"], b["palette"], b["glyphs"], b["glow"], b["dither"], b["cs"],
        b["hold_ms"],
    ))
    idx += 1

# Exact bookend return to P1 Main 1978 [ *], then crisp perceptual wink-out before looping
for ramp, hold_ms in [(" *", 750), (" +", 120), (" -", 120), (" ·", 120), (" ,", 110), (" .", 110), ("  ", 450)]:
    out.append(make_frame(idx, P1_MAIN, 0.0, "mono", "Grayscale", "custom", "off", "none", 1.0, hold_ms, manual_iter=True, custom_glyphs=ramp))
    idx += 1

total_ms = sum(f["hold_ms"] for f in out)
with open("work/beat-demo.jsonl", "w", encoding="utf-8") as f:
    for kf in out:
        f.write(json.dumps(kf) + "\n")

print(
    f"Wrote {len(out)} frames to work/beat-demo.jsonl "
    f"({total_spin_frames} spin frames = {total_spin_frames*FRAME_MS/1000:.2f}s, "
    f"total duration = {total_ms/1000:.2f}s)"
)

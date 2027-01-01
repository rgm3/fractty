import json

HOLD_MS = 600  # 100 BPM

SCENES = [
    {
        "re": "-0.50",
        "im": "0.0",
        "zoom": 1.06,
        "max_iter": 100,
        "manual_iter": True,
        "views": [
            {"color": "mono", "palette": "Grayscale", "glyphs": "custom", "custom_glyphs": " *", "dither": "none", "glow": "off", "cs": 1.0},
            {"color": "mono", "palette": "Grayscale", "glyphs": "ascii",  "dither": "none", "glow": "off", "cs": 1.0},
        ],
    },
    {
        "re": "-1.763896864350764",
        "im": "0.0",
        "zoom": 68.8731,
        "max_iter": 600,
        "views": [
            {"color": "truecolor", "palette": "AmberCRT", "glyphs": "line",       "dither": "none", "glow": "on", "cs": 1.0},
            {"color": "truecolor", "palette": "GreenCRT", "glyphs": "ascii-fine", "dither": "none", "glow": "on", "cs": 1.0},
        ],
    },
    {
        "re": "-1.627426060249578",
        "im": "0.0",
        "zoom": 316.9288,
        "max_iter": 900,
        "views": [
            {"color": "truecolor", "palette": "GameBoy", "glyphs": "quad",  "dither": "bayer", "glow": "off", "cs": 1.0},
            {"color": "truecolor", "palette": "CGA",     "glyphs": "shade", "dither": "bayer", "glow": "off", "cs": 1.0},
        ],
    },
    {
        "re": "-0.159981715159505",
        "im": "1.034622069508045",
        "zoom": 128.0,
        "angle_deg": 38.2006,
        "max_iter": 900,
        "views": [
            {"color": "truecolor", "palette": "Ocean",  "glyphs": "braille", "dither": "none", "glow": "on", "cs": 1.05},
            {"color": "truecolor", "palette": "Aurora", "glyphs": "mosaic",  "dither": "none", "glow": "on", "cs": 1.05},
        ],
    },
    {
        "re": "0.273302622322136",
        "im": "0.582075461366649",
        "zoom": 95.0,
        "angle_deg": 78.572,
        "max_iter": 1200,
        "views": [
            {"color": "truecolor", "palette": "Sunset", "glyphs": "line", "dither": "none", "glow": "on", "cs": 1.0},
            {"color": "truecolor", "palette": "Sunset", "glyphs": "half", "dither": "none", "glow": "on", "cs": 1.1},
        ],
    },
    {
        "re": "-1.478475978166794",
        "im": "0.0",
        "zoom": 251.8965,
        "max_iter": 900,
        "views": [
            {"color": "truecolor", "palette": "Emerald", "glyphs": "quad",     "dither": "none", "glow": "on", "cs": 1.05},
            {"color": "truecolor", "palette": "Emerald", "glyphs": "ascii-hd", "dither": "none", "glow": "on", "cs": 1.05},
        ],
    },
    {
        "re": "-1.941291012195387",
        "im": "0.0",
        "zoom": 1296.9061,
        "max_iter": 1100,
        "views": [
            {"color": "truecolor", "palette": "PICO8",    "glyphs": "half",    "dither": "bayer", "glow": "off", "cs": 1.0},
            {"color": "truecolor", "palette": "Twilight", "glyphs": "braille", "dither": "none",  "glow": "on",  "cs": 1.1},
        ],
    },
    {
        "re": "-1.404644943217024",
        "im": "0.0",
        "zoom": 5847.6140,
        "max_iter": 2000,
        "views": [
            {"color": "truecolor", "palette": "Spectrum", "glyphs": "mosaic", "dither": "none", "glow": "on", "cs": 1.1},
            {"color": "truecolor", "palette": "Spectrum", "glyphs": "line",   "dither": "none", "glow": "on", "cs": 1.0},
        ],
    },
]

out = []
idx = 1
for sc in SCENES:
    for v in sc["views"]:
        kf = {
            "index": idx,
            "timestamp": "2026-12-31T23:00:00Z",
            "re": sc["re"],
            "im": sc["im"],
            "zoom": sc["zoom"],
            "max_iter": sc["max_iter"],
            "color": v["color"],
            "palette": v["palette"],
            "dither": v["dither"],
            "glyphs": v["glyphs"],
            "attrs": True,
            "glow": v["glow"],
            "color_scale": v["cs"],
            "auto_color_scale": 1,
            "aspect": 0.5,
            "screen_w": 80,
            "screen_h": 23,
            "hold_ms": HOLD_MS,
            "snap": True,
        }
        if sc.get("angle_deg"):
            kf["angle_deg"] = sc["angle_deg"]
        if sc.get("manual_iter"):
            kf["manual_iter"] = True
        if v.get("custom_glyphs"):
            kf["custom_glyphs"] = v["custom_glyphs"]
        out.append(kf)
        idx += 1

with open("work/slideshow.jsonl", "w", encoding="utf-8") as f:
    for kf in out:
        f.write(json.dumps(kf) + "\n")

print(f"Wrote {len(out)} frames ({len(SCENES)} scenes x 2 views) to work/slideshow.jsonl ({len(out)*HOLD_MS/1000:.1f}s @ 100 BPM)")

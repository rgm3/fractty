# `fractty` Glyph Ramps

Ready-to-paste command lines for `fractty` custom ramps (default `--aspect 0.50`). Drop `--print 80x24` at the end to explore interactively, or add `--color mono` for plain UTF-8 output without ANSI codes.

## Hearts

```sh
# Full color-gradient hearts
./fractty --glyphs "[🤍🩶🩷💗💖💘❤️🧡💛💚🩵💙💜🤎🖤]" --iter 32 --print 80x24

# Pink/red heart burst on empty space
./fractty --glyphs "[ 🩷❤️💗💖💘]" --iter 32 --invert --print 80x24

# Binary heart mask
./fractty --glyphs "[ ❤️]" --iter 32 --print 80x24
```

## Skin-Tone Variants

```sh
# Waving hands (light -> dark)
./fractty --glyphs "[👋🏻👋🏼👋🏽👋🏾👋🏿]" --iter 32 --invert --print 80x24

# Thumbs up gradient
./fractty --glyphs "[👍🏻👍🏼👍🏽👍🏾👍🏿]" --iter 32 --print 80x24

# Open hands (dark -> light)
./fractty --glyphs "[✋🏿✋🏾✋🏽✋🏼✋🏻]" --iter 32 --invert --print 80x24

# Clapping
./fractty --glyphs "[👏🏻👏🏼👏🏽👏🏾👏🏿]" --iter 32 --print 80x24

# Heart hands (requires U+1FAF6 font support)
./fractty --glyphs "[🫶🏻🫶🏼🫶🏽🫶🏾🫶🏿]" --iter 32 --invert --print 80x24
```

## Shaded Unicode & Dither Textures

```sh
# Classic shade blocks
./fractty --glyphs "[ ░▒▓█]" --iter 32 --invert --print 80x24

# Crosshatch / diagonal engraving
./fractty --glyphs "[ ╱╳╬█]" --iter 32 --invert --print 80x24

# Braille density ramp
./fractty --glyphs "[⠀⠁⠃⠇⠏⠟⠿⣿]" --iter 32 --invert --print 80x24

# Box-drawing wireframes
./fractty --glyphs "[ ╌─┼╋█]" --iter 32 --invert --print 80x24
./fractty --glyphs "[ ·┈─═╋╬█]" --iter 32 --invert --print 80x24
```

## 8-bit ASCII Examples

```sh
# Concentric dots / bubbles
./fractty --glyphs "[ ·•◦○◎●]" --iter 32 --invert --print 80x24

# Square fills
./fractty --glyphs "[ ▫▪◻◼■]" --iter 32 --invert --print 80x24

# Choppy halftone edges
./fractty --glyphs "[ ▖▚▜█]" --iter 32 --invert --print 80x24

# Signal / bar meter
./fractty --glyphs "[ ▁▂▃▄▅▆▇█]" --iter 32 --invert --print 80x24

# Playing card suits (hollow -> solid)
./fractty --glyphs "[ ♢♡♧♤♦♥♣♠]" --iter 32 --print 80x24
```

## Thematic & Chaotic

```sh
# Astronomy / sparkles
./fractty --glyphs "[ ·*✦✧✶✴✹]" --iter 32 --print 80x24

# Music notes
./fractty --glyphs "[ ♪♫♬♩]" --iter 32 --print 80x24

# Currency
./fractty --glyphs "[ .¢$£€¥₩]" --iter 32 --print 80x24

# Moon phases
./fractty --glyphs "[🌑🌒🌓🌔🌕]" --iter 24 --invert --print 80x24

# Full-spectrum squares
./fractty --glyphs "[⬛🟫🟥🟧🟨🟩🩵🟦🟪🩷⬜]" --iter 32 --print 80x24

# Forest & growth
./fractty --glyphs "[🟫🌱🌿🌳🌲]" --iter 32 --print 80x24

# Weather & fire
./fractty --glyphs "[💧🌊🌫🔥💥]" --iter 32 --print 80x24
```

## Hanzi

```sh
# Stroke density
./fractty --glyphs "[　丶一二三十口日月中木田目晶黑龘]" --iter 32 --invert --print 80x24

# Calligraphy density
./fractty --glyphs "[一二三干王土玉田目石草繁龜鬱]" --iter 32 --invert --print 80x24

# Nature & elements
./fractty --glyphs "[空水山木火金石雨風花森黑雷]" --iter 32 --invert --print 80x24

# Wood-block / grid progression
./fractty --glyphs "[　口回品目田由甲晶森疊龘]" --iter 32 --invert --print 80x24
```

## Large Multilingual Ramps

```sh
# Narrow 1-column mix: Latin + Greek + Cyrillic (~71 stops)
./fractty --glyphs "[ .·,´^:;¡i!ıΙιіІгΓсСѵѴοОоаАеЕкКтТпПнНрРмМвВзЗфФхХдДжЖшШщЩыЫюЮяЯθΘΦΨΩДЖЩ]" --iter 64 --print 80x24

# Wide 2-column CJK Hanzi density ramp (~42 stops)
./fractty --glyphs "[　丶一二三十口日月中木水火土田目白石金林古右左叶名同回品星草茶花森晶黑疊繁龜鬱龍龖龘]" --iter 64 --invert --print 80x24

# East Asian mix: Katakana + Hangul Jamo + Hanzi (~40 stops)
./fractty --glyphs "[　・丶一ノニ二三ト十ロ口日ヒ月木水火土田目白ㅇㄴㄱㄷㅁㅂㅅㅈㅊㅋㅌㅍㅎ森晶繁鬱龘]" --iter 64 --invert --print 80x24

# Mixed-width: ASCII + Greek + Cyrillic + Hanzi + blocks + emoji (~40 stops)
./fractty --glyphs "[ .·:一αβг口λЖ日шΦ月ψΨ田ΩДЖ森晶黑░▒▓█🌱🌿🌳🌲🌑🌒🌓🌔🌕❤️🔥]" --iter 64 --print 80x24
```

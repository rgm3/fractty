# `fractty` Glyph Ramps

Ready-to-paste command lines for `fractty` custom ramps (`--size 80x24`, default `--aspect 0.50`). Drop `--size 80x24 --print` to explore interactively, or add `--color mono` for plain UTF-8 output without ANSI codes.

## Hearts

```sh
# Full color-gradient hearts
./fractty --glyphs "[🤍🩶🩷💗💖💘❤️🧡💛💚🩵💙💜🤎🖤]" --size 80x24 --iter 32 --print

# Pink/red heart burst on empty space
./fractty --glyphs "[ 🩷❤️💗💖💘]" --size 80x24 --iter 32 --invert --print

# Binary heart mask
./fractty --glyphs "[ ❤️]" --size 80x24 --iter 32 --print
```

## Skin-Tone Variants

```sh
# Waving hands (light -> dark)
./fractty --glyphs "[👋🏻👋🏼👋🏽👋🏾👋🏿]" --size 80x24 --iter 32 --invert --print

# Thumbs up gradient
./fractty --glyphs "[👍🏻👍🏼👍🏽👍🏾👍🏿]" --size 80x24 --iter 32 --print

# Open hands (dark -> light)
./fractty --glyphs "[✋🏿✋🏾✋🏽✋🏼✋🏻]" --size 80x24 --iter 32 --invert --print

# Clapping
./fractty --glyphs "[👏🏻👏🏼👏🏽👏🏾👏🏿]" --size 80x24 --iter 32 --print

# Heart hands (requires U+1FAF6 font support)
./fractty --glyphs "[🫶🏻🫶🏼🫶🏽🫶🏾🫶🏿]" --size 80x24 --iter 32 --invert --print
```

## Shaded Unicode & Dither Textures

```sh
# Classic shade blocks
./fractty --glyphs "[ ░▒▓█]" --size 80x24 --iter 32 --invert --print

# Crosshatch / diagonal engraving
./fractty --glyphs "[ ╱╳╬█]" --size 80x24 --iter 32 --invert --print

# Braille density ramp
./fractty --glyphs "[⠀⠁⠃⠇⠏⠟⠿⣿]" --size 80x24 --iter 32 --invert --print

# Box-drawing wireframes
./fractty --glyphs "[ ╌─┼╋█]" --size 80x24 --iter 32 --invert --print
./fractty --glyphs "[ ·┈─═╋╬█]" --size 80x24 --iter 32 --invert --print
```

## 8-bit ASCII Examples

```sh
# Concentric dots / bubbles
./fractty --glyphs "[ ·•◦○◎●]" --size 80x24 --iter 32 --invert --print

# Square fills
./fractty --glyphs "[ ▫▪◻◼■]" --size 80x24 --iter 32 --invert --print

# Choppy halftone edges
./fractty --glyphs "[ ▖▚▜█]" --size 80x24 --iter 32 --invert --print

# Signal / bar meter
./fractty --glyphs "[ ▁▂▃▄▅▆▇█]" --size 80x24 --iter 32 --invert --print

# Playing card suits (hollow -> solid)
./fractty --glyphs "[ ♢♡♧♤♦♥♣♠]" --size 80x24 --iter 32 --print
```

## Thematic & Chaotic

```sh
# Astronomy / sparkles
./fractty --glyphs "[ ·*✦✧✶✴✹]" --size 80x24 --iter 32 --print

# Music notes
./fractty --glyphs "[ ♪♫♬♩]" --size 80x24 --iter 32 --print

# Currency
./fractty --glyphs "[ .¢$£€¥₩]" --size 80x24 --iter 32 --print

# Moon phases
./fractty --glyphs "[🌑🌒🌓🌔🌕]" --size 80x24 --iter 24 --invert --print

# Full-spectrum squares
./fractty --glyphs "[⬛🟫🟥🟧🟨🟩🩵🟦🟪🩷⬜]" --size 80x24 --iter 32 --print

# Forest & growth
./fractty --glyphs "[🟫🌱🌿🌳🌲]" --size 80x24 --iter 32 --print

# Weather & fire
./fractty --glyphs "[💧🌊🌫🔥💥]" --size 80x24 --iter 32 --print
```

## Hanzi

```sh
# Stroke density (sparse -> dense)
./fractty --glyphs "[一十口日月田晶龘]" --size 80x24 --iter 32 --invert --print

# Calligraphy density
./fractty --glyphs "[一二三王田繁龜鬱]" --size 80x24 --iter 32 --invert --print

# Five elements / nature
./fractty --glyphs "[空水山木火金石黑]" --size 80x24 --iter 32 --invert --print

# Wood-block / grid progression
./fractty --glyphs "[　口回品晶森疊龘]" --size 80x24 --iter 32 --invert --print
```

## Large Multilingual Ramps

```sh
# Narrow 1-column mix: Latin + Greek + Cyrillic (~71 stops)
./fractty --glyphs "[ .·,´^:;¡i!ıΙιіІгΓсСѵѴοОоаАеЕкКтТпПнНрРмМвВзЗфФхХдДжЖшШщЩыЫюЮяЯθΘΦΨΩДЖЩ]" --size 80x24 --iter 64 --print

# Wide 2-column CJK Hanzi density ramp (~42 stops)
./fractty --glyphs "[　丶一二三十口日月中木水火土田目白石金林古右左叶名同回品星草茶花森晶黑疊繁龜鬱龍龖龘]" --size 80x24 --iter 64 --invert --print

# East Asian mix: Katakana + Hangul Jamo + Hanzi (~40 stops)
./fractty --glyphs "[　・丶一ノニ二三ト十ロ口日ヒ月木水火土田目白ㅇㄴㄱㄷㅁㅂㅅㅈㅊㅋㅌㅍㅎ森晶繁鬱龘]" --size 80x24 --iter 64 --invert --print

# Mixed-width: ASCII + Greek + Cyrillic + Hanzi + blocks + emoji (~40 stops)
./fractty --glyphs "[ .·:一αβг口λЖ日шΦ月ψΨ田ΩДЖ森晶黑░▒▓█🌱🌿🌳🌲🌑🌒🌓🌔🌕❤️🔥]" --size 80x24 --iter 64 --print
```

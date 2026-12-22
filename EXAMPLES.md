# `fractty` Examples

Ready-to-paste command lines for custom character sets (default `--aspect 0.50`). Remove `--print 80x23` from
the end to explore interactively, or add `--color mono` for plain UTF-8 output without ANSI codes.

## Retro Printouts

Recreate the [1978 Brooks & Matelski picture][brooks_matelski] (the first
published image of the Mandelbrot set) or [Ken Shirriff's IBM 1401
run][ken_shirriff]:

```sh
# 1978 Brooks & Matelski (78x31, centered 31-row asterisk set)
./fractty --center -0.875,0 --zoom 1.37 --iter 100 --aspect 0.58 --glyphs "[ *]" --color mono --print 78x31

# 2015 IBM 1401 (132x60 fanfold page, 24 iterations)
./fractty --center -0.75,0 --zoom 1.15 --iter 24 --aspect 0.60 --glyphs "[ X]" --color mono --print 132x60
```

```text
                    *    
                    *    
                *********
              ***********
         **** ***********
 *********************** 
         **** ***********
              ***********
                *********
                    *    
                    *    
```

*(25×11 preview of the Brooks & Matelski set.)*

## Hearts

```sh
# Full color-gradient hearts
./fractty --glyphs "[🖤🩶🩷💗💖💘❤️🧡💛💚🩵💙💜🤎🤍]" --color mono --print 80x23

# Pink/red heart burst (space = empty interior)
./fractty --glyphs "[ 🩷❤️💗💖💘]" --print 80x23

# Binary heart mask
./fractty --glyphs "[ ❤️]" --print 80x23
```

## Skin-Tone Variants

```sh
# Sparse-to-dense hand gestures (light -> dark)
./fractty --glyphs "[ 🤏🏻👆🏻👌🏼✌🏼👍🏽✋🏾✊🏿]" --print 80x23

# Sparse-to-dense hand gestures (dark -> light)
./fractty --glyphs "[ 🤏🏿👆🏿✌🏾👌🏾👍🏽✋🏼✊🏻🫶🏻]" --print 80x23
```

## Shaded Unicode & Dither Textures

```sh
# Classic shade blocks (filled bulb)
./fractty --glyphs "[ ░▒▓█]" --invert --print 80x23

# Crosshatch / diagonal engraving
./fractty --glyphs "[ ╱╳╬█]" --print 80x23

# Braille density ramp (filled bulb)
./fractty --glyphs "[⠀⠁⠃⠇⠏⠟⠿⣿]" --invert --print 80x23

# Box-drawing wireframes
./fractty --glyphs "[ ·┈─═╋╬█]" --print 80x23
```

## Geometric & Symbol Examples

```sh
# Concentric dots / bubbles
./fractty --glyphs "[ ·•◦○◎●]" --print 80x23

# Square fills
./fractty --glyphs "[ ▫▪◻◼■]" --print 80x23

# Choppy halftone edges
./fractty --glyphs "[ ▖▚▜█]" --print 80x23

# Signal / bar meter
./fractty --glyphs "[ ▁▂▃▄▅▆▇█]" --print 80x23

# Playing card suits (hollow -> emoji solid)
./fractty --glyphs "[ ♢♡♧♤♦️♥️♣️♠️]" --print 80x23
```

## Thematic & Chaotic

```sh
# Astronomy / sparkles
./fractty --glyphs "[ ·˙°∘*✧✦✶✷✸✹✺✻✼]" --invert --print 80x23

# Music notes
./fractty --glyphs "[ ♭♮♯♩♪♫♬]" --print 80x23

# Currency
./fractty --glyphs "[ .¢¤₺£€$¥₽₹₱₪₴₩]" --print 80x23

# Moon phases (filled bulb)
./fractty --glyphs "[🌑🌒🌓🌔🌕]" --invert --print 80x23

# Full-spectrum squares
./fractty --glyphs "[⬛🟫🟥🟧🟨🟩🟦🟪⬜]" --print 80x23

# Full-spectrum circles
./fractty --glyphs "[⚫🟤🔴🟠🟡🟢🔵🟣⚪]" --print 80x23

# Forest & growth
./fractty --glyphs "[ .🌱🌵🌿☘️🍀🌴🌲🌳🍏🥬🟢]" --invert --palette Emerald --print 80x23
```

## Hanzi

```sh
# Stroke density
./fractty --glyphs "[　丶一二三十口日月中木田目晶黑龘]" --print 80x23

# Nature & elements
./fractty --glyphs "[空水山木火金石雨風花森黑雷]" --print 80x23
```

## Large Multilingual Ramps

```sh
# Narrow 1-column mix: Latin + Greek + Cyrillic
./fractty --glyphs "[ .·,´^:;¡i\!ıΙιіІгΓсСѵѴοОоаАеЕкКтТпПнНрРмМвВзЗфФхХдДжЖшШщЩыЫюЮяЯθΘΦΨΩДЖЩ]" --print 80x23

# Mixed-width: ASCII + Greek + Cyrillic + Hanzi + blocks + emoji
./fractty --glyphs "[ .·:一αβг口λЖ日шΦ月ψΨ田ΩДЖ森晶黑░▒▓█🌱🌿🌳🌲🌑🌒🌓🌔🌕❤️🔥]" --print 80x23
```

[brooks_matelski]: https://en.wikipedia.org/wiki/Mandelbrot_set#History
[ken_shirriff]: http://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html

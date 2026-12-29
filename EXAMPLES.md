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

# Classic DOS / GameBoy nostalgia (CP437 smileys, sun, and diamond)
./fractty --palette gameboy --glyphs "[ .·•◦*♦☺☼☻]" --print 80x23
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

## Emoji

```sh
# Full color-gradient hearts
./fractty --glyphs "[🖤🩶🩷💗💖💘❤️🧡💛💚🩵💙💜🤎🤍]" --color mono --print 80x23

# Skin tone variants - sparse-to-dense hand gestures (light -> dark)
./fractty --glyphs "[ 🤏🏻👆🏻👌🏼✌🏼👍🏽✋🏾✊🏿]" --print 80x23

# Moon phases (filled bulb)
./fractty --glyphs "[🌑🌒🌓🌔🌕]" --invert --print 80x23

# Full-spectrum squares
./fractty --glyphs "[⬛🟫🟥🟧🟨🟩🟦🟪⬜]" --print 80x23

# Forest & growth
./fractty --glyphs "[ .🌱🐛🫒🐢🌵🌿☘️🍀🌴🌲🌳🍏🥬🟢]" --invert --palette Emerald --print 80x23
```

## Shaded Unicode & Dither Textures

```sh
# Classic shade blocks (filled bulb)
./fractty --glyphs "[ ░▒▓█]" --invert --print 80x23

# Crosshatch / diagonal engraving
./fractty --glyphs "[ ╱╳╬█]" --print 80x23

# Box-drawing wireframes
./fractty --glyphs "[ ·┈─═╋╬█]" --print 80x23
```

## Geometric & Symbol Examples

```sh
# Astronomy / sparkles
./fractty --glyphs "[ ·˙°∘*✧✦✶✷✸✹✺✻✼]" --invert --print 80x23

# Concentric dots / bubbles
./fractty --glyphs "[ ·•◦○◎●]" --print 80x23

# Square fills
./fractty --glyphs "[ ▫▪◻◼■]" --print 80x23

# Signal / bar meter
./fractty --glyphs "[ ▁▂▃▄▅▆▇█]" --print 80x23
```

## International

```sh
# Hanzi stroke density
./fractty --glyphs "[　丶一二三十口日月中木田目晶黑龘]" --print 80x23

# Hanzi nature & elements
./fractty --glyphs "[空水山木火金石雨風花森黑雷]" --print 80x23

# European scripts (Latin diacritics + Greek + Cyrillic)
./fractty --glyphs "[ ·,´:¡iìıíîïéèêëñçøåæßαβγδλμξπσΦΨΩгжзклмнпрфхцчшщыюяДЖЩ]" --print 80x23
```

## Unicode & Width Stress Test

```sh
# Mixed-width + grapheme clusters: ASCII, combining mark, Greek, Cyrillic,
# Hanzi, blocks, emoji, VS16, skin tone, ZWJ, and flag
./fractty --glyphs "[ .·:éαβг口λЖ日шΦ月ψΨ田ΩДЖ森晶黑░▒▓█🌱🌿🌳🌲🌑🌒🌓🌔🌕❤️👍🏽👩‍💻🇺🇸🔥]" --print 80x23
```

[brooks_matelski]: https://en.wikipedia.org/wiki/Mandelbrot_set#History
[ken_shirriff]: http://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html

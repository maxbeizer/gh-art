# gh-art

A hi-fi ASCII art screensaver for the GitHub CLI.

![demo](demo.gif)

## Install

```bash
gh extension install maxbeizer/gh-art
```

## Usage

```bash
gh art                          # start screensaver
gh art --interval 10s           # custom rotation interval
gh art --reveal                 # draw each artwork progressively
gh art --reveal-style flip      # pick the animation (implies --reveal)
gh art list                     # list available artworks
gh art show <name>              # show a specific artwork
gh art show <name> --reveal     # animate a single artwork
gh art import <file>            # add your own artwork
```

Artworks are centred and shrunk to fit the terminal, and redrawn when you resize it. The screensaver runs on the alternate screen, so your scrollback is untouched when you quit.

### Reveal styles

| Style | Effect |
|-------|--------|
| `typewriter` | Characters appear in reading order (default) |
| `random` | Characters appear in random order |
| `fade` | Brightest areas first, then progressively darker ones |
| `flip` | The current artwork morphs into the next, tile by tile |

### Controls

| Key | Action |
|-----|--------|
| `Tab` / `n` | Next artwork |
| `Shift-Tab` / `p` | Previous artwork |
| `q` / `Ctrl-C` | Quit |

## Artworks

| Name | Artwork | Artist | Year |
|------|---------|--------|------|
| great-wave | [The Great Wave off Kanagawa](https://en.wikipedia.org/wiki/The_Great_Wave_off_Kanagawa) | Katsushika Hokusai | 1831 |
| mona-lisa | [Mona Lisa](https://en.wikipedia.org/wiki/Mona_Lisa) | Leonardo da Vinci | 1503 |
| starry-night | [The Starry Night](https://en.wikipedia.org/wiki/The_Starry_Night) | Vincent van Gogh | 1889 |
| the-scream | [The Scream](https://en.wikipedia.org/wiki/The_Scream) | Edvard Munch | 1893 |
| girl-pearl | [Girl with a Pearl Earring](https://en.wikipedia.org/wiki/Girl_with_a_Pearl_Earring) | Johannes Vermeer | 1665 |
| creation-adam | [The Creation of Adam](https://en.wikipedia.org/wiki/The_Creation_of_Adam) | Michelangelo | 1512 |
| mondrian | [Composition with Red, Blue, and Yellow](https://en.wikipedia.org/wiki/Composition_with_Red_Blue_and_Yellow) | Piet Mondrian | 1930 |
| american-gothic | [American Gothic](https://en.wikipedia.org/wiki/American_Gothic) | Grant Wood | 1930 |
| birth-venus | [The Birth of Venus](https://en.wikipedia.org/wiki/The_Birth_of_Venus) | Sandro Botticelli | 1485 |
| whistlers-mother | [Whistler's Mother](https://en.wikipedia.org/wiki/Whistler%27s_Mother) | James McNeill Whistler | 1871 |
| third-may | [The Third of May 1808](https://en.wikipedia.org/wiki/The_Third_of_May_1808) | Francisco Goya | 1814 |
| saturn | [Saturn Devouring His Son](https://en.wikipedia.org/wiki/Saturn_Devouring_His_Son) | Francisco Goya | 1823 |
| the-kiss | [The Kiss](https://en.wikipedia.org/wiki/The_Kiss_(Klimt)) | Gustav Klimt | 1908 |
| last-supper | [The Last Supper](https://en.wikipedia.org/wiki/The_Last_Supper_(Leonardo)) | Leonardo da Vinci | 1498 |
| night-watch | [The Night Watch](https://en.wikipedia.org/wiki/The_Night_Watch) | Rembrandt | 1642 |
| grande-jatte | [A Sunday on La Grande Jatte](https://en.wikipedia.org/wiki/A_Sunday_Afternoon_on_the_Island_of_La_Grande_Jatte) | Georges Seurat | 1886 |
| wanderer | [Wanderer above the Sea of Fog](https://en.wikipedia.org/wiki/Wanderer_above_the_Sea_of_Fog) | Caspar David Friedrich | 1818 |
| young-hare | [Young Hare](https://en.wikipedia.org/wiki/Young_Hare) | Albrecht Dürer | 1502 |
| sleeping-gypsy | [The Sleeping Gypsy](https://en.wikipedia.org/wiki/The_Sleeping_Gypsy) | Henri Rousseau | 1897 |
| tower-babel | [The Tower of Babel](https://en.wikipedia.org/wiki/The_Tower_of_Babel_(Bruegel)) | Pieter Bruegel the Elder | 1563 |
| cafe-terrace | [Café Terrace at Night](https://en.wikipedia.org/wiki/Caf%C3%A9_Terrace_at_Night) | Vincent van Gogh | 1888 |
| liberty | [Liberty Leading the People](https://en.wikipedia.org/wiki/Liberty_Leading_the_People) | Eugène Delacroix | 1830 |

All artworks are in the [public domain](https://en.wikipedia.org/wiki/Public_domain). ASCII art is generated from photographs of these paintings, originally with [jp2a](https://github.com/cslarsen/jp2a) and now with the converter in [`tools/art`](tools/art).

## Custom artworks

Add your own art without touching the repository. Create a text file with a short header followed by the art:

```text
---
name: my-artwork
title: My Artwork
artist: Some Artist
year: 1900
url: https://example.org/my-artwork
---
<ASCII art here>
```

Then import it; it joins the rotation and works with `gh art show my-artwork`:

```bash
gh art import my-artwork.txt
```

Imported files live in `~/.config/gh-art/artworks/`. Only `name` is required; it may contain letters, digits, `-` and `_`, and cannot reuse a built-in name. To turn an image into an artwork file, see [CONTRIBUTING.md](CONTRIBUTING.md#converting-an-image).

## Contributing

Contributions are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines on how to get started.

This project follows the [Contributor Covenant Code of Conduct](CODE_OF_CONDUCT.md).

## License

[MIT](LICENSE)

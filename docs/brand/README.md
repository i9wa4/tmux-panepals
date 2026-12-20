# The PanePals terminal

![PanePals](panepals-logo.svg)

## 1. Why an envelope?

The name *PanePals* plays on *pen pals*. Two agents work in separate tmux
panes. One can leave a message while the other is busy and read the reply
later. The lower-right pane doubles as an envelope, with a single white
fold across it.

The frame and three dots form a terminal window. The white dividers split
it into three panes. Read `>_` and `_<` as a prompt and its reflection,
then look at the curved underscores. The two prompts are smiling at each
other.

The design pairs the terminal and faces from sketch 01B with the envelope
from 01D. Green recalls tmux and navy evokes a dark terminal. The rounded
lettering follows IssuePals. Every letter is an SVG path, so the logo
needs no installed font.

## 2. Colors

| Element                  | Light     | Dark      |
| ------------------------ | --------- | --------- |
| Window frame             | `#0B162F` | `#0B162F` |
| Window dots              | `#00E51B` | `#00E51B` |
| Left pane and envelope   | `#00A10A` | `#00A10A` |
| Upper-right pane         | `#12213E` | `#12213E` |
| Faces, dividers and fold | `#FFFFFF` | `#FFFFFF` |
| Pane lettering           | `#15233D` | `#F0F6FC` |
| Pals lettering           | `#008E13` | `#57DF76` |

Only the SVG lettering changes with the color scheme. Use the SVG for
pages that support dark mode. The PNG uses the light theme colors.

## 3. Source files and exports

| Use            | Editable SVG                               | Transparent PNG                 |
| -------------- | ------------------------------------------ | ------------------------------- |
| Icon           | [Terminal](panepals-icon.svg)              | [512 × 512](panepals-icon.png)  |
| Project header | [Terminal and wordmark](panepals-logo.svg) | [2005 × 512](panepals-logo.png) |

Keep the `terminal` group identical in both SVGs. Regenerate the PNGs
from the repository root with Inkscape.

```sh
for file in docs/brand/*-icon.svg docs/brand/*-logo.svg; do
  inkscape "$file" -h 512 -o "${file%.svg}.png"
done
```

Before committing, check the icon at 16, 24 and 32 pixels and preview
the SVG logo on light and dark backgrounds.

## 4. GitHub social preview

![Two smiling tmux panes exchanging a letter](social-preview.png)

The envelope crosses the divider between two tmux panes. The dotted
line shows the path of a message between agents.

The [source SVG](social-preview.svg) links to the logo in this directory.
With Inter installed, run this from the repository root after editing
the card or logo.

```sh
inkscape docs/brand/social-preview.svg -o docs/brand/social-preview.png
```

Upload the [1280 × 640 PNG](social-preview.png) under **Settings → General
→ Social preview**. Repeat after each change to the card.

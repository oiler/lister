# /// script
# requires-python = ">=3.12"
# dependencies = ["fonttools==4.60.1", "pillow==11.3.0"]
# ///
"""Draws lister's <li> mark and <li>ster wordmark (D149) from JetBrains Mono ExtraBold, as SVG paths, so the app loads no font. JetBrains Mono is under the SIL Open Font License 1.1, which allows this.

Usage: uv run scripts/mark.py path/to/JetBrainsMono-ExtraBold.ttf internal/web/static

Writes mark.svg, wordmark.svg, icon.svg, favicon.svg, and the PNG icons into the output folder.
"""

import sys
from pathlib import Path

from fontTools.pens.basePen import BasePen
from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from PIL import Image, ImageDraw

NAVY = "#041e42"
MARIGOLD = "#ffbf2e"
WHITE = "#ffffff"
TRACKING = -0.03  # em, as on the brand page
MARK = "<li>"
# Which of the mark's letters are marigold: the brackets.
BRACKETS = (0, 3)


def run(font, text, size):
    """Each glyph's name and x offset, and the scale, for text set at size units."""
    gs = font.getGlyphSet()
    cmap = font.getBestCmap()
    em = font["head"].unitsPerEm
    x = 0.0
    out = []
    for c in text:
        name = cmap[ord(c)]
        out.append((name, x))
        x += (gs[name].width / em + TRACKING) * size
    return out, size / em


def draw(font, text, size, pen_for, dx=0.0, dy=0.0, k=1.0):
    """Draws each glyph into the pen pen_for(index) returns, y flipped, offset by dx, dy, then scaled by k."""
    gs = font.getGlyphSet()
    placed, scale = run(font, text, size)
    for idx, (name, x) in enumerate(placed):
        gs[name].draw(TransformPen(pen_for(idx), (scale * k, 0, 0, -scale * k, (x + dx) * k, dy * k)))


def bounds(font, text, size):
    gs = font.getGlyphSet()
    pen = BoundsPen(gs)
    draw(font, text, size, lambda _: pen)
    return pen.bounds


def fit(font, text, width):
    """The size, and the offset that centers text in a 100-unit square, for text width units wide."""
    x0, _, x1, _ = bounds(font, text, 100.0)
    size = 100.0 * width / (x1 - x0)
    x0, y0, x1, y1 = bounds(font, text, size)
    return size, 50 - (x0 + x1) / 2, 50 - (y0 + y1) / 2


def svg_paths(font, text, size, dx, dy):
    gs = font.getGlyphSet()
    pens = {}

    def pen_for(i):
        pens[i] = SVGPathPen(gs, ntos=lambda v: f"{v:.2f}".rstrip("0").rstrip("."))
        return pens[i]

    draw(font, text, size, pen_for, dx, dy)
    return [pens[i].getCommands() for i in range(len(text))]


def tile_svg(font, width, radius, comment):
    """The mark: <li> on a navy tile, 100 units square, with the letters width units wide."""
    size, dx, dy = fit(font, MARK, width)
    ps = svg_paths(font, MARK, size, dx, dy)
    brackets = "".join(p for i, p in enumerate(ps) if i in BRACKETS)
    letters = "".join(p for i, p in enumerate(ps) if i not in BRACKETS)
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><!-- {comment} -->'
        f'<rect width="100" height="100" rx="{radius}" fill="{NAVY}"/>'
        f'<path fill="{MARIGOLD}" d="{brackets}"/><path fill="{WHITE}" d="{letters}"/></svg>\n'
    )


def wordmark_svg(font, comment):
    """<li>ster in navy with marigold brackets, cropped to the letters, 100 units tall."""
    text = "<li>ster"
    _, y0, _, y1 = bounds(font, text, 100.0)
    size = 100.0 * 100 / (y1 - y0)
    x0, y0, x1, _ = bounds(font, text, size)
    ps = svg_paths(font, text, size, -x0, -y0)
    brackets = "".join(p for i, p in enumerate(ps) if i in BRACKETS)
    letters = "".join(p for i, p in enumerate(ps) if i not in BRACKETS)
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {x1 - x0:.1f} 100"><!-- {comment} -->'
        f'<path fill="{MARIGOLD}" d="{brackets}"/><path fill="{NAVY}" d="{letters}"/></svg>\n'
    )


class Rings(BasePen):
    """Collects a glyph's contours as polygons, flattening curves."""

    def __init__(self, gs):
        super().__init__(gs)
        self.rings, self.cur = [], []

    def _moveTo(self, p):
        self.cur = [p]

    def _lineTo(self, p):
        self.cur.append(p)

    def _curveToOne(self, p1, p2, p3):
        p0 = self.cur[-1]
        for j in range(1, 13):
            t = j / 12
            u = 1 - t
            self.cur.append(tuple(u**3 * a + 3 * u * u * t * b + 3 * u * t * t * c + t**3 * d for a, b, c, d in zip(p0, p1, p2, p3)))

    def _qCurveToOne(self, p1, p2):
        p0 = self.cur[-1]
        for j in range(1, 9):
            t = j / 8
            u = 1 - t
            self.cur.append(tuple(u * u * a + 2 * u * t * b + t * t * c for a, b, c in zip(p0, p1, p2)))

    def _closePath(self):
        self.rings.append(self.cur)
        self.cur = []


def area(ring):
    """Signed area: its sign tells a contour's direction."""
    return sum(x0 * y1 - x1 * y0 for (x0, y0), (x1, y1) in zip(ring, ring[1:] + ring[:1])) / 2


def png(font, px, width, radius, path):
    """Rasterizes the tile at 4x, then scales down."""
    k = 4
    s = px * k
    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    ImageDraw.Draw(img).rounded_rectangle([0, 0, s - 1, s - 1], radius=radius / 100 * s, fill=NAVY)
    size, dx, dy = fit(font, MARK, width)
    gs = font.getGlyphSet()
    pens = {}

    def pen_for(i):
        pens[i] = Rings(gs)
        return pens[i]

    draw(font, MARK, size, pen_for, dx, dy, s / 100)
    for i, pen in pens.items():
        # Contours that run like the glyph's largest one are ink and the others are holes, which matches the nonzero fill the SVGs use when contours don't cross.
        outer = max(pen.rings, key=lambda r: abs(area(r)))
        ink = [r for r in pen.rings if (area(r) > 0) == (area(outer) > 0)]
        holes = [r for r in pen.rings if r not in ink]
        mask = Image.new("L", (s, s), 0)
        md = ImageDraw.Draw(mask)
        for r in ink:
            md.polygon(r, fill=255)
        for r in holes:
            md.polygon(r, fill=0)
        img.paste(MARIGOLD if i in BRACKETS else WHITE, mask=mask)
    img.resize((px, px), Image.LANCZOS).save(path)


def ink(font, char, size):
    """A glyph's ink box at size, y down, relative to its origin on the baseline."""
    gs = font.getGlyphSet()
    name = font.getBestCmap()[ord(char)]
    pen = BoundsPen(gs)
    sc = size / font["head"].unitsPerEm
    gs[name].draw(TransformPen(pen, (sc, 0, 0, -sc, 0, 0)))
    return pen.bounds


def tall(font, char, h):
    """The size at which a glyph's ink is h units tall."""
    _, y0, _, y1 = ink(font, char, 1000)
    return h * 1000 / (y1 - y0)


def edges(font, scale=1.0):
    """The app icon's layout (option B, 2026-12-23): li large in the middle, the brackets near the tile's edges with the same space on both sides of the letters, so the tile reads as the tag. Returns (char, size, x, y, color) with x, y the glyph's origin on its baseline, in a 100-unit square, scaled by scale about the center."""
    # Base sizes, then everything scales so brackets, gaps, and letters span 6 to 94 units.
    ls, bs, gap, space = tall(font, "l", 44), tall(font, "<", 24), 2.0, 4.0

    def width(c, sz):
        x0, _, x1, _ = ink(font, c, sz)
        return x1 - x0

    total = width("<", bs) + space + width("l", ls) + gap + width("i", ls) + space + width(">", bs)
    f = 88 / total
    ls, bs, gap, space = ls * f, bs * f, gap * f, space * f
    # The letters share one baseline, centered vertically; the brackets sit a little below the center, level with the letters' x-height.
    top = min(ink(font, c, ls)[1] for c in "li")
    bottom = max(ink(font, c, ls)[3] for c in "li")
    base = 50 - (top + bottom) / 2
    mid = 53
    out = []
    x = 6.0
    for c, sz, col, after in (("<", bs, MARIGOLD, space), ("l", ls, WHITE, gap), ("i", ls, WHITE, space), (">", bs, MARIGOLD, 0)):
        x0, y0, x1, y1 = ink(font, c, sz)
        y = base if col == WHITE else mid - (y0 + y1) / 2
        out.append((c, sz, x - x0, y, col))
        x += (x1 - x0) + after
    return [(c, sz * scale, 50 + (x - 50) * scale, 50 + (y - 50) * scale, col) for c, sz, x, y, col in out]


def dotted(font, scale=1.0):
    """The app icon's layout (option D, 2026-12-23): l and a dotless i, large, with a small marigold <> as the i's dot. Two characters wide. Returns placements as edges() does."""
    ls, ds = tall(font, "l", 52), tall(font, "<", 15)
    gap_x, dot_gap, pair_gap = ls * 0.03, ls * 0.06, 0.8

    def box(c, sz):
        return ink(font, c, sz)

    lx0, ly0, lx1, ly1 = box("l", ls)
    ix0, iy0, ix1, iy1 = box("ı", ls)
    bx0, by0, bx1, by1 = box("<", ds)
    gx0, gy0, gx1, gy1 = box(">", ds)
    pair_w = (bx1 - bx0) + pair_gap + (gx1 - gx0)
    col_w = max(ix1 - ix0, pair_w)
    total_w = (lx1 - lx0) + gap_x + col_w
    # Heights from the baseline up: the l's top, and the i's top plus the gap and the dot.
    dot_h = by1 - by0
    top = min(ly0, iy0 - dot_gap - dot_h)
    bottom = max(ly1, iy1)
    base = 50 - (top + bottom) / 2
    x = 50 - total_w / 2
    out = [("l", ls, x - lx0, base, WHITE)]
    icol = x + (lx1 - lx0) + gap_x
    ileft = icol + (col_w - (ix1 - ix0)) / 2
    out.append(("ı", ls, ileft - ix0, base, WHITE))
    icenter = ileft + (ix1 - ix0) / 2
    dot_bottom = base + iy0 - dot_gap
    px = icenter - pair_w / 2
    out.append(("<", ds, px - bx0, dot_bottom - by1, MARIGOLD))
    out.append((">", ds, px + (bx1 - bx0) + pair_gap - gx0, dot_bottom - gy1, MARIGOLD))
    return [(c, sz * scale, 50 + (x - 50) * scale, 50 + (y - 50) * scale, col) for c, sz, x, y, col in out]


# The home screen and installed-app icons' layout, on trial: edges (option B) or dotted (option D).
ICON_LAYOUT = dotted


def placed_svg(font, placed, radius, comment):
    gs = font.getGlyphSet()
    cmap = font.getBestCmap()
    em = font["head"].unitsPerEm
    paths = {MARIGOLD: "", WHITE: ""}
    for c, sz, x, y, col in placed:
        pen = SVGPathPen(gs, ntos=lambda v: f"{v:.2f}".rstrip("0").rstrip("."))
        sc = sz / em
        gs[cmap[ord(c)]].draw(TransformPen(pen, (sc, 0, 0, -sc, x, y)))
        paths[col] += pen.getCommands()
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><!-- {comment} -->'
        f'<rect width="100" height="100" rx="{radius}" fill="{NAVY}"/>'
        f'<path fill="{MARIGOLD}" d="{paths[MARIGOLD]}"/><path fill="{WHITE}" d="{paths[WHITE]}"/></svg>\n'
    )


def placed_png(font, placed, px, radius, path):
    """Rasterizes a layout at 4x, then scales down, filling holes by contour direction as png() does."""
    k = 4
    s = px * k
    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    ImageDraw.Draw(img).rounded_rectangle([0, 0, s - 1, s - 1], radius=radius / 100 * s, fill=NAVY)
    gs = font.getGlyphSet()
    cmap = font.getBestCmap()
    em = font["head"].unitsPerEm
    f = s / 100
    for c, sz, x, y, col in placed:
        pen = Rings(gs)
        sc = sz / em
        gs[cmap[ord(c)]].draw(TransformPen(pen, (sc * f, 0, 0, -sc * f, x * f, y * f)))
        outer = max(pen.rings, key=lambda r: abs(area(r)))
        inks = [r for r in pen.rings if (area(r) > 0) == (area(outer) > 0)]
        mask = Image.new("L", (s, s), 0)
        md = ImageDraw.Draw(mask)
        for r in inks:
            md.polygon(r, fill=255)
        for r in pen.rings:
            if r not in inks:
                md.polygon(r, fill=0)
        img.paste(col, mask=mask)
    img.resize((px, px), Image.LANCZOS).save(path)


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, out = Path(sys.argv[1]), Path(sys.argv[2])
    out.mkdir(parents=True, exist_ok=True)
    font = TTFont(src)
    version = (font["name"].getDebugName(5) or "version unknown").split(";")[0]
    comment = f"JetBrains Mono ExtraBold, {version}, SIL Open Font License 1.1, outlined by scripts/mark.py"
    (out / "mark.svg").write_text(tile_svg(font, 76, 24, comment))
    # The app icon that the manifest lists, in ICON_LAYOUT, on trial from 2026-12-23. The header mark and favicon keep the inline <li>.
    (out / "icon.svg").write_text(placed_svg(font, ICON_LAYOUT(font), 24, comment))
    # The favicon crops tighter, with a smaller corner, so the letters read in a browser tab: 32 device pixels on most screens, 16 on the rest (D152).
    (out / "favicon.svg").write_text(tile_svg(font, 98, 16, comment))
    (out / "wordmark.svg").write_text(wordmark_svg(font, comment))
    # iOS rounds the home screen icon itself, and shows transparent corners as black, so its icon is square.
    placed_png(font, ICON_LAYOUT(font), 180, 0, out / "icon-180.png")
    for px in (192, 512):
        placed_png(font, ICON_LAYOUT(font), px, 24, out / f"icon-{px}.png")
    # Maskable: full-bleed navy, with everything inside the safe circle, so Android's mask doesn't cut the brackets.
    placed_png(font, ICON_LAYOUT(font, 0.72), 512, 0, out / "icon-maskable-512.png")
    print(version)


if __name__ == "__main__":
    main()

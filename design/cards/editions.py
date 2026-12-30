"""Three design options for every card edition, on the shared crest. See cardkit.py for how to run it.

Option A is always the swept sunburst. Each palette gives the crest's parts their materials:
field (big smooth areas), rib, groove, ground (behind everything), rim, step (around the panel), plate, accent.
"""
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cardkit import *  # noqa: E402, F403
from cardkit import run  # noqa: E402
from crest import *  # noqa: E402, F403

RATING = box(84, 225, 336, 455)


# --- materials -------------------------------------------------------------------------------

def metal(colour, rough=.24, relief='brushed', **options):
    return colour, rough, relief, {'angle': 0, **options} if relief == 'brushed' else options, 1.0


def shiny(colour, rough=.10):
    return colour, rough, None, {}, 1.0


def enamel(colour, rough=.16):
    return colour, rough, None, {}, 0.0


def marble(colour, vein):
    return colour, .16, 'marble', {'vein': vein}, 0.0


def grooves(colour):
    return colour, .18, 'fluted', {}, 1.0


def hammer(colour):
    return colour, .22, 'hammered', {}, 1.0


WARM, COOL = {'shadow': (.24, .10, .03), 'warmth': 1.0}, {'shadow': (.11, .13, .17), 'warmth': .12}
GOLD_RIB, CHROME, COPPER, BLACK = shiny((1.0, .74, .30)), shiny((.90, .92, .95), .08), shiny((1.0, .52, .28)), enamel((.012, .010, .010), .14)


def tier(field, rib, deep, plate, look):
    return {'field': metal(field), 'rib': shiny(rib), 'groove': grooves(deep), 'ground': hammer(deep), 'rim': shiny(deep, .18),
            'step': shiny(deep, .18), 'plate': metal(plate), 'accent': shiny(field, .14), 'look': look}


BRONZE = tier((.86, .47, .25), (1.0, .64, .42), (.55, .24, .10), (.95, .58, .35), {'shadow': (.20, .07, .025), 'warmth': .9})
SILVER = tier((.76, .79, .83), (.95, .96, .98), (.40, .44, .50), (.86, .88, .91), COOL)
GOLD = tier((1.0, .715, .235), (1.0, .77, .33), (.86, .50, .12), (1.0, .715, .235), WARM)


def special(field, deep, rib, look, groove=None, ground=None, accent=None, plate=None):
    """Dark coloured metal with bright ribs, for the editions whose text is light."""
    return {'field': metal(field), 'rib': rib, 'groove': grooves(groove or rib[0]), 'ground': ground or hammer(deep), 'rim': enamel(deep),
            'step': enamel(deep), 'plate': metal(plate or field), 'accent': accent or shiny(field, .12), 'look': look}


BARGAIN = special((.012, .22, .115), (.004, .075, .042), CHROME, COOL, groove=(.05, .48, .27), accent=shiny((.10, .62, .36)))
WONDERKID = special((.115, .035, .29), (.035, .008, .10), shiny((.86, .66, 1.0), .08), COOL, groove=(.46, .20, .85), accent=shiny((.55, .25, .95)))
TOTW = special((.040, .036, .032), (.010, .009, .008), GOLD_RIB, WARM, ground=BLACK, accent=shiny((.13, .115, .10), .16))
MOTM = special((.30, .018, .035), (.085, .004, .010), COPPER, WARM, groove=(.80, .16, .10), accent=shiny((.72, .05, .06)))
HERO = special((.022, .075, .19), (.006, .020, .060), shiny((1.0, .42, .12), .12), {'shadow': (.10, .10, .16), 'warmth': .5}, groove=(.92, .84, .70), accent=enamel((.90, .82, .68)))
TOTS = special((.014, .060, .36), (.004, .016, .115), GOLD_RIB, {'shadow': (.10, .09, .13), 'warmth': .8}, accent=shiny((.05, .20, .85)))
# White gold on midnight blue; yellow gold is kept for the details.
PLATINUM, ICE = shiny((.93, .95, 1.0), .07), (.16, .42, .95)
TOTY = {**special((.010, .026, .110), (.003, .008, .040), PLATINUM, {'shadow': (.07, .09, .17), 'warmth': .10}, groove=ICE, accent=shiny((.035, .115, .42))),
        'leaf': shiny((.50, .60, .80), .12), 'gilt': shiny((1.0, .70, .24), .11)}
ICON = {'field': marble((.90, .86, .77), (.50, .38, .22)), 'rib': GOLD_RIB, 'groove': grooves((1.0, .72, .28)), 'ground': hammer((.90, .58, .18)),
        'rim': marble((.88, .83, .73), (.5, .38, .22)), 'step': shiny((.80, .48, .14), .18), 'plate': marble((.93, .90, .83), (.66, .55, .40)),
        'accent': shiny((1.0, .86, .58)), 'look': WARM}


# --- motifs: each takes (inside, rng) and returns pieces ---------------------------------------

def swept(inside, rng, **changes):
    return burst(inside, **{**SWEPT, **changes})


def swept_light(inside, rng):
    """The non-rare version: ribs only, no grooves."""
    ribs = [b for b in INLAYS if b[2] == P][::2]
    facets = [(-60, -14.4, S, (-.14, .05)), (-14.4, 5, S, (.12, .1)), (5, 20, S, (-.1, .08)), (20, 60, S, (.16, .04))]
    return burst(inside, [LEFT[0], LEFT[2], LEFT[4]], [RIGHT[0], RIGHT[2], RIGHT[4]], facets, ribs, (9, 13, 13))


def fan(inside, rng):
    """Broad, straight, symmetrical panels, like a rising sun."""
    edges = [-98, -80, -62, -45, -15, 15, 45, 62, 80, 98]
    leans = [(.14, .02), (-.12, .08), (.16, .02), (-.14, .05), (.04, .14), (.18, .05), (-.12, .02), (.12, .08), (-.14, .02)]
    return burst(inside, [], [], [(a, b, S, t) for a, b, t in zip(edges, edges[1:], leans)], [(e - .5, e + .5, P, (0, .1)) for e in edges[1:-1]], (0, 0, 0))


def chevron(inside, rng):
    """Broad V-shaped steps."""
    pieces, inside = [], inside.intersection(box(0, 0, W, 1190))
    for n in range(-1, 9):
        y = 110 + n * 124
        for side in (-1, 1):
            def band(top, bottom, finish, low, thick, bevel, lean):
                shape = Polygon([(512, y + 210 + top), (512 + side * 540, y - 70 + top), (512 + side * 540, y - 70 + bottom), (512, y + 210 + bottom)])
                pieces.append(piece(shape.buffer(-.7).intersection(inside), finish, low, thick, bevel, lean))
            band(0, 112, S, 4, 5, 2, (side * .12, .10 if n % 2 else -.04))
            band(113, 123, P, 6, 9, 3, (side * .1, .1))
    return pieces


def facets(inside, rng):
    points = [(x + rng.uniform(-46, 46), y + rng.uniform(-46, 46)) for x in range(-40, 1100, 136) for y in range(0, 1130, 136)]
    pieces = []
    for triangle in triangulate(MultiPoint(points)):
        near = triangle.intersects(RATING)
        lean = [rng.uniform(-.42, .42) * (.3 if near else 1) for _ in 'xy']
        finish = 'field' if near else rng.choices(['field', 'accent', 'groove-flat', 'rib'], [5, 4, 2, .7])[0]
        pieces.append(piece(triangle.buffer(-.8).intersection(inside), finish, 6, 9 + rng.random() * 5, 2.2, lean))
    return pieces


def contour(inside, rng):
    blobs = []
    for x, y, r in [(850, 250, 60), (930, 620, 50), (640, 90, 30), (90, 760, 70), (330, 900, 20), (760, 930, 40)]:
        a, b = rng.uniform(0, 6), rng.uniform(0, 6)
        blobs.append(Polygon([polar((x, y), t, r * (1 + .28 * math.sin(math.radians(2 * t) + a) + .16 * math.sin(math.radians(3 * t) + b))) for t in range(0, 360, 5)]))
    pieces = [piece(inset(inside, 1), 'field', 2, 6, 1)]
    for n, reach in enumerate([232, 205, 178, 152, 128, 106, 85, 65, 46, 28, 10]):
        merged = unary_union([b.buffer(reach) for b in blobs]).buffer(26).buffer(-52).buffer(26)
        pieces.append(piece(merged.intersection(inside), ['accent', 'rib', 'field', 'groove-flat'][n % 4], 5 + n * 4, 8, 2.6, (.03 * (n % 3 - 1), .04 * (n % 2))))
    return pieces


def vortex(inside, rng):
    tab = inset(inside, 30).intersection(box(80, 200, 334, 456)).buffer(-14).buffer(14)
    hub, count, pieces, inside = (590, 540), 20, [], inside.intersection(box(0, 0, W, 1190))

    def edge(angle):
        return [polar(hub, angle + 78 * (r / 900) ** .8, r) for r in range(60, 1160, 14)]
    step = 360 / count
    for n in range(count):
        a = n * step
        for start, end, finish, low, tilt in [(0, .66, 'accent' if n % 2 else 'field', 8, .14), (.70, .78, 'rib', 14, -.1), (.82, .97, 'groove-flat', 5, .05)]:
            shape, lean = Polygon(edge(a + start * step) + edge(a + end * step)[::-1]).buffer(0), math.radians(a)
            shape = shape.difference(tab)
            pieces.append(piece(shape.intersection(inside), finish, low, 13, 3, (tilt * math.cos(lean), tilt * math.sin(lean))))
    return pieces + [piece(tab, 'plate', 20, 10, 1), piece(ring(tab, -8, 2, 'round'), 'rib', 20, 16, 4)]


def shards(inside, rng):
    def slash(top, bottom, a, b):
        return Polygon([(top, 20), (top + a, 20), (bottom + b, 1040), (bottom, 1040)])
    rows = [(-260, -900, 850, 750, 'field', 8, (.08, .05)), (610, -110, 26, 40, 'rib', 26, (-.2, .1)), (656, -30, 60, 10, 'accent', 14, (.2, .1)),
            (690, 60, 14, 120, 'groove-flat', 20, (.12, -.1)), (742, 230, 90, 26, 'field', 16, (-.1, .12)), (860, 300, 12, 14, 'rib', 30, (0, .1)),
            (930, 380, 120, 60, 'accent', 12, (.16, .16)), (1090, 500, 20, 90, 'rib', 22, (-.18, 0)), (1160, 650, 110, 20, 'field', 14, (.1, -.12)),
            (1330, 740, 30, 60, 'groove-flat', 26, (-.1, .2)), (1420, 860, 160, 70, 'rib', 12, (.05, .1))]
    pieces = [piece(slash(t, b, w, v).intersection(inside), f, 6, h, 4, lean) for t, b, w, v, f, h, lean in rows]
    for x, y, size, turn in [(640, 330, 70, 10), (770, 520, 46, 50), (880, 300, 58, 80), (420, 700, 50, 30), (250, 800, 64, 65), (880, 790, 74, 20), (700, 760, 34, 0)]:
        chip = rotate(Polygon([(x - size, y), (x - size * .1, y - size * .35), (x + size, y - size * .05), (x + size * .1, y + size * .3)]), -turn)
        pieces.append(piece(chip.intersection(inside), 'rib', 30, 14, 4, (rng.uniform(-.3, .3), rng.uniform(-.3, .3))))
    return pieces


def honeycomb(inside, rng):
    size, pieces = 50, []
    for col in range(-1, 15):
        for row in range(-1, 14):
            x, y = col * size * 1.5, (row + (col % 2) / 2) * size * math.sqrt(3) + 40
            tile = Polygon([polar((x, y), a + 30, size) for a in range(0, 360, 60)]).buffer(-2.6).intersection(inside)
            far = min(1, math.hypot(x - 400, y - 520) / 560)
            finish = rng.choices(['field', 'accent', 'rib', 'groove-flat'], [6, 4, 2.4 * far ** 1.5, 2 * far])[0]
            pieces.append(piece(tile, finish, 4, 10 + rng.random() * 30 * far, 5, (rng.uniform(-.16, .16), rng.uniform(-.16, .16))))
    tab = Polygon([(128, 238), (292, 238), (338, 342), (292, 446), (128, 446), (82, 342)]).intersection(inset(inside, 26))
    return pieces + [piece(inset(tab, 4), 'plate', 30, 14, 1), piece(ring(tab, 0, 10), 'rib', 30, 22, 4)]


def leaf_branch(centre, radius, side, inside, first, last):
    stem = LineString([polar(centre, side * a, radius) for a in range(first - 2, last + 4, 2)])
    pieces = [piece(stem.buffer(5), 'rib', 10, 14, 4)]
    for n, a in enumerate(range(first, last, 9)):
        size = 60 + n * 4.5
        for lean, reach in ((34, 1), (-34, .92)):
            half = [(size * 2 * t * reach, size * .40 * math.sin(math.pi * t ** .8) * reach) for t in (k / 24 for k in range(25))]
            heading = side * a - 90 - side * 90 - side * lean
            for edge, tone in ((1, 'rib'), (-1, 'leaf')):
                leaf = Polygon([(x, edge * (y + .1)) for x, y in half] + [(0, 0)]).buffer(0)
                leaf, turn = translate(rotate(leaf, heading, origin=(0, 0)), *polar(centre, side * a, radius)), math.radians(heading + 90 * edge)
                pieces.append(piece(leaf.intersection(inside), tone, 14 + n % 2 * 4, 15, 4, (.26 * math.cos(turn), -.26 * math.sin(turn))))
    return pieces


def laurel(inside, rng):
    room = inset(inside, 18, 'round')
    return [piece(inset(inside, 1), 'rosette', 2, 8, 1)] + leaf_branch((512, 560), 376, -1, room, 86, 160) + leaf_branch((512, 560), 376, 1, room, 86, 160)


def floodlight(inside, rng):
    """Beams from two floodlights crossing behind the player, kept clear of the rating."""
    pieces = [piece(inset(inside, 1), 'field', 2, 6, 1)]
    sets = [(1, 8, (-48, 1010), [(28, 1.3, 'rib'), (30, 6, 'accent'), (37, 1, 'rib'), (43, 6, 'groove'), (50, 1.3, 'rib'), (56, 7, 'accent'), (64, 1, 'rib')]),
            (-1, 20, (1072, 1010), [(62, 1.2, 'rib'), (64, 5, 'groove'), (70, 1, 'rib'), (74, 5, 'accent'), (80, 1.2, 'rib')])]
    for side, low, lamp, beams in sets:
        for n, (a, width, finish) in enumerate(beams):
            beam = Polygon([lamp, polar(lamp, side * a, 1500), polar(lamp, side * (a + width), 1500)])
            pieces.append(piece(beam.intersection(inside), finish, low + n * .2, 11, 2.6, (side * .12 * (-1) ** n, .1), lamp))
    return pieces


def impact(inside, rng):
    """Comic-book burst behind the head, with halftone dots."""
    centre, pieces = (612, 560), [piece(inset(inside, 1), 'field', 2, 6, 1)]
    for a in range(0, 360, 15):
        ray = Polygon([polar(centre, a, 60), polar(centre, a - 2.6, 1300), polar(centre, a + 2.6, 1300)]).intersection(inside).difference(RATING.buffer(12))
        pieces.append(piece(ray, 'accent-dark', 6, 7, 2.5, (.1 * math.cos(math.radians(a)), .1)))
    for row in range(20):
        for col in range(26):
            x, y = 60 + col * 38 + row % 2 * 19, 300 + row * 33
            size = max(0, (x + y - 1130) / 60)
            if 3 < size:
                pieces.append(piece(Point(x, y).buffer(min(size, 13)).intersection(inside), 'groove-flat', 8, 10, 3))

    def star(outer, inner, turn, points=14):
        return Polygon([polar(centre, turn + k * 180 / points, (outer * (1 + .10 * math.sin(k * 2.4)) if k % 2 == 0 else inner)) for k in range(points * 2)])
    for outer, inner, finish, low in [(345, 232, 'rib', 14), (300, 200, 'accent', 24), (252, 164, 'rib', 34), (232, 150, 'field', 42)]:
        pieces.append(piece(star(outer, inner, 6).intersection(inside), finish, low, 14, 4, (.05, .08)))
    return pieces


def stars(inside, rng):
    """An arc of stars rising over the open sunburst."""
    pieces = [piece(inset(inside, 1), 'field', 2, 6, 1)] + burst(inside, LEFT, RIGHT[:5], [], [], (9, 13, 13))
    for n in range(8):
        t = n / 7 * .88
        x, y = 150 + 700 * t ** .9, 800 - 620 * t ** 1.7 - 60 * math.sin(math.pi * t)
        size, turn = 34 + 46 * t, -24 + 34 * t
        tips = [polar((x, y), turn + k * 36, size if k % 2 == 0 else size * .42) for k in range(10)]
        for k in range(10):  # every star is cut into ten leaning facets
            middle = math.radians(turn + k * 36 + 18)
            cut = Polygon([(x, y), tips[k], tips[(k + 1) % 10]])
            shade = .30 if k % 2 == 0 else -.30
            pieces.append(piece(cut.intersection(inside), 'rib' if k % 2 else 'leaf', 26, 16, 1.6, (shade * math.cos(middle), shade * math.sin(middle))))
    return pieces


def arches(inside, rng):
    """Nested arches framing the player, who stands right of centre on this edition."""
    x, spring = 610, 500

    def arch(r):
        return unary_union([Point(x, spring).buffer(r, quad_segs=48), box(x - r, spring, x + r, 1004)])
    pieces = [piece(inset(inside, 1), 'field', 2, 8, 1)]
    for a in range(-80, 100, 8):
        ray = Polygon([polar((x, spring), a - .7, 280), polar((x, spring), a - 1.5, 900), polar((x, spring), a + 1.5, 900), polar((x, spring), a + .7, 280)])
        pieces.append(piece(ray.intersection(inside).difference(RATING.buffer(10)), 'rib', 6, 10, 3, (.1, .1)))
    for outer, inner, finish, low, thick, bevel in [(272, 254, 'rib', 8, 26, 6), (254, 214, 'groove', 8, 14, 3), (214, 200, 'rib', 8, 22, 5), (200, 186, 'rim', 8, 12, 3), (186, 178, 'rib', 8, 16, 3)]:
        pieces.append(piece(arch(outer).difference(arch(inner)).intersection(inside), finish, low, thick, bevel, (0, .05), (x, H - 1536 + spring)))
    return pieces


def star(centre, outer, inner, points, turn, light, dark, low, thick, inside, lean=.22):
    """A star of long points, each folded along its middle into a light and a dark side."""
    pieces = []
    for k in range(points):
        a = turn + k * 360 / points
        for side, finish in ((-1, light), (1, dark)):
            half, facing = Polygon([centre, polar(centre, a, outer), polar(centre, a + side * 180 / points, inner)]), math.radians(a + side * 90)
            pieces.append(piece(half.intersection(inside), finish, low, thick, 1.4, (lean * math.sin(facing), lean * math.cos(facing))))
    return pieces


def rays(inside, centre, step):
    """Quiet rays behind the player, tone on tone; they stop short of the rating."""
    calm, pieces = Point(208, 340).buffer(172, quad_segs=48), []
    for a in range(0, 360, step):
        ray = Polygon([polar(centre, a - .5, 120), polar(centre, a - step * .22, 1300), polar(centre, a + step * .22, 1300), polar(centre, a + .5, 120)])
        parts = ray.intersection(inside).difference(calm)
        nearest = min(getattr(parts, 'geoms', [parts]), key=Point(centre).distance)  # nothing beyond the rating
        pieces.append(piece(nearest, 'accent', 5, 6, 2, (.06 * math.sin(math.radians(a)), .06)))
    return pieces


def twelve(inside, rng):
    """A year: twelve long rays, one per month, through a dial with twelve gold markers."""
    centre, radius = (512, 590), 392
    tab = inset(inside, 30).intersection(box(80, 200, 334, 456)).buffer(-14).buffer(14)  # calm behind the rating
    pieces = [piece(inset(inside, 1), 'field', 2, 6, 1)] + rays(inside, centre, 6)
    for outer, inner, finish, thick, bevel in [(radius + 26, radius + 18, 'rib', 14, 3), (radius + 18, radius - 18, 'groove', 8, 2), (radius - 18, radius - 26, 'rib', 14, 3)]:
        hoop = Point(centre).buffer(outer, quad_segs=64).difference(Point(centre).buffer(inner, quad_segs=64))
        pieces.append(piece(hoop.intersection(inside), finish, 8, thick, bevel, (0, .05), centre))
    pieces += star(centre, 830, 118, 12, 15, 'rib', 'leaf', 18, 16, inside)
    for k in range(12):
        spot = polar(centre, k * 30, radius)
        gem = Polygon([polar(spot, k * 30 + t, 30 if t % 180 == 0 else 19) for t in range(0, 360, 90)])
        pieces.append(piece(gem.intersection(inside), 'gilt', 24, 16, 5, (.08, .1)))
    return pieces + [piece(tab, 'plate', 34, 10, 1), piece(ring(tab, -8, 2, 'round'), 'rib', 34, 16, 4)]


def eleven(inside, rng):
    """One gold star for each player of the team, in an arch over laurel branches."""
    room = inset(inside, 22, 'round')
    pieces = [piece(inset(inside, 1), 'field', 2, 8, 1)] + rays(inside, (512, 640), 9)
    pieces += leaf_branch((512, 560), 376, -1, room, 86, 160) + leaf_branch((512, 560), 376, 1, room, 86, 160)
    for k in range(11):
        a = -50 + k * 10
        size = 50 - abs(a) * .40
        pieces += star(polar((512, 716), a, 536), size, size * .44, 5, a, 'gilt', 'gilt-dark', 20, 16, inside, .3)
    return pieces


# --- options ----------------------------------------------------------------------------------

ROLES = {S: 'field', P: 'rib', F: 'groove', 'ground': 'ground', 'rim': 'rim', 'step': 'step', 'plate': 'plate'}


def option(motif, palette, changes=None, beads=False, drop=0, lift=0, **settings):
    def design(rng):
        look = {**palette, **(changes or {})}
        LOOK.update(look.pop('look'))
        FINISHES.update(look)
        FINISHES['groove-flat'] = shiny(look['groove'][0], .14)
        FINISHES.setdefault('leaf', None)
        FINISHES['leaf'] = look.get('leaf') or shiny(tuple(c * .80 for c in look['rib'][0]), .14)
        FINISHES['gilt'] = look.get('gilt') or look['rib']
        FINISHES['gilt-dark'] = shiny(tuple(c * .62 for c in FINISHES['gilt'][0]), .14)
        FINISHES['rosette'] = look.get('rosette') or (look['field'][0], .20, 'guilloche', {'centre': (512, 600)}, look['field'][4])
        FINISHES['accent-dark'] = look.get('accent-dark') or shiny(tuple(c * 1.9 for c in look['field'][0]), .16)
        return shell(lambda inside: motif(inside, rng, **settings), ROLES, beads, drop, lift)
    return design


def liquid(colour):
    return colour, .10, 'liquid', {}, 1.0


OPTIONS = {}
for tone, palette in (('bronze', BRONZE), ('silver', SILVER), ('gold', GOLD)):
    plain = {'ground': metal(palette['groove'][0], .26), 'rim': metal(palette['field'][0], .22)}
    dark = {'bronze': enamel((.050, .016, .008)), 'silver': enamel((.018, .024, .036)), 'gold': BLACK}[tone]
    OPTIONS[f'{tone}-nonrare'] = [option(swept_light, palette, plain), option(fan, palette, plain), option(chevron, palette, plain)]
    OPTIONS[f'{tone}-rare'] = [option(swept, palette), option(swept, palette, {'ground': dark, 'rim': dark, 'step': dark}, beads=True),
                               option(swept, palette, {'field': liquid(palette['field'][0])})]
OPTIONS |= {
    'bargain': [option(swept, BARGAIN), option(facets, BARGAIN), option(contour, BARGAIN, lift=30)],
    'wonderkid': [option(swept, WONDERKID), option(facets, WONDERKID), option(vortex, WONDERKID)],
    'totw': [option(swept, TOTW), option(shards, TOTW, lift=14), option(honeycomb, TOTW, lift=14)],
    'motm': [option(swept, MOTM), option(floodlight, MOTM), option(swept, MOTM, {'field': liquid((.42, .022, .04))}, beads=True)],
    'hero': [option(swept, HERO), option(impact, HERO, lift=24), option(shards, HERO, lift=14)],
    'tots': [option(swept, TOTS), option(laurel, TOTS), option(stars, TOTS, lift=10)],
    'toty': [option(swept, TOTY, beads=True), option(twelve, TOTY, lift=14), option(eleven, TOTY, beads=True, lift=10)],
    'icon': [option(swept, ICON, drop=45, focus=(512, 1055)), option(laurel, ICON, {'rosette': ICON['field']}, drop=45), option(arches, ICON, drop=45)],
}
DESIGNS = {f'{edition}-{letter}': (design, 4, 31, 1.093, 1.0, (1, 1, 1), .458)
           for edition, designs in OPTIONS.items() for letter, design in zip('abc', designs)}

if __name__ == '__main__':
    run(DESIGNS)

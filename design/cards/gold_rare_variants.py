"""Ten unrelated Gold Rare designs. See cardkit.py for how to run it."""
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cardkit import *  # noqa: E402, F403
from cardkit import run  # noqa: E402


# --- designs ---------------------------------------------------------------------------------

def facet(rng):
    """Cut gemstone: a skin of triangular facets, each leaning its own way."""
    card = outline((512, 104), *line((410, 62), (140, 62), (26, 176), (26, 1190), (120, 1310), (512, 1474)))
    inside = inset(card, 26)
    points = [(x + rng.uniform(-48, 48), y + rng.uniform(-48, 48)) for x in range(-40, 1100, 142) for y in range(0, 1100, 142)]
    pieces = [piece(inset(card, 4), 'antique', 0, 6, 1)]
    for triangle in triangulate(MultiPoint(points)):
        c = triangle.centroid
        calm = .35 if c.x < 350 and 200 < c.y < 470 else 1
        lean = (rng.uniform(-.42, .42) * calm, rng.uniform(-.42, .42) * calm)
        finish = 'polished' if calm < 1 else rng.choice(['polished', 'polished', 'polished-pale', 'polished-deep'])
        pieces.append(piece(inset(triangle, .8).intersection(inside), finish, 6, 9 + rng.random() * 5, 2.2, lean))
    panel = outline((512, 960), *line((420, 936), (110, 936), (66, 980), (66, 1172), (142, 1272), (512, 1424)))
    pieces += plate(panel, step='polished-deep')
    return pieces + frame(card, (0, 15, 'polished', 40, 7), (15, 26, 'antique', 28, 3))


def contour(rng):
    """Topographic map: terraces of gold climbing to a few summits."""
    card = outline((512, 58), ((300, 58), (180, 66), (92, 104)), ((46, 126), (26, 168), (26, 236)), ((26, 1180),),
                   ((26, 1340), (350, 1370), (512, 1474)))
    inside = inset(card, 22, 'round')
    summits = [(850, 250, 60), (930, 620, 50), (640, 90, 30), (90, 760, 70), (330, 900, 20), (760, 930, 40), (60, 90, 10)]
    blobs = []
    for x, y, r in summits:
        a, b = rng.uniform(0, 6), rng.uniform(0, 6)
        blobs.append(Polygon([polar((x, y), t, r * (1 + .28 * math.sin(math.radians(2 * t) + a) + .16 * math.sin(math.radians(3 * t) + b)))
                              for t in range(0, 360, 5)]))
    pieces = [piece(inset(card, 4, 'round'), 'satin', 0, 6, 1)]
    levels = [250, 218, 188, 160, 134, 110, 88, 67, 47, 28, 10]
    for n, reach in enumerate(levels):
        merged = unary_union([b.buffer(reach) for b in blobs]).buffer(26).buffer(-52).buffer(26)
        finish = ['satin', 'polished', 'antique', 'polished-pale'][n % 4]
        pieces.append(piece(merged.intersection(inside), finish, 4 + n * 4.5, 8, 2.6, (.03 * (n % 3 - 1), .04 * (n % 2))))
    panel = outline((512, 950), ((300, 950), (180, 944), (110, 962)), ((74, 972), (66, 1000), (66, 1040)), ((66, 1160),),
                    ((66, 1290), (360, 1330), (512, 1420)))
    pieces += plate(panel, low=54, step='antique')
    return pieces + frame(card, (0, 13, 'polished', 66, 6), (13, 22, 'antique', 58, 3))


def honeycomb(rng):
    """Hexagonal tiles standing at different heights, some of them black."""
    card = outline((512, 48), *line((262, 48), (28, 250), (28, 1256), (262, 1470), (512, 1470)))
    inside, size = inset(card, 30), 50
    pieces = [piece(inset(card, 4), 'onyx', 0, 6, 1)]
    for col in range(-1, 15):
        for row in range(-1, 14):
            x, y = col * size * 1.5, (row + (col % 2) / 2) * size * math.sqrt(3) + 40
            tile = Polygon([(x + size * math.cos(math.radians(a)), y + size * math.sin(math.radians(a))) for a in range(0, 360, 60)])
            tile = inset(tile, 2.6).intersection(inside)
            if tile.is_empty:
                continue
            edge = min(1, math.hypot(x - 430, y - 560) / 560)
            finish = rng.choices(['satin', 'polished', 'polished-deep', 'pale', 'onyx'], [5, 3, 2, 2, 3 * edge ** 2])[0]
            pieces.append(piece(tile, finish, 4, 10 + rng.random() * 34 * edge, 5, (rng.uniform(-.16, .16), rng.uniform(-.16, .16))))
    tab = Polygon([(118, 236), (298, 236), (348, 340), (298, 446), (118, 446), (68, 340)])
    panel = outline((512, 944), *line((170, 944), (66, 1040), (66, 1212), (286, 1412), (512, 1412)))
    pieces += plate(tab, low=34) + plate(panel, low=34, step='onyx')
    return pieces + frame(card, (0, 14, 'polished', 58, 6), (14, 22, 'onyx', 44, 2), (22, 30, 'polished', 52, 3.5))


def deco(rng):
    """Art Deco: stepped skyline outline over rows of fan scales."""
    card = outline((512, 40), *line((392, 40), (392, 78), (272, 78), (272, 116), (152, 116), (152, 156), (30, 156), (30, 1250),
                                    (130, 1250), (130, 1312), (250, 1312), (250, 1374), (380, 1374), (380, 1428), (512, 1476)))
    inside = inset(card, 28)
    pieces = [piece(inset(card, 4), 'onyx', 0, 6, 1)]
    radius, covered = 128, Polygon()
    for row in range(16, -1, -1):
        y, discs = 70 + row * radius * .5, []
        for col in range(-1, 6):
            x = 512 + (col - 2) * 2 * radius + (radius if row % 2 else 0)
            disc = Point(x, y).buffer(radius - 1.5, quad_segs=32)
            for n, (a, b, finish) in enumerate([(0, 14, 'polished'), (18, 46, 'satin-up'), (50, 60, 'polished-pale'), (64, 92, 'polished-deep'), (96, 200, 'polished')]):
                band = Point(x, y).buffer(radius - 1.5 - a, quad_segs=32).difference(Point(x, y).buffer(max(radius - 1.5 - b, .1), quad_segs=32))
                pieces.append(piece(band.difference(covered).intersection(inside), finish, 4, 16 - n * 2, 2.6, (0, .10 - .05 * n)))
            discs.append(disc)
        covered = unary_union([covered, *discs])
    tab = Polygon([(86, 222), (330, 222), (330, 402), (298, 402), (298, 436), (264, 436), (264, 466), (152, 466), (152, 436), (118, 436), (118, 402), (86, 402)])
    panel = outline((512, 940), *line((190, 940), (190, 962), (130, 962), (130, 986), (74, 986), (74, 1206), (174, 1206), (174, 1268),
                                      (294, 1268), (294, 1330), (424, 1330), (424, 1392), (512, 1424)))
    pieces += plate(tab, low=22) + plate(panel, low=22, step='onyx')
    return pieces + frame(card, (0, 12, 'polished', 48, 5), (12, 19, 'onyx', 30, 2), (19, 28, 'polished', 40, 4))


def vortex(rng):
    """Turbine: long blades spiralling out of a hub behind the player's head."""
    card = outline((512, 46), ((430, 112), (260, 122), (112, 80)), ((98, 134), (72, 166), (26, 184)), ((26, 1120),),
                   ((26, 1310), (320, 1376), (512, 1478)))
    inside, hub = inset(card, 24).intersection(box(0, 0, W, 1190)), (560, 540)
    pieces = [piece(inset(card, 4), 'antique', 0, 6, 1)]

    def edge(angle):
        return [polar(hub, angle + 78 * (r / 900) ** .8, r) for r in range(96, 1160, 14)]
    count = 22
    for n in range(count):
        a = n * 360 / count
        for start, end, finish, low, tilt in [(0, .60, 'polished' if n % 2 else 'satin-diag', 8, .14), (.64, .74, 'polished-pale', 14, -.1), (.79, .97, 'antique', 4, .05)]:
            shape = Polygon(edge(a + start * 360 / count) + edge(a + end * 360 / count)[::-1]).buffer(0)
            lean = math.radians(a)
            pieces.append(piece(shape.intersection(inside), finish, low, 13, 3, (tilt * math.cos(lean), tilt * math.sin(lean))))
    pieces += [piece(Point(hub).buffer(118).difference(Point(hub).buffer(98)), 'polished', 8, 26, 6), piece(Point(hub).buffer(98), 'spun', 4, 12, 1)]
    panel = outline((512, 966), ((400, 944), (240, 936), (74, 948)), ((62, 1120),), ((66, 1270), (330, 1330), (512, 1424)))
    pieces += plate(panel, step='antique')
    return pieces + frame(card, (0, 15, 'polished', 42, 7), (15, 24, 'polished-deep', 32, 4))


def weave(rng):
    """Woven gold ribbon over black lacquer, like a jeweller's mesh strap."""
    corner = [(30 + 88 * math.cos(math.radians(t)), 58 + 88 * math.sin(math.radians(t))) for t in range(0, 91, 6)]
    low = [(x, H - 8 - y) for x, y in reversed(corner)]
    card = outline((512, 58), *line(*corner, *low, (512, H - 66)))
    inside, cell = inset(card, 28), 62
    pieces = [piece(inset(card, 4), 'onyx', 0, 6, 1)]
    for i in range(-16, 17):
        for j in range(-16, 17):
            if (i + j) % 2:
                continue
            x, y = i * cell, j * cell
            across = i % 2 == 0
            long, short = cell * .97, cell * .45
            shape = box(x - long, y - short, x + long, y + short) if across else box(x - short, y - long, x + short, y + long)
            shape = translate(rotate(shape, 45, origin=(0, 0)), 512, 560).intersection(inside)
            pieces.append(piece(shape, 'satin-diag' if across else 'satin-anti', 6, 18, 9, (.10, -.10) if across else (-.12, -.08)))
    tab = box(84, 232, 332, 452).buffer(-22).buffer(22)
    panel = box(72, 938, 952, 1500).intersection(inset(card, 50)).buffer(-14).buffer(14)
    pieces += plate(tab, 'pale', low=24, step='onyx') + plate(panel, 'pale', low=24, step='onyx')
    return pieces + frame(card, (0, 12, 'polished', 46, 5), (12, 20, 'onyx', 30, 2), (20, 28, 'polished', 40, 3.5))


def shards(rng):
    """Black and gold blades slashing across an asymmetric card."""
    card = Polygon([(120, 40), (610, 40), (668, 84), (930, 84), (1000, 160), (1000, 560), (974, 600), (1000, 640), (1000, 1230), (905, 1330),
                    (600, 1404), (512, 1478), (424, 1404), (119, 1330), (24, 1230), (24, 700), (50, 660), (24, 620), (24, 136)])
    inside = inset(card, 24)
    pieces = [piece(inset(card, 4), 'onyx', 0, 8, 1)]

    def slash(top, bottom, wide_top, wide_bottom):
        return Polygon([(top, 20), (top + wide_top, 20), (bottom + wide_bottom, 1000), (bottom, 1000)])
    for top, bottom, a, b, finish, height, tilt in [
        (-260, -900, 850, 750, 'satin-diag', 8, (.08, .05)), (610, -110, 26, 40, 'polished-pale', 26, (-.2, .1)), (656, -30, 60, 10, 'polished-deep', 14, (.2, .1)),
        (690, 60, 14, 120, 'polished', 20, (.12, -.1)), (742, 230, 90, 26, 'satin-diag', 16, (-.1, .12)), (860, 300, 12, 14, 'polished-pale', 30, (0, .1)),
        (930, 380, 120, 60, 'polished', 12, (.16, .16)), (1090, 500, 20, 90, 'polished-deep', 22, (-.18, 0)), (1160, 650, 110, 20, 'satin-diag', 14, (.1, -.12)),
        (1330, 740, 30, 60, 'polished', 26, (-.1, .2)), (1420, 860, 160, 70, 'polished-pale', 12, (.05, .1)),
    ]:
        pieces.append(piece(slash(top, bottom, a, b).intersection(inside), finish, 6, height, 4, tilt))
    for x, y, size, turn in [(640, 330, 70, 10), (770, 520, 46, 50), (880, 250, 58, 80), (420, 700, 50, 30), (250, 800, 64, 65), (900, 790, 74, 20), (560, 130, 40, 70), (700, 760, 34, 0)]:
        chip = rotate(Polygon([(x - size, y), (x - size * .1, y - size * .35), (x + size, y - size * .05), (x + size * .1, y + size * .3)]), -turn)
        pieces.append(piece(chip.intersection(inside), 'polished', 30, 14, 4, (rng.uniform(-.3, .3), rng.uniform(-.3, .3))))
    panel = Polygon([(66, 976), (700, 930), (958, 962), (958, 1212), (884, 1292), (580, 1364), (512, 1420), (444, 1364), (140, 1292), (66, 1212)])
    pieces += plate(panel, low=38, step='onyx')
    return pieces + frame(card, (0, 13, 'polished', 58, 6), (13, 24, 'onyx', 46, 3))


def laurel(rng):
    """Medal: engraved rosette field, laurel branches and a coin-milled rim."""
    top = [(512 - 486 * abs(math.sin(t)) ** .72, 640 - 582 * abs(math.cos(t)) ** .72) for t in (math.radians(d) for d in range(0, 91, 3))]
    card = outline(top[0], *line(*top[1:], (26, 1150)), ((26, 1320), (330, 1380), (512, 1474)))
    pieces = [piece(inset(card, 4, 'round'), 'guilloche', 0, 8, 1)]
    edge = inset(card, 21, 'round').exterior
    count = int(edge.length / 17)
    for n in range(count):
        pieces.append(piece(edge.interpolate(n / count, normalized=True).buffer(6.6), 'polished', 8, 20, 5))
    centre, radius, inside = (512, 560), 376, inset(card, 42, 'round')
    for side in (-1, 1):
        stem = LineString([polar(centre, side * a, radius) for a in range(84, 164, 2)])
        pieces.append(piece(stem.buffer(5), 'polished-deep', 10, 14, 4))
        for n, a in enumerate(range(86, 160, 9)):
            size = 60 + n * 4.5
            for lean, reach in ((34, 1), (-34, .92)):
                x, y = polar(centre, side * a, radius)
                half = [(size * 2 * t, size * .40 * math.sin(math.pi * t ** .8)) for t in (k / 24 for k in range(25))]
                heading = side * a - 90 - side * 90 - side * lean
                for half_side, tone in ((1, 'polished-pale'), (-1, 'polished')):
                    leaf = Polygon([(px * reach, half_side * (py + .1) * reach) for px, py in half] + [(0, 0)]).buffer(0)
                    leaf = translate(rotate(leaf, heading, origin=(0, 0)), x, y)
                    turn = math.radians(heading + 90 * half_side)
                    pieces.append(piece(leaf.intersection(inside), tone, 14 + n % 2 * 4, 15, 4, (.26 * math.cos(turn), -.26 * math.sin(turn))))
    panel = outline((512, 966), ((380, 934), (210, 934), (84, 966)), ((70, 1140),), ((70, 1276), (340, 1330), (512, 1416)))
    pieces += plate(panel, low=26, step='polished-deep')
    return pieces + frame(inset(card, 0), (0, 12, 'polished', 44, 5.5), (30, 39, 'polished', 34, 4))


def pitch(rng):
    """Football pitch from above: mown stripes of gold with the markings laid in."""
    card = outline((512, 44), ((440, 104), (340, 112), (270, 100)), ((200, 90), (120, 84), (62, 54)), ((14, 220), (26, 420), (26, 620)), ((26, 1140),),
                   ((26, 1310), (330, 1370), (512, 1478)))
    inside = inset(card, 26)
    pieces = [piece(inset(card, 4), 'antique', 0, 6, 1)]
    for n, y in enumerate(range(40, 1500, 86)):
        band = box(0, y, W, y + 85)
        pieces.append(piece(band.intersection(inside), 'satin-diag' if n % 2 else 'satin-anti', 6, 6, 1, (.03, .13) if n % 2 else (-.03, -.10)))
    middle, half = 640, 6

    def stroke(points):
        return LineString(points).buffer(half, cap_style='flat', join_style='mitre')
    spot = (512, 372)
    marks = [
        box(64, 124, 960, 136), box(64, 124, 76, 1106), box(948, 124, 960, 1106), stroke([(70, middle), (954, middle)]),
        Point(512, middle).buffer(138, quad_segs=48).exterior.buffer(half), Point(512, middle).buffer(14),
        stroke([(296, 130), (296, 430), (728, 430), (728, 130)]), stroke([(402, 130), (402, 232), (622, 232), (622, 130)]), Point(spot).buffer(11),
        Point(spot).buffer(118, quad_segs=48).exterior.buffer(half).intersection(box(0, 430, W, 600)),
        Point(70, 130).buffer(44).exterior.buffer(half).intersection(box(70, 130, 200, 260)),
        Point(954, 130).buffer(44).exterior.buffer(half).intersection(box(800, 130, 954, 260)),
    ]
    for n, mark in enumerate(marks):
        pieces.append(piece(mark.intersection(inside), 'polished-pale', 10, 13 + n * .1, 4))
    panel = outline((512, 946), *line((106, 946), (66, 986), (66, 1140)), ((66, 1276), (340, 1326), (512, 1424)))
    pieces += plate(panel, low=22, step='antique')
    return pieces + frame(card, (0, 15, 'polished', 42, 7), (15, 26, 'polished-deep', 32, 4))


def liquid(rng):
    """Molten gold: one poured, rippling surface that settles where the text goes."""
    points = [(512 - 486 * abs(math.sin(t)) ** .42, 750 - 700 * (1 if math.cos(t) > 0 else -1) * abs(math.cos(t)) ** .42)
              for t in (math.radians(d) for d in range(0, 181, 2))]
    card = outline(points[0], *line(*points[1:-9]), ((400, 1440), (470, 1440), (512, 1484)))
    pieces = [piece(inset(card, 10, 'round'), 'liquid', 0, 14, 2)]
    wave = [(x, 948 + 20 * math.sin((x - 60) / 140)) for x in range(20, 1010, 8)]
    pieces.append(piece(LineString(wave).buffer(6).intersection(inset(card, 14, 'round')), 'polished-pale', 10, 16, 5))
    return pieces + [piece(ring(card, 0, 20, 'round'), 'polished', 0, 44, 9.4), piece(ring(card, 26, 32, 'round'), 'polished-pale', 6, 20, 2.8)]


# name: (function, random seed, softbox angle, softbox stripes, softbox contrast, tint over the gold)
DESIGNS = {
    '01-facet': (facet, 4, 35, 1.0, 1.0, (1, 1, 1)),
    '02-contour': (contour, 7, 60, .8, .8, (1, .90, .68)),
    '03-honeycomb': (honeycomb, 3, 30, .8, .8, (1, 1, 1)),
    '04-deco': (deco, 1, 90, .7, .8, (1, .96, .85)),
    '05-vortex': (vortex, 1, 20, .9, .9, (1, .87, .62)),
    '06-weave': (weave, 1, 45, .7, .8, (1, 1, 1.15)),
    '07-shards': (shards, 5, -30, .9, 1.0, (1, 1, .9)),
    '08-laurel': (laurel, 1, 50, .7, .8, (.98, 1.05, 1.55)),
    '09-pitch': (pitch, 1, 25, .6, .7, (.98, 1.03, 1.1)),
    '10-liquid': (liquid, 1, 30, 1.1, 1.0, (1, .95, .78)),
}

run(DESIGNS)

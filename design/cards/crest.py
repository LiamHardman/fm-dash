"""The crest that every edition shares: outline, frame, stats panel and sunburst."""
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cardkit import *  # noqa: E402, F403

FOCUS = (512, 1010)
CARD = outline((512, 74), ((375, 74), (290, 130), (168, 168)), ((160, 170),), ((158, 218), (112, 232), (66, 234)),
               ((64, 268), (42, 288), (19, 294)), ((19, 594),), ((37, 622),), ((37, 1262),),
               ((37, 1300), (75, 1316), (128, 1322)), ((330, 1335), (430, 1372), (512, 1441)))
PLATE = outline((512, 944), ((142, 944),), ((92, 996),), ((92, 1192),), ((128, 1230),), ((330, 1262), (440, 1300), (512, 1352)))

# Blades: (from angle, to angle, finish, tilt); degrees clockwise from straight up.
P, F, S = 'polished', 'fluted', 'satin'
LEFT = [(-97, -86, P, (.08, -.1)), (-84, -75, F, (-.1, .06)), (-73.5, -68, P, (.14, .12)), (-64, -54, F, (-.05, .1)), (-52.5, -46, P, (.12, .2))]
RIGHT = [(87, 97, P, (-.08, -.1)), (75, 85, F, (.1, .06)), (68, 73.5, P, (-.14, .12)), (53, 63.5, F, (.05, .1)), (45.5, 51.5, P, (-.12, .2)),
         (33.5, 41, F, (.08, .04)), (27.5, 32, P, (-.16, .1))]
FACETS = [(-44, -16, S, (-.16, .05)), (-7.5, .5, S, (.12, .12)), (6.5, 12.5, S, (-.1, .1)), (20, 29, S, (.22, -.06))]
INLAYS = [(-16, -14.4, P, (.1, .1)), (-14.2, -9.2, F, (0, 0)), (-9, -7.5, P, (-.12, .1)), (.5, 1.8, P, (.2, .1)), (5.2, 6.5, P, (0, 0)),
          (12.5, 14.2, P, (-.2, .1)), (14.4, 18.3, F, (0, 0)), (18.5, 20, P, (0, 0))]


def mirrored(blades):
    return [(-b, -a, finish, (-tilt[0], tilt[1])) for a, b, finish, tilt in blades]


def burst(inside, left=LEFT, right=RIGHT, facets=FACETS, inlays=INLAYS, curl=(9, 0, -9), focus=FOCUS):
    """Blades fanning out from behind the stats panel. curl: how far the left wing, centre and right wing bend."""
    def blade(a, b, finish, tilt, sweep, gap, low, thick, bevel):
        def edge(angle):
            return [polar(focus, angle + sweep * (r / 700) ** 2, r) for r in range(70, 1400, 18)]
        shape = Polygon(edge(a) + edge(b)[::-1]).buffer(0).buffer(-gap).intersection(inside)
        return piece(shape, finish, low, thick, bevel, tilt, focus, sweep)
    return [blade(*b, curl[1], .7, 4, 5, 2) for b in facets] + [blade(*b, curl[1], .4, 6, 9, 2.5) for b in inlays] \
        + [blade(*b, curl[0], 1.2, 8, 16, 4) for b in left] + [blade(*b, curl[2], 1.2, 8, 16, 4) for b in right]


def lowered(shape, drop):
    """The card with its lower half moved down, for layouts that print the stats lower."""
    return Polygon([(x, y + (drop if y > 640 else 0)) for x, y in shape.exterior.coords]).buffer(0)


def shell(inner, swap=None, beads=False, drop=0, lift=0):
    """Frame, ground and stats panel around the pieces that inner(inside) returns.
    swap: finish -> finish, or part -> finish for 'ground', 'rim', 'step' and 'plate'.
    lift raises the panel and rim above tall motifs."""
    swap = swap or {}
    card, panel = lowered(CARD, drop), lowered(PLATE, drop)
    inside, rail = inset(card, 25), swap.get(P, P)
    pieces = [piece(inset(card, 5), swap.get('ground', 'hammered'), 0, 6, 2)]
    pieces += [p._replace(finish=swap.get(p.finish, p.finish)) for p in inner(inside)]
    pieces += [piece(panel.buffer(20, join_style='mitre').intersection(inside), swap.get('step', 'antique'), 10, 18 + lift, 5),
               piece(inset(panel, 3), swap.get('plate', 'satin'), 20 + lift, 12, 1), piece(ring(panel, -9, 3), rail, 20 + lift, 22, 5.5)]
    if beads:
        track = inset(card, 25, 'round').exterior
        count = round(track.length / 17.5)
        pieces += [piece(track.interpolate(n / count, normalized=True).buffer(6.8), rail, 10, 26 + lift, 5.5) for n in range(count)]
        pieces.append(piece(ring(card, 15, 34), swap.get('rim', 'antique'), 0, 14 + lift, 1))
    else:
        pieces.append(piece(ring(card, 15, 33), swap.get('rim', 'antique'), 0, 33 + lift, 5))
    return pieces + [piece(ring(card, 0, 17), rail, 0, 44 + lift, 8), piece(ring(card, 33, 39), rail, 0, 38 + lift, 2.6)]


def crest(swap=None, beads=False, **blades):
    return shell(lambda inside: burst(inside, **blades), swap, beads)


SWEPT = {'facets': [(-60, *FACETS[0][1:]), *FACETS[1:]], 'curl': (9, 13, 13)}  # the first facet reaches under the wing

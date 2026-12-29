"""Ten variations on the original Gold Rare sunburst (gold-rare.svg). See cardkit.py for how to run it."""
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cardkit import *  # noqa: E402, F403
from cardkit import run  # noqa: E402
from crest import *  # noqa: E402, F403


def swept(rng):
    """The rays behind the player and on the right all sweep the same way."""
    return crest(**SWEPT)


def symmetric(rng):
    side = INLAYS[:3]
    return crest(right=mirrored(LEFT), facets=[FACETS[0], (-7.5, 7.5, S, (.1, .12)), *mirrored(FACETS[:1])], inlays=side + mirrored(side))


def enamel(rng):
    """Black enamel where the hammered gold was, and in the rim."""
    return crest(swap={'ground': 'onyx', 'rim': 'onyx', 'step': 'onyx'})


def open_centre(rng):
    """No rays behind the player: only the wings remain."""
    return crest(facets=[(-44, -5, S, (-.12, .05)), (-5, 28, S, (.12, .08))], inlays=[])


def champagne(rng):
    """Pale champagne ribs over deep gold."""
    return crest(swap={P: 'polished-pale', S: 'satin', F: 'fluted-pale', 'rim': 'polished-deep', 'plate': 'pale'})


def rose(rng):
    """Rose gold ribs, rim and panel edge."""
    return crest(swap={P: 'rose', 'rim': 'polished', 'step': 'polished'})


def fine(rng):
    """Twice the rays, half the width."""
    def split(blades):
        result = []
        for a, b, finish, (tx, ty) in blades:
            middle, gap = (a + b) / 2, min(.9, (b - a) * .12)
            result += [(a, middle - gap, finish, (tx, ty)), (middle + gap, b, P if finish == F else F, (-tx, ty))]
        return result
    centre, a = [], -16
    while a < 26:
        centre += [(a, a + .9, P, (.12, .1)), (a + 1.1, a + 3.4, S, (rng.uniform(-.15, .15), .08)), (a + 3.6, a + 5.8, F, (0, 0))]
        a += 6
    return crest(left=split(LEFT), right=split(RIGHT), facets=[FACETS[0]], inlays=centre)


def rising(rng):
    """The burst starts lower left, so long rays cross the whole card."""
    left = [(-94, -80, P, (.08, -.1)), (-77, -64, F, (-.1, .06)), (-61, -53, P, (.14, .12)), (-48, -36, F, (-.05, .1)), (-34, -27, P, (.12, .2))]
    right = [(83, 92, P, (-.08, -.1)), (74, 81, F, (.1, .06)), (68, 72, P, (-.14, .12)), (57, 65, F, (.05, .1)), (50.5, 55, P, (-.12, .2)), (42, 48, F, (.08, .04)), (36.5, 40, P, (-.16, .1))]
    facets = [(-25, 4, S, (-.16, .05)), (11.5, 18, S, (.12, .12)), (23, 27.5, S, (-.1, .1)), (33, 37.5, S, (.2, -.06))]
    inlays = [(4, 5.2, P, (.1, .1)), (5.4, 10, F, (0, 0)), (10.2, 11.5, P, (-.12, .1)), (18, 19, P, (.2, .1)), (22, 23, P, (0, 0)),
              (27.5, 28.8, P, (-.2, .1)), (29, 31.6, F, (0, 0)), (31.8, 33, P, (0, 0))]
    return crest(left, right, facets, inlays, curl=(6, 0, -3), focus=(310, 1010))


def molten(rng):
    """The smooth panels between the rays ripple like poured gold; the stats panel stays brushed."""
    def pour(blades):
        return [(a, b, 'liquid', (tx * .4, ty * .4)) for a, b, _, (tx, ty) in blades]
    return crest(facets=pour(FACETS))


def beaded(rng):
    """A string of polished beads set into the rim."""
    return crest(beads=True, swap={'rim': 'onyx'})


GOLD = (31, 1.093, 1.0, (1, 1, 1), .458)
DESIGNS = {f'{n:02}-{name}': (design, 1, *GOLD) for n, (name, design) in enumerate([
    ('swept', swept), ('symmetric', symmetric), ('enamel', enamel), ('open', open_centre), ('champagne', champagne),
    ('rose', rose), ('fine', fine), ('rising', rising), ('molten', molten), ('beaded', beaded)], 1)}

run(DESIGNS)

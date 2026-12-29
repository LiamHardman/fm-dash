"""Shared Blender modelling and rendering for the card designs. Import it from a design script run as

  blender -b --factory-startup -P <script>.py -- <shapely dir> <out dir> <scale%> <samples> [name ...]

Coordinates are card pixels (1024 x 1536, y down); 100 px = 1 Blender unit. A design function returns
a list of pieces: flat outlines given a height, a thickness, a bevel and a finish. The app prints on
these areas, so keep them calm: rating x 110-310, y 250-430; stats x 120-905, y 975-1300.
"""
import math
import random
import sys
from collections import namedtuple

import bpy

shapely_dir, out_dir, scale, samples, *only = sys.argv[sys.argv.index('--') + 1:]
sys.path.append(shapely_dir)
from shapely.affinity import rotate, translate  # noqa: E402
from shapely.geometry import LineString, MultiPoint, Point, Polygon, box  # noqa: E402
from shapely.ops import triangulate, unary_union  # noqa: E402

W, H = 1024, 1536
Piece = namedtuple('Piece', 'shape finish low thick bevel tilt focus sweep')

# finish: (colour, roughness, relief, relief options[, metallic])
YELLOW, PALE, DEEP = (1.0, .715, .235), (1.0, .84, .50), (.95, .55, .12)
ANTIQUE, ROSE = (.78, .43, .10), (1.0, .60, .36)
FINISHES = {
    'satin': (YELLOW, .25, 'brushed', {'angle': 0}),
    'satin-up': (YELLOW, .25, 'brushed', {'angle': 90}),
    'satin-diag': (YELLOW, .24, 'brushed', {'angle': 45}),
    'satin-anti': (DEEP, .24, 'brushed', {'angle': -45}),
    'pale': (PALE, .22, 'brushed', {'angle': 0}),
    'polished': (YELLOW, .09, None, {}),
    'polished-pale': (PALE, .08, None, {}),
    'polished-deep': (DEEP, .10, None, {}),
    'rose': (ROSE, .14, None, {}),
    'antique': (ANTIQUE, .18, None, {}),
    'fluted': ((1.0, .65, .17), .19, 'fluted', {}),
    'fluted-pale': (PALE, .17, 'fluted', {}),
    'hammered': ((.92, .58, .13), .22, 'hammered', {}),
    'sand': (DEEP, .30, 'sand', {}),
    'spun': (YELLOW, .22, 'spun', {'centre': (512, 560)}),
    'guilloche': (YELLOW, .20, 'guilloche', {'centre': (512, 600)}),
    'liquid': (YELLOW, .10, 'liquid', {}),
    'onyx': ((.012, .010, .009), .12, 'onyx', {}),
}

# Design functions may change these, and add finishes, before their pieces are built.
LOOK = {'shadow': (.26, .11, .025), 'warmth': 1.0}  # colour of the crevices; how golden the light is


def bezier(points, count=28):
    result = []
    for step in range(1, count + 1):
        t, level = step / count, points
        while len(level) > 1:
            level = [((1 - t) * a[0] + t * b[0], (1 - t) * a[1] + t * b[1]) for a, b in zip(level, level[1:])]
        result.append(level[0])
    return result


def outline(start, *segments):
    """Left half from top centre to bottom centre, mirrored. A one-point segment is a straight line."""
    points = [start]
    for segment in segments:
        points += list(segment) if len(segment) == 1 else bezier([points[-1], *segment])
    return Polygon(points + [(W - x, y) for x, y in reversed(points)]).buffer(0)


def line(*points):
    return [(point,) for point in points]


def inset(shape, amount, join='mitre'):
    return shape.buffer(-amount, join_style=join, mitre_limit=2.5)


def ring(shape, outer, inner, join='mitre'):
    return inset(shape, outer, join).difference(inset(shape, inner, join))


def piece(shape, finish, low, thick, bevel, tilt=(0, 0), focus=(512, 1010), sweep=0):
    """focus and sweep steer fluted finishes: where the grooves converge and how far they curl."""
    return Piece(shape, finish, low, thick, bevel, tilt, focus, sweep)


def frame(card, *bands):
    """bands: (from, to, finish, thickness, bevel), measured inwards from the card's edge."""
    return [piece(ring(card, a, b), finish, 0, thick, bevel) for a, b, finish, thick, bevel in bands]


def plate(shape, field='satin', rail='polished', low=16, step=None):
    pieces = [piece(inset(shape, 5), field, low, 14, 1), piece(ring(shape, 0, 10), rail, low, 22, 4)]
    if step:
        pieces.append(piece(shape.buffer(14, join_style='mitre'), step, low - 6, 16, 4))
    return pieces


def polar(centre, angle, radius):
    """Angle in degrees clockwise from straight up."""
    a = math.radians(angle)
    return centre[0] + radius * math.sin(a), centre[1] - radius * math.cos(a)


def cut_plate(top, bottom, left=92, chamfer=46, tip=0):
    return outline((512, top), *line((left + chamfer, top), (left, top + chamfer), (left, bottom - chamfer),
                                     (left + chamfer, bottom), (512, bottom + tip)))


# --- Blender ---------------------------------------------------------------------------------

class Nodes:
    """Terse shader-node builder: n('Type', {input: value or socket}, attribute=...)."""

    def __init__(self, tree):
        self.tree = tree
        tree.nodes.clear()

    def __call__(self, kind, inputs=None, out=0, **attributes):
        node = self.tree.nodes.new('ShaderNode' + kind)
        for key, value in attributes.items():
            setattr(node, key, value)
        for key, value in (inputs or {}).items():
            if isinstance(value, bpy.types.NodeSocket):
                self.tree.links.new(value, node.inputs[key])
            else:
                node.inputs[key].default_value = value
        return node.outputs[out] if node.outputs else None

    def math(self, operation, a, b=0.0):
        return self('Math', {0: a, 1: b}, operation=operation)

    def ramp(self, factor, stops):
        node = self.tree.nodes.new('ShaderNodeValToRGB')
        self.tree.links.new(factor, node.inputs[0])
        elements = node.color_ramp.elements
        while len(elements) < len(stops):
            elements.new(.5)
        for element, (position, value) in zip(elements, stops):
            element.position, element.color = position, (*value, 1)
        return node.outputs[0]

    def axes(self, vector):
        return [self('SeparateXYZ', {0: vector}, out=axis) for axis in 'XYZ']


def material(name, tint):
    mat = bpy.data.materials.new(name)
    n = Nodes(mat.node_tree)
    colour, roughness, relief, options, *metallic = FINISHES[name]
    metallic = metallic[0] if metallic else 0.0 if relief == 'onyx' else 1.0
    colour = tuple(min(c * t, 1) for c, t in zip(colour, tint))
    position = n('NewGeometry', out='Position')
    x, y, _ = n.axes(position)
    tilt = n('Attribute', out='Vector', attribute_type='OBJECT', attribute_name='tilt')
    lean = n('VectorMath', {0: n('NewGeometry', out='Normal'), 1: tilt}, operation='ADD')
    normal = n('VectorMath', {0: lean}, operation='NORMALIZE')

    def bump(height, strength, distance):
        return n('Bump', {'Height': height, 'Strength': strength, 'Distance': distance, 'Normal': normal})

    def around():
        cx, cy = options['centre']
        dx, dy = n.math('SUBTRACT', x, cx / 100), n.math('SUBTRACT', y, (H - cy) / 100)
        return n.math('ARCTAN2', dx, dy), n.math('SQRT', n.math('ADD', n.math('MULTIPLY', dx, dx), n.math('MULTIPLY', dy, dy)))

    if relief == 'brushed':
        turned = n('VectorRotate', {'Vector': position, 'Angle': math.radians(-options['angle'])}, rotation_type='Z_AXIS')
        grain = n('TexNoise', {'Vector': n('VectorMath', {0: turned, 1: (1.2, 60, 1)}, operation='MULTIPLY'), 'Scale': 1.6, 'Detail': 5})
        normal = bump(grain, .10, .02)
        roughness = n.math('ADD', n.math('MULTIPLY', grain, .16), roughness - .08)
    elif relief == 'fluted':
        focus = n.axes(n('Attribute', out='Vector', attribute_type='OBJECT', attribute_name='focus'))  # x, y, sweep
        dx, dy = n.math('SUBTRACT', x, focus[0]), n.math('SUBTRACT', y, focus[1])
        square = n.math('ADD', n.math('MULTIPLY', dx, dx), n.math('MULTIPLY', dy, dy))
        angle = n.math('SUBTRACT', n.math('ARCTAN2', dx, dy), n.math('MULTIPLY', square, focus[2]))
        normal = bump(n.math('SINE', n.math('MULTIPLY', angle, 2 * math.pi * 57.3 / 1.25)), .9, .035)
    elif relief == 'hammered':
        cells = n('TexVoronoi', {'Vector': position, 'Scale': 7.0}, feature='F1')
        normal = bump(n.math('POWER', cells, 2), 1.0, .085)
    elif relief == 'spun':
        _, radius = around()
        normal = bump(n('TexNoise', {'Vector': n('CombineXYZ', {0: radius}), 'Scale': 60, 'Detail': 4}), .25, .02)
    elif relief == 'guilloche':
        angle, radius = around()
        weave_a = n.math('SINE', n.math('ADD', n.math('MULTIPLY', angle, 72), n.math('MULTIPLY', n.math('SINE', n.math('MULTIPLY', radius, 2.4)), 5)))
        weave_b = n.math('SINE', n.math('SUBTRACT', n.math('MULTIPLY', angle, 72), n.math('MULTIPLY', n.math('SINE', n.math('MULTIPLY', radius, 2.4)), 5)))
        fade = n('MapRange', {'Value': radius, 'From Min': 1.2, 'From Max': 3.0, 'To Min': 0.0, 'To Max': .5})  # the lines crowd at the centre
        normal = bump(n.math('MAXIMUM', weave_a, weave_b), fade, .03)
    elif relief == 'sand':
        normal = bump(n('TexNoise', {'Vector': position, 'Scale': 26, 'Detail': 3}), .8, .05)
    elif relief == 'liquid':
        flow = n('TexNoise', {'Vector': n('VectorMath', {0: position, 1: (.30, .17, 1)}, operation='MULTIPLY'), 'Scale': 1.0, 'Detail': .6, 'Distortion': 2.2})
        # Calm at the stats (y up, below 5.9) and near the rating.
        rise = n('MapRange', {'Value': y, 'From Min': 5.0, 'From Max': 7.2, 'To Min': .07, 'To Max': 1.0}, interpolation_type='SMOOTHSTEP')
        apart = n('VectorMath', {0: position, 1: (2.08, 11.9, .14)}, out='Value', operation='DISTANCE')
        clear = n('MapRange', {'Value': apart, 'From Min': .9, 'From Max': 2.6, 'To Min': .25, 'To Max': 1.0}, interpolation_type='SMOOTHSTEP')
        normal = n('Bump', {'Height': flow, 'Strength': n.math('MULTIPLY', rise, clear), 'Distance': 4.5, 'Normal': normal})
    occlusion = n('AmbientOcclusion', {'Distance': .45}, out='AO', samples=6)
    shade = n.ramp(occlusion, [(.2, LOOK['shadow']), (.8, (1, 1, 1))])
    surface = (*colour, 1)
    if relief == 'marble':
        cloud = n('TexNoise', {'Vector': position, 'Scale': .55, 'Detail': 7, 'Distortion': 1.6})
        vein = n.math('ABSOLUTE', n.math('SUBTRACT', cloud, .5))
        surface = n.ramp(vein, [(0, options['vein']), (.012, tuple(c * .86 for c in colour)), (.07, colour)])
    base = n('MixRGB', {0: 1.0, 1: surface, 2: shade}, blend_type='MULTIPLY')
    shader = n('BsdfPrincipled', {'Base Color': base, 'Metallic': metallic, 'Roughness': roughness, 'Normal': normal})
    n('OutputMaterial', {'Surface': shader})
    return mat


def add(item, materials, tint):
    shape, bevel = item.shape, item.bevel
    parts = [p for p in getattr(shape, 'geoms', [shape]) if p.geom_type == 'Polygon' and p.area > 12]
    for part in parts:
        part, edge = part.simplify(.1), bevel
        while edge > .3 and part.buffer(-edge * 1.15).is_empty:  # slivers cannot carry the full bevel
            edge *= .7
        curve = bpy.data.curves.new('piece', 'CURVE')
        curve.dimensions, curve.fill_mode = '2D', 'BOTH'
        for loop in (part.exterior, *part.interiors):
            points = list(loop.coords)[:-1]
            spline = curve.splines.new('POLY')
            spline.points.add(len(points) - 1)
            for point, (px, py) in zip(spline.points, points):
                point.co = (px / 100, (H - py) / 100, 0, 1)
            spline.use_cyclic_u = True
        curve.bevel_depth, curve.bevel_resolution, curve.offset = edge / 100, 3, -edge / 100
        curve.extrude = max(item.thick / 200 - edge / 100, .001)
        obj = bpy.data.objects.new('piece', curve)
        obj.location.z = (item.low + item.thick / 2) / 100
        obj['tilt'] = (*map(float, item.tilt), 0.0)
        obj['focus'] = (item.focus[0] / 100, (H - item.focus[1]) / 100, math.radians(item.sweep) / 49)
        if item.finish not in materials:
            materials[item.finish] = material(item.finish, tint)
        curve.materials.append(materials[item.finish])
        bpy.context.scene.collection.objects.link(obj)


def lights(angle, stripes, contrast, phase=.55):
    """A striped softbox hangs over the card: flat metal seen head-on mirrors what is above it."""
    bpy.ops.mesh.primitive_plane_add(size=1, location=(W / 200, H / 200, 6))
    softbox = bpy.context.object
    softbox.scale = (26, 30, 1)
    softbox.visible_camera = softbox.visible_shadow = False
    mat = bpy.data.materials.new('softbox')
    n = Nodes(mat.node_tree)
    x, y, _ = n.axes(n('NewGeometry', out='Position'))
    a = math.radians(angle)
    across = n.math('ADD', n.math('MULTIPLY', n.math('SUBTRACT', x, W / 200), math.cos(a)), n.math('MULTIPLY', n.math('SUBTRACT', y, H / 200), -math.sin(a)))
    tones = {'dark': (.27, .20, .10), 'mid': (.66, .59, .41), 'light': (.98, .94, .80), 'glint': (1.25, 1.26, 1.32)}
    tones = {k: tuple(m + (c - m) * contrast for c, m in zip(v, (.80, .74, .56))) for k, v in tones.items()}
    def cool(tone):  # towards a neutral studio light for silver and blue cards
        grey = sum(tone) / 3
        return tuple(grey + (c - grey) * LOOK['warmth'] for c in tone)
    tones = {k: cool(v) for k, v in tones.items()}
    order = [(0, 'mid'), (.14, 'light'), (.21, 'glint'), (.28, 'light'), (.40, 'mid'), (.47, 'dark'), (.53, 'mid'), (.61, 'glint'),
             (.67, 'light'), (.78, 'mid'), (.86, 'dark'), (.93, 'light'), (1, 'mid')]
    factor = n.math('FRACT', n.math('ADD', n.math('MULTIPLY', across, .08 * stripes), phase))
    n('OutputMaterial', {'Surface': n('Emission', {'Color': n.ramp(factor, [(p, tones[t]) for p, t in order])})})
    softbox.data.materials.append(mat)
    from mathutils import Vector
    for place, size, power in [((-5, 20, 5), (2, 16), 1500), ((17, 9, 3), (1.5, 14), 800), ((5, -6, 3), (14, 1.2), 600)]:
        light = bpy.data.lights.new('strip', 'AREA')
        light.shape, light.size, light.size_y, light.energy, light.color = 'RECTANGLE', *size, power, cool((1, .93, .82))
        obj = bpy.data.objects.new('strip', light)
        obj.location = place
        obj.rotation_euler = (Vector((W / 200, H / 200, 0)) - obj.location).to_track_quat('-Z', 'Y').to_euler()
        bpy.context.scene.collection.objects.link(obj)
    world = bpy.data.worlds.new('world')
    w = Nodes(world.node_tree)
    w('OutputWorld', {'Surface': w('Background', {'Color': (*cool((.07, .042, .015)), 1)})})
    bpy.context.scene.world = world


def render(path):
    scene = bpy.context.scene
    camera = bpy.data.objects.new('camera', bpy.data.cameras.new('camera'))
    camera.data.type, camera.data.ortho_scale = 'ORTHO', H / 100
    camera.location = (W / 200, H / 200, 20)
    scene.collection.objects.link(camera)
    scene.camera = camera
    scene.render.engine = 'CYCLES'
    cycles = scene.cycles
    cycles.samples, cycles.use_denoising, cycles.max_bounces, cycles.seed = int(samples), True, 4, 1
    settings = scene.render
    settings.resolution_x, settings.resolution_y, settings.resolution_percentage = W, H, int(scale)
    settings.film_transparent = True
    scene.view_settings.view_transform = 'Standard'
    settings.image_settings.file_format, settings.image_settings.color_mode = 'PNG', 'RGBA'
    settings.image_settings.compression = 100
    settings.filepath = path
    bpy.ops.render.render(write_still=True)


def run(designs):
    """designs: name -> (function, random seed, softbox angle, stripes, contrast, tint over the gold[, softbox phase])"""
    for name, (design, seed, angle, stripes, contrast, tint, *phase) in designs.items():
        if only and not any(name.startswith(start) for start in only):
            continue
        bpy.ops.wm.read_factory_settings(use_empty=True)
        made = {}
        for item in design(random.Random(seed)):
            add(item, made, tint)
        lights(angle, stripes, contrast, *phase)
        render(f'{out_dir}/{name}.png')
        print('DONE', name, len(bpy.data.objects))

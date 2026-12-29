"""Renders a card background from its SVG layers.

  blender -b --factory-startup -P render.py -- gold-rare.svg out.png [scale%] [samples]

Every path id in the SVG is <part>-<material>. PARTS sets how high each part sits and how its
edges are bevelled; material() builds the finishes. Units: 100 SVG px = 1 Blender unit.
"""
import math
import sys

import bpy
from mathutils import Matrix

svg, out, *rest = sys.argv[sys.argv.index('--') + 1:]
scale = int(rest[0]) if rest else 100
samples = int(rest[1]) if len(rest) > 1 else 192
W, H = 1024, 1536
FOCUS = (512, 1010)  # the point the wings fan out from, in SVG px

# part prefix: (base height, thickness, bevel), in SVG px
PARTS = {
    'base': (0, 6, 2),
    'facet': (4, 5, 2),
    'inlay': (6, 9, 2.5),
    'wing': (8, 16, 4),
    'plate-step': (10, 18, 5),
    'plate-field': (20, 12, 1),
    'plate-rail': (20, 22, 5.5),
    'rim-outer': (0, 44, 8),
    'rim-inner': (0, 33, 5),
    'rim-lip': (0, 38, 2.6),
}
# Tiny per-piece tilts, so that neighbouring pieces catch different parts of the lights.
TILT = {
    'facet-1': (-.16, .05), 'facet-2': (.12, .12), 'facet-3': (-.10, .10), 'facet-4': (.22, -.06),
    'inlay-1': (.10, .1), 'inlay-3': (-.12, .1), 'inlay-4': (.2, .1), 'inlay-6': (-.2, .1),
    'wingL-1': (.08, -.10), 'wingL-2': (-.10, .06), 'wingL-3': (.14, .12), 'wingL-4': (-.05, .10), 'wingL-5': (.12, .2),
    'wingR-1': (-.08, -.10), 'wingR-2': (.10, .06), 'wingR-3': (-.14, .12), 'wingR-4': (.05, .10),
    'wingR-5': (-.12, .2), 'wingR-6': (.08, .04), 'wingR-7': (-.16, .1),
}
GOLD = {
    'satin': ((1.0, .715, .235), .25),
    'polished': ((1.0, .77, .33), .10),
    'fluted': ((1.0, .65, .17), .19),
    'antique': ((.78, .43, .10), .18),
    'hammered': ((.92, .58, .13), .22),
}


def lookup(table, name, default=None):
    keys = [key for key in table if name.startswith(key)]
    return table[max(keys, key=len)] if keys else default


class Nodes:
    """Terse shader-node builder: n('Type', {input: value or socket}, attribute=...)."""

    def __init__(self, tree):
        self.tree = tree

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
            element.position = position
            element.color = (*(value if isinstance(value, tuple) else (value,) * 3), 1)
        return node.outputs[0]


def material(name, finish, tilt):
    mat = bpy.data.materials.new(name)
    n = Nodes(mat.node_tree)
    mat.node_tree.nodes.clear()
    colour, roughness = GOLD[finish]
    position = n('NewGeometry', out='Position')
    x, y = (n('SeparateXYZ', {0: position}, out=axis) for axis in 'XY')
    # Lean the surface a little, then add the finish's relief on top.
    lean = n('VectorMath', {0: n('NewGeometry', out='Normal'), 1: (*tilt, 0)}, operation='ADD')
    normal = n('VectorMath', {0: lean}, operation='NORMALIZE')

    def bump(height, strength, distance, below):
        return n('Bump', {'Height': height, 'Strength': strength, 'Distance': distance, 'Normal': below})

    if finish == 'fluted':
        # Grooves that converge on the wings' focus and follow their sweep.
        dx = n.math('SUBTRACT', x, FOCUS[0] / 100)
        dy = n.math('SUBTRACT', y, (H - FOCUS[1]) / 100)
        radius2 = n.math('ADD', n.math('MULTIPLY', dx, dx), n.math('MULTIPLY', dy, dy))
        sweep = math.radians(9 if name.startswith('wingL') else -9) / 49
        angle = n.math('SUBTRACT', n.math('ARCTAN2', dx, dy), n.math('MULTIPLY', radius2, sweep))
        wave = n.math('SINE', n.math('MULTIPLY', angle, 2 * math.pi * 57.3 / 1.25))
        normal = bump(wave, .9, .035, normal)
    elif finish == 'hammered':
        cells = n('TexVoronoi', {'Vector': position, 'Scale': 7.0}, feature='F1')
        normal = bump(n.math('POWER', cells, 2), 1.0, .085, normal)  # round dents with sharp ridges between
    if finish in ('satin', 'polished'):
        # Fine diagonal brushing.
        turn = n('Mapping', {'Vector': position, 'Rotation': (0, 0, math.radians(-38)), 'Scale': (1.2, 60, 1)})
        grain = n('TexNoise', {'Vector': turn, 'Scale': 1.6, 'Detail': 5})
        normal = bump(grain, .10 if finish == 'satin' else .04, .02, normal)
        roughness = n.math('ADD', n.math('MULTIPLY', grain, .16), roughness - .08)
    occlusion = n('AmbientOcclusion', {'Distance': .55}, out='AO', samples=8)
    shade = n.ramp(occlusion, [(.2, (.30, .13, .03)), (.8, (1.0, 1.0, 1.0))])
    base = n('MixRGB', {0: 1.0, 1: (*colour, 1), 2: shade}, blend_type='MULTIPLY')
    shader = n('BsdfPrincipled', {'Base Color': base, 'Metallic': 1.0, 'Roughness': roughness, 'Normal': normal})
    n('OutputMaterial', {'Surface': shader})
    return mat


def build():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.ops.preferences.addon_enable(module='io_curve_svg')
    bpy.ops.import_curve.svg(filepath=svg)
    curves = [o for o in bpy.data.objects if o.type == 'CURVE']
    canvas = next(o for o in curves if o.name.startswith('canvas'))
    corners = [canvas.matrix_world @ p.co for s in canvas.data.splines for p in s.bezier_points]
    left, bottom = min(c.x for c in corners), min(c.y for c in corners)
    factor = W / 100 / (max(c.x for c in corners) - left)
    fit = Matrix.Scale(factor, 4) @ Matrix.Translation((-left, -bottom, 0))
    curves.remove(canvas)
    bpy.data.objects.remove(canvas)
    for obj in curves:
        name = obj.name
        obj.data.transform(fit @ obj.matrix_world)
        obj.matrix_world = Matrix.Identity(4)
        low, thick, bevel = (v / 100 for v in lookup(PARTS, name))
        data = obj.data
        for spline in data.splines:  # scaling a curve also scales its bevel radius; undo that
            for point in (*spline.bezier_points, *spline.points):
                point.radius = 1
        data.dimensions, data.fill_mode = '2D', 'BOTH'
        data.bevel_depth, data.bevel_resolution, data.offset = bevel, 3, -bevel
        data.extrude = max(thick / 2 - bevel, .001)
        obj.location.z = low + thick / 2
        data.materials.clear()
        data.materials.append(material(name, name.split('.')[0].rsplit('-', 1)[1], lookup(TILT, name, (0, 0))))


def lights():
    """A softbox hangs over the card: flat metal seen head-on mirrors exactly what is above it."""
    bpy.ops.mesh.primitive_plane_add(size=1, location=(W / 200, H / 200, 6))
    box = bpy.context.object
    box.scale = (22, 27, 1)
    box.visible_camera = box.visible_shadow = False
    mat = bpy.data.materials.new('softbox')
    mat.node_tree.nodes.clear()
    n = Nodes(mat.node_tree)
    position = n('NewGeometry', out='Position')
    x, y = (n('SeparateXYZ', {0: position}, out=axis) for axis in 'XY')
    diagonal = n.math('ADD', n.math('MULTIPLY', x, .075), n.math('MULTIPLY', y, -.045))
    dark, mid, light, glint = (.27, .20, .10), (.66, .59, .41), (.98, .94, .80), (1.22, 1.24, 1.35)
    stops = [(0, mid), (.14, light), (.21, glint), (.28, light), (.40, mid), (.47, dark), (.53, mid),
             (.61, glint), (.67, light), (.78, mid), (.86, dark), (.93, light), (1, mid)]
    pattern = n.ramp(n.math('ADD', diagonal, .42), stops)
    n('OutputMaterial', {'Surface': n('Emission', {'Color': pattern, 'Strength': 1.0})})
    box.data.materials.append(mat)
    # Strips at the sides give the bevels their bright and dark edges.
    for name, place, size, power in [
        ('key', (-5, 20, 5), (2, 16), 1500), ('rim', (17, 9, 3), (1.5, 14), 800), ('low', (5, -6, 3), (14, 1.2), 600),
    ]:
        light = bpy.data.lights.new(name, 'AREA')
        light.shape, light.size, light.size_y, light.energy = 'RECTANGLE', *size, power
        light.color = (1, .93, .82)
        obj = bpy.data.objects.new(name, light)
        obj.location = place
        aim = Matrix.Translation((W / 200, H / 200, 0)).translation - obj.location
        obj.rotation_euler = aim.to_track_quat('-Z', 'Y').to_euler()
        bpy.context.collection.objects.link(obj)
    world = bpy.data.worlds.new('world')
    world.node_tree.nodes['Background'].inputs[0].default_value = (.07, .042, .015, 1)
    bpy.context.scene.world = world


def render():
    scene = bpy.context.scene
    camera = bpy.data.objects.new('camera', bpy.data.cameras.new('camera'))
    camera.data.type, camera.data.ortho_scale = 'ORTHO', H / 100
    camera.location = (W / 200, H / 200, 20)
    scene.collection.objects.link(camera)
    scene.camera = camera
    scene.render.engine = 'CYCLES'
    cycles = scene.cycles
    cycles.samples, cycles.use_denoising, cycles.max_bounces, cycles.seed = samples, True, 5, 1
    scene.render.resolution_x, scene.render.resolution_y = W, H
    scene.render.resolution_percentage = scale
    scene.render.film_transparent = True
    scene.view_settings.view_transform = 'Standard'
    scene.render.image_settings.file_format = 'PNG'
    scene.render.image_settings.color_mode = 'RGBA'
    scene.render.image_settings.compression = 100
    scene.render.filepath = out
    bpy.ops.render.render(write_still=True)


build()
lights()
render()

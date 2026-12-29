"""blender -b --factory-startup -P to_webp.py -- <out dir> <png ...>: lighter copies for the gallery."""
import os
import sys

import bpy

out, *files = sys.argv[sys.argv.index('--') + 1:]
scene = bpy.context.scene
scene.view_settings.view_transform = 'Standard'
settings = scene.render.image_settings
settings.file_format, settings.color_mode, settings.quality = 'WEBP', 'RGBA', 88
for path in files:
    image = bpy.data.images.load(path)
    image.save_render(os.path.join(out, os.path.splitext(os.path.basename(path))[0] + '.webp'), scene=scene)

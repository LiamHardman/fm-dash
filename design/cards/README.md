# Card artwork

The card backgrounds in `assets/cards` are modelled and rendered in Blender (made with 5.3).
Each has a `.webp` for the site and a lossless `.png` that is only used for PNG downloads.

The scripts need [Shapely](https://pypi.org/project/shapely/), installed with Blender's own Python:

```sh
<blender>/5.3/python/bin/python3.13 -m pip install --target /tmp/shapely shapely
mkdir -p design/cards/editions design/cards/gallery/img
blender -b --factory-startup -P design/cards/editions.py -- /tmp/shapely "$PWD/design/cards/editions" 100 28 totw-b
blender -b --factory-startup -P design/cards/to_webp.py -- "$PWD/design/cards/gallery/img" "$PWD"/design/cards/editions/*.png
node design/cards/build-gallery.mjs
```

Leave out `totw-b` to render all 42 options (about 20 minutes on 6 cores).

- `cardkit.py`: materials, lights and rendering. `crest.py`: the shared outline, panel and sunburst.
- `editions.py`: three options (a, b, c) for every edition.
- `gold_rare_variants.py`, `gold_rare_sunburst.py`, `render.py` + `gold-rare.svg`: earlier Gold Rare studies.

In use: bronze b (rare a), silver b (rare b), gold a (rare c), bargain c, wonderkid b, totw b, motm c,
hero c, tots a, toty c, icon b.

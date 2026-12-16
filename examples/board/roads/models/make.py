# The demo's models, made in Blender and written beside this file, a Blender unit a unit of the
# demo's world, each standing on the middle of its foot at the origin, the way a bridge runs
# its front view (-Y):
#   blender -b --python examples/board/roads/models/make.py
import os
import random

import bpy

HERE = os.path.dirname(os.path.abspath(__file__))


def export(name):
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name + ".glb"), export_format="GLB",
                              export_yup=True)


# a material painted from an image of rows of (r, g, b, a) bytes, the first row its top, read
# by its nearest pixel
def pictured(name, rows):
    h, w = len(rows), len(rows[0])
    img = bpy.data.images.new(name, w, h, alpha=True)
    flat = []
    for row in reversed(rows):
        for r, g, b, a in row:
            flat += [r / 255, g / 255, b / 255, a / 255]
    img.pixels = flat
    img.file_format = "PNG"
    img.pack()
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    shader = m.node_tree.nodes["Principled BSDF"]
    tex = m.node_tree.nodes.new("ShaderNodeTexImage")
    tex.image = img
    tex.interpolation = "Closest"
    m.node_tree.links.new(tex.outputs["Color"], shader.inputs["Base Color"])
    return m


# courses of dressed stone, each block its own tone, the joints darker: n pixels a side, a
# course every n / courses of them, the blocks of every other course set half a block along
def masonry(n=32, courses=4, blocks=2):
    rnd = random.Random(7)
    high, long = n // courses, n // blocks
    tones = [[rnd.uniform(0.9, 1.08) for _ in range(blocks)] for _ in range(courses)]
    rows = []
    for y in range(n):
        course = y // high
        row = []
        for x in range(n):
            along = (x + (long // 2 if course % 2 else 0)) % n
            joint = y % high == 0 or along % long == 0
            tone = 0.62 if joint else tones[course][along // long] * rnd.uniform(0.97, 1.03)
            row.append((min(int(150 * tone), 255), min(int(145 * tone), 255),
                        min(int(136 * tone), 255), 255))
        rows.append(row)
    return rows


# a block from low to high about the origin, wide along x and long along y, its sides laid with
# the picture every tile of them
def block(low, high, wide, long, mat, tile=2.0):
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, 0, (low + high) / 2))
    o = bpy.context.active_object
    o.scale = (wide, long, high - low)
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    o.data.materials.append(mat)
    uv = o.data.uv_layers.active or o.data.uv_layers.new()
    for poly in o.data.polygons:
        for li in poly.loop_indices:
            v = o.data.vertices[o.data.loops[li].vertex_index].co
            n = poly.normal
            if abs(n.z) > 0.5:
                uv.data[li].uv = (v.x / tile, v.y / tile)
            elif abs(n.x) > 0.5:
                uv.data[li].uv = (v.y / tile, (v.z + (low + high) / 2) / tile)
            else:
                uv.data[li].uv = (v.x / tile, (v.z + (low + high) / 2) / tile)
    return o


# a pier of dressed stone, 6 high as its body was: a footing, a shaft drawn in towards its top
# and a cap across the deck it carries
def pier():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    stone = pictured("stone", masonry())
    block(0, 0.8, 3.2, 3.2, stone)
    shaft = block(0.8, 5.3, 2.2, 2.2, stone)
    for v in shaft.data.vertices:
        if v.co.z > 0:
            v.co.x *= 0.82
            v.co.y *= 0.82
    block(5.3, 5.6, 2.4, 2.4, stone)
    block(5.6, 6.0, 4.4, 2.8, stone)
    export("pier")


pier()

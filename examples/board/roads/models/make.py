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


# planks laid across a deck, each its own tone, a dark gap between them: n pixels a side, a
# plank every n / planks of them along the picture's width
def planking(n=32, planks=8):
    rnd = random.Random(11)
    tones = [rnd.uniform(0.86, 1.1) for _ in range(planks)]
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            tone = 0.55 if x % (n // planks) == 0 else tones[x // (n // planks)]
            tone *= rnd.uniform(0.96, 1.04)
            row.append((min(int(122 * tone), 255), min(int(90 * tone), 255),
                        min(int(58 * tone), 255), 255))
        rows.append(row)
    return rows


# a plain material of one colour
def plain(name, r, g, b):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    m.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (r, g, b, 1)
    return m


# a stretch of a timber deck a cell long, 12 wide and half a unit thick, lying on its origin:
# planks across two beams, a railing of posts under a rail along either side
def deck():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    planks = pictured("planks", planking())
    timber = plain("timber", 0.07, 0.04, 0.02)
    top = block(0.3, 0.5, 12, 32, planks, tile=8.0)
    uv = top.data.uv_layers.active
    for poly in top.data.polygons:
        for li in poly.loop_indices:
            v = top.data.vertices[top.data.loops[li].vertex_index].co
            uv.data[li].uv = (v.y / 8.0, v.x / 8.0)
    for side in (-1, 1):
        beam = block(0, 0.3, 0.6, 32, timber)
        beam.location.x = side * 4.5
        for along in (-12, -4, 4, 12):
            post = block(0.5, 1.5, 0.3, 0.3, timber)
            post.location = (side * 5.8, along, post.location.z)
        for low in (0.95, 1.4):
            rail = block(low, low + 0.14, 0.16, 32, timber)
            rail.location.x = side * 5.8
    export("deck")


for make in (pier, deck):
    make()

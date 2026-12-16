# The demo's cabin, made in Blender and written beside this file, a Blender unit a metre,
# standing on the middle of its foot at the origin and looking out of the front view (-Y);
# the mill, the well and the fountain are look/models' own:
#   blender -b --python examples/board/buildings/models/make.py
import os

import bpy
import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))

STONE = (150, 146, 138)
FRAME = (238, 236, 228)
GLASS = (44, 56, 74)
SHUTTER = (46, 92, 66)
DOOR = (112, 64, 46)
TILE = (170, 84, 60)

# pixels a metre of a wall's picture
PX = 16


def linear(byte):
    c = byte / 255
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


def paint(name, rgb, rough=0.8):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    shader = m.node_tree.nodes["Principled BSDF"]
    shader.inputs["Base Color"].default_value = (linear(rgb[0]), linear(rgb[1]), linear(rgb[2]), 1)
    shader.inputs["Roughness"].default_value = rough
    return m


# a material painted from rows of (r, g, b, a) bytes, the first row its top, its alpha kept
def pictured(name, rows):
    h, w = len(rows), len(rows[0])
    img = bpy.data.images.new(name, w, h, alpha=True)
    img.pixels = (np.flipud(np.asarray(rows, dtype=np.float32)) / 255).ravel()
    img.file_format = "PNG"
    img.pack()
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nodes, links = m.node_tree.nodes, m.node_tree.links
    shader = nodes["Principled BSDF"]
    shader.inputs["Roughness"].default_value = 0.9
    tex = nodes.new("ShaderNodeTexImage")
    tex.image = img
    tex.interpolation = "Closest"
    links.new(tex.outputs["Color"], shader.inputs["Base Color"])
    links.new(tex.outputs["Alpha"], shader.inputs["Alpha"])
    return m


def shaped(name, points, faces, mat, uvs=None):
    mesh = bpy.data.meshes.new(name)
    mesh.from_pydata(points, [], faces)
    if uvs:
        layer = mesh.uv_layers.new(name="UVMap")
        for poly in mesh.polygons:
            for k, loop in enumerate(poly.loop_indices):
                layer.data[loop].uv = uvs[poly.index][k]
    mesh.materials.append(mat)
    o = bpy.data.objects.new(name, mesh)
    bpy.context.scene.collection.objects.link(o)
    return o


# a wall so long and tall, metres, as its picture: lime, white and clear in its alpha for the
# game to wash a colour of each cabin's own (model.Mesh.Marked), over a plinth of stone, and
# its windows between shutters at xs, a door in place of the one at door
def wall(long, tall, xs, door=None):
    w, h = round(long * PX), round(tall * PX)
    rows = np.zeros((h, w, 4), np.float32)
    rows[..., :3] = 255
    # weathered a little darker towards the ground
    rows[..., :3] *= np.linspace(1.0, 0.93, h, dtype=np.float32)[:, None, None]

    def fill(x0, x1, z0, z1, rgb):
        rows[h - round(z1 * PX):h - round(z0 * PX), round(x0 * PX):round(x1 * PX)] = (*rgb, 255)

    fill(0, long, 0, 0.35, STONE)
    for i, x in enumerate(xs):
        if i == door:
            fill(x - 0.6, x + 0.6, 0, 2.1, FRAME)
            fill(x - 0.5, x + 0.5, 0, 2.0, DOOR)
            continue
        fill(x - 0.85, x + 0.85, 0.95, 2.0, SHUTTER)
        fill(x - 0.5, x + 0.5, 0.9, 2.05, FRAME)
        fill(x - 0.4, x + 0.4, 1.0, 1.95, GLASS)
        fill(x - 0.03, x + 0.03, 1.0, 1.95, FRAME)
    return rows


def cabin():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over = 3.0, 2.2, 2.6, 1.3, 0.3
    # the front's picture over the other walls' on one image
    front = wall(2 * a, tall, (1.2, 3.0, 4.8), door=1)
    plain = wall(2 * a, tall, (1.5, 4.5))
    lime = pictured("lime", np.concatenate([front, plain]))
    side = b / a
    shaped("walls", [
        (-a, -b, 0), (a, -b, 0), (a, -b, tall), (-a, -b, tall),
        (a, b, 0), (-a, b, 0), (-a, b, tall), (a, b, tall),
        (a, -b, 0), (a, b, 0), (a, b, tall), (a, -b, tall),
        (-a, b, 0), (-a, -b, 0), (-a, -b, tall), (-a, b, tall),
    ], [(0, 1, 2, 3), (4, 5, 6, 7), (8, 9, 10, 11), (12, 13, 14, 15)], lime, uvs=[
        [(0, 0.5), (1, 0.5), (1, 1), (0, 1)],
        [(0, 0), (1, 0), (1, 0.5), (0, 0.5)],
        [(0, 0), (side, 0), (side, 0.5), (0, 0.5)],
        [(0, 0), (side, 0), (side, 0.5), (0, 0.5)],
    ])
    # hipped, its eaves out over the walls and a little under their tops
    A, B, eave, ridge, top = a + over, b + over, tall - 0.15, a - b, tall + rise
    shaped("roof", [
        (-A, -B, eave), (A, -B, eave), (A, B, eave), (-A, B, eave),
        (-ridge, 0, top), (ridge, 0, top),
    ], [(0, 1, 5, 4), (2, 3, 4, 5), (1, 2, 5), (3, 0, 4)], paint("tiles", TILE))
    x, y, low, high = 1.4, 0.7, tall + 0.3, tall + rise + 0.35
    c = 0.22
    shaped("chimney", [
        (x - c, y - c, low), (x + c, y - c, low), (x + c, y + c, low), (x - c, y + c, low),
        (x - c, y - c, high), (x + c, y - c, high), (x + c, y + c, high), (x - c, y + c, high),
    ], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7), (4, 5, 6, 7)],
        paint("chimney", (255, 255, 255), rough=0.9))
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, "cabin.glb"), export_format="GLB",
                              export_yup=True)


cabin()

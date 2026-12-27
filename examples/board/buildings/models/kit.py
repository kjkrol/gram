# The bays a building is assembled of along its outline (buildings.Kit), made in Blender and
# written beside this file, a Blender unit a metre: a bay WIDE along the wall and TALL, a
# storey, up it, its wall in the plane x = 0 with the outside towards +X, its width along Y
# about the origin, its foot on z = 0. A model heads along -Y and has its left towards +X:
#   blender -b --python examples/board/buildings/models/kit.py
import math
import os

import bpy

HERE = os.path.dirname(os.path.abspath(__file__))
WIDE, TALL = 3.2, 3.0
DEEP = 0.18


def linear(byte):
    c = byte / 255
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


class Bay:
    def __init__(self):
        bpy.ops.wm.read_factory_settings(use_empty=True)
        self.parts = {}
        self.paints = {}
        for name, rgb, rough in (("lime", (244, 241, 232), 0.9), ("stone", (104, 102, 104), 0.8),
                                 ("glass", (44, 54, 66), 0.3), ("wood", (236, 232, 220), 0.7),
                                 ("shutter", (52, 98, 70), 0.7), ("door", (44, 74, 58), 0.6)):
            m = bpy.data.materials.new(name)
            m.use_nodes = True
            shader = m.node_tree.nodes["Principled BSDF"]
            shader.inputs["Base Color"].default_value = (*(linear(c) for c in rgb), 1)
            shader.inputs["Roughness"].default_value = rough
            self.paints[name] = m

    # a rectangle of the wall's face from (y0, z0) to (y1, z1), x out of the wall
    def front(self, paint, y0, z0, y1, z1, x=0.0):
        self.quad(paint, [(x, y1, z0), (x, y0, z0), (x, y0, z1), (x, y1, z1)])

    def quad(self, paint, points):
        ps, fs = self.parts.setdefault(paint, ([], []))
        fs.append(tuple(range(len(ps), len(ps) + len(points))))
        ps.extend(points)

    # the wall round an opening from (y0, z0) to (y1, z1), from the bay's foot (low) up
    def wall(self, y0, z0, y1, z1, low=0.0):
        h = WIDE / 2
        self.front("lime", -h, low, y0, TALL)
        self.front("lime", y1, low, h, TALL)
        self.front("lime", y0, z1, y1, TALL)
        if z0 > low:
            self.front("lime", y0, low, y1, z0)

    # the opening's reveals back to what stands in it, and a frame of stone round it, band
    # wide and proud of the wall; no band under one reaching the floor
    def opening(self, y0, z0, y1, z1, band=0.14, proud=0.04, sill=True):
        for a, b in (((y0, z0), (y0, z1)), ((y0, z1), (y1, z1)), ((y1, z1), (y1, z0))):
            self.quad("stone", [(0, *a), (0, *b), (-DEEP, *b), (-DEEP, *a)])
        self.front("stone", y0 - band, z0, y0, z1 + band, proud)
        self.front("stone", y1, z0, y1 + band, z1 + band, proud)
        self.front("stone", y0, z1, y1, z1 + band, proud)
        if sill:
            self.quad("stone", [(0, y1, z0), (0, y0, z0), (-DEEP, y0, z0), (-DEEP, y1, z0)])
            self.front("stone", y0 - band, z0 - 0.1, y1 + band, z0, proud + 0.04)
            self.quad("stone", [(proud + 0.04, y1 + band, z0), (proud + 0.04, y0 - band, z0),
                                (0, y0 - band, z0), (0, y1 + band, z0)])

    # a window in the opening: its glass and the wood round and across it
    def window(self, y0, z0, y1, z1, bar=0.06):
        self.front("glass", y0, z0, y1, z1, -DEEP)
        x = -DEEP + 0.02
        mid = (y0 + y1) / 2
        self.front("wood", y0, z0, y0 + bar, z1, x)
        self.front("wood", y1 - bar, z0, y1, z1, x)
        self.front("wood", y0, z0, y1, z0 + bar, x)
        self.front("wood", y0, z1 - bar, y1, z1, x)
        self.front("wood", mid - bar / 2, z0, mid + bar / 2, z1, x)
        self.front("wood", y0, z0 + 0.62 * (z1 - z0), y1, z0 + 0.62 * (z1 - z0) + bar, x)

    # a band of stone along the wall's foot, proud of it
    def plinth(self, y0, y1, high=0.55, proud=0.03):
        self.front("stone", y0, 0, y1, high, proud)
        self.quad("stone", [(proud, y1, high), (proud, y0, high), (0, y0, high), (0, y1, high)])

    def export(self, name):
        for key, (ps, fs) in self.parts.items():
            mesh = bpy.data.meshes.new(key)
            mesh.from_pydata(ps, [], fs)
            mesh.materials.append(self.paints[key])
            o = bpy.data.objects.new(key, mesh)
            bpy.context.scene.collection.objects.link(o)
        bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name + ".glb"),
                                  export_format="GLB", export_yup=True)
        print("%s: %d faces" % (name, sum(len(fs) for _, fs in self.parts.values())))


# a storey's bay over the ground's: a window between its shutters folded back on the wall
def wall():
    b = Bay()
    y0, z0, y1, z1 = -0.55, 0.95, 0.55, 2.45
    b.wall(y0, z0, y1, z1)
    b.opening(y0, z0, y1, z1)
    b.window(y0, z0, y1, z1)
    for side in (-1, 1):
        a = side * (y1 + 0.16)
        b.front("shutter", min(a, a + side * 0.5), z0, max(a, a + side * 0.5), z1, 0.03)
    b.export("bay-wall")


# the ground storey's bay: a taller window over a plinth of stone
def ground():
    b = Bay()
    y0, z0, y1, z1 = -0.6, 0.85, 0.6, 2.5
    b.wall(y0, z0, y1, z1)
    b.opening(y0, z0, y1, z1)
    b.window(y0, z0, y1, z1)
    b.plinth(-WIDE / 2, WIDE / 2)
    b.export("bay-ground")


# the bay a door is in: its leaf of two wings under a light, in a frame of stone
def door():
    b = Bay()
    y0, y1, z1 = -0.7, 0.7, 2.6
    b.wall(y0, 0, y1, z1)
    b.opening(y0, 0, y1, z1, band=0.18, sill=False)
    leaf = 2.1
    b.front("door", y0, 0, y1, leaf, -DEEP + 0.04)
    b.front("wood", -0.02, 0, 0.02, leaf, -DEEP + 0.06)
    b.front("stone", y0, leaf, y1, leaf + 0.08, -DEEP + 0.06)
    b.front("glass", y0, leaf + 0.08, y1, z1, -DEEP)
    b.plinth(-WIDE / 2, y0 - 0.18)
    b.plinth(y1 + 0.18, WIDE / 2)
    b.export("bay-door")


for make in (wall, ground, door):
    make()

# The demo's cabin, its house of two rooms, its farmhouse of two storeys, its tower, its hut and
# its house of flats, made in Blender and written beside this file, a Blender unit a metre, each
# standing on the middle of its foot at the origin and looking out of the front view (-Y); the
# mill, the well and the fountain are look/models' own:
#   blender -b --python examples/board/buildings/models/make.py
import math
import os

import bpy
import numpy as np
from mathutils import Matrix

HERE = os.path.dirname(os.path.abspath(__file__))

STONE = (150, 146, 138)
FRAME = (238, 236, 228)
GLASS = (44, 56, 74)
SHUTTER = (46, 92, 66)
DOOR = (112, 64, 46)
TILE = (170, 84, 60)
PLASTER = (232, 226, 212)
BOARDS = (150, 112, 74)
CEILING = (236, 232, 222)
OAK = (96, 62, 38)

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


# polygons of any number of corners, each a list of points, as one object
def polygons(name, faces, mat, uv=None):
    points, idx = [], []
    for f in faces:
        idx.append(tuple(range(len(points), len(points) + len(f))))
        points += f
    return shaped(name, points, idx, mat, uvs=uv)


# a wall so long and tall, metres, as its picture `wide` metres wide: lime, white and clear in
# its alpha for the game to wash a colour of each house's own (model.Mesh.Marked), over a plinth
# of stone, and its windows between shutters at xs, a door in place of the one at door
def wall(long, tall, xs, door=None, wide=None):
    w, h = round((wide or long) * PX), round(tall * PX)
    rows = np.zeros((h, w, 4), np.float32)
    rows[..., :3] = 255
    # weathered a little darker towards the ground
    rows[..., :3] *= np.linspace(1.0, 0.93, h, dtype=np.float32)[:, None, None]

    def fill(x0, x1, z0, z1, rgb):
        rows[h - round(z1 * PX):h - round(z0 * PX), round(x0 * PX):round(x1 * PX)] = (*rgb, 255)

    fill(0, long, 0, 0.35, STONE)
    for i, x in enumerate(xs):
        if i == door:
            fill(x - 0.65, x + 0.65, 0, 2.1, FRAME)
            fill(x - 0.55, x + 0.55, 0, 2.0, DOOR)
            continue
        fill(x - 0.85, x + 0.85, 0.95, 2.0, SHUTTER)
        fill(x - 0.5, x + 0.5, 0.9, 2.05, FRAME)
        fill(x - 0.4, x + 0.4, 1.0, 1.95, GLASS)
        fill(x - 0.03, x + 0.03, 1.0, 1.95, FRAME)
    return rows


# the rectangles a wall so long and tall is left as about its holes, each (u0, u1, z0, z1)
def pierced(long, tall, holes):
    us = sorted({0, long, *(h[0] for h in holes), *(h[1] for h in holes)})
    zs = sorted({0, tall, *(h[2] for h in holes), *(h[3] for h in holes)})
    out = []
    for u0, u1 in zip(us, us[1:]):
        for z0, z1 in zip(zs, zs[1:]):
            u, z = (u0 + u1) / 2, (z0 + z1) / 2
            if not any(h[0] < u < h[1] and h[2] < z < h[3] for h in holes):
                out.append((u0, u1, z0, z1))
    return out


# the spans of u0 to u1 left about the gaps, each (g0, g1)
def apart(u0, u1, gaps):
    out = []
    for g0, g1 in sorted(gaps):
        if g1 <= u0 or g0 >= u1:
            continue
        if g0 > u0:
            out.append((u0, g0))
        u0 = g1
    if u0 < u1:
        out.append((u0, u1))
    return out


# a wall's window between its shutters at u, the windows' sill and head
WINDOWS = (1.0, 1.95)


def pane(u):
    return (u - 0.4, u + 0.4, *WINDOWS)


# a wall's door at u, 1.1 m wide and 2 m tall
def door(u):
    return (u - 0.55, u + 0.55, 0, 2.0)


# the faces of walls thick, each (corner, way, long, row, holes, gaps) a wall from its corner
# along its way, the row of its picture of the count an image wide metres wide holds, its holes
# and the spans along it a partition stands against inside: the outer faces with their uvs; the
# inner faces, cut where a partition stands and so each in a room alone; the reveals of the
# holes, their outer halves and, to be tied to the room each opens into (tied), their inner ones
# with the place just within the hole; their panes and the bottom of the walls, under all but a
# door, which closes them as a solid
def walled(walls, thick, tall, wide, count=3):
    f = {"outer": [], "uvs": [], "inner": [], "reveals": [], "within": [], "glass": [],
         "bottoms": [], "bottom_uvs": []}
    for (x, y), (ux, uy), long, row, holes, gaps in walls:
        # out of the wall: its way crossed with up
        nx, ny = uy, -ux

        def at(u, z, depth=0.0):
            return (x + ux * u - nx * depth, y + uy * u - ny * depth, z)

        for u0, u1, z0, z1 in pierced(long, tall, holes):
            f["outer"].append([at(u0, z0), at(u1, z0), at(u1, z1), at(u0, z1)])
            f["uvs"].append([(u / wide, row + z / tall / count)
                             for u, z in ((u0, z0), (u1, z0), (u1, z1), (u0, z1))])
            for v0, v1 in apart(max(u0, thick), min(u1, long - thick), gaps):
                f["inner"].append([at(v1, z0, thick), at(v0, z0, thick), at(v0, z1, thick),
                                   at(v1, z1, thick)])
        for u0, u1, z0, z1 in holes:
            within = []
            for d0, d1, out in ((0, thick / 2, f["reveals"]), (thick / 2, thick, within)):
                out += [
                    [at(u0, z0, d0), at(u1, z0, d0), at(u1, z0, d1), at(u0, z0, d1)],
                    [at(u1, z1, d0), at(u0, z1, d0), at(u0, z1, d1), at(u1, z1, d1)],
                    [at(u0, z1, d0), at(u0, z0, d0), at(u0, z0, d1), at(u0, z1, d1)],
                    [at(u1, z0, d0), at(u1, z1, d0), at(u1, z1, d1), at(u1, z0, d1)],
                ]
            if z0 > 0:
                f["glass"].append([at(u0, z0, thick / 2), at(u1, z0, thick / 2),
                                   at(u1, z1, thick / 2), at(u0, z1, thick / 2)])
                # the bar down its middle
                m, w, d = (u0 + u1) / 2, 0.03, thick / 2 - 0.02
                f["reveals"].append(
                    [at(m - w, z0, d), at(m + w, z0, d), at(m + w, z1, d), at(m - w, z1, d)])
                within.append([at(m + w, z0, d + 0.04), at(m - w, z0, d + 0.04),
                               at(m - w, z1, d + 0.04), at(m + w, z1, d + 0.04)])
            f["within"].append((at((u0 + u1) / 2, (z0 + z1) / 2, thick + 0.05), within))
        # its foot, facing down, to the next wall's at the corner, but under its doors
        doors = [(h[0], h[1]) for h in holes if h[2] <= 0]
        for u0, u1 in apart(0, long - thick, doors):
            f["bottoms"].append([at(u0, 0), at(u0, 0, thick), at(u1, 0, thick), at(u1, 0)])
            f["bottom_uvs"].append(clear_uv(wide, tall))
    return f


# where a face of a wall's picture is painted the lime alone: the last row's far end, clear
def clear_uv(wide, tall):
    u0, u1, v0, v1 = (wide - 0.6) / wide, (wide - 0.2) / wide, 2.2 / tall / 3, 2.5 / tall / 3
    return [(u0, v0), (u1, v0), (u1, v1), (u0, v1)]


# a cube empty a unit either side of at, half as large each way: a box of the model's plan
def cube(name, at, half):
    bpy.ops.object.empty_add(type="CUBE", location=at)
    o = bpy.context.active_object
    o.name = name
    o.scale = half
    return o


def lamp(name, at):
    bpy.ops.object.empty_add(location=at)
    bpy.context.active_object.name = name


# o hung on the cube of a room where it lies: lit as of that room wherever it lies (model.Plan)
def hang(o, room):
    bpy.context.view_layer.update()
    o.parent = room
    o.matrix_parent_inverse = room.matrix_world.inverted()
    return o


# faces of that name and paint, each (at, faces) tied to the room among rooms whose box holds
# the place at: an object a room, hung on its cube
def tied(name, items, mat, rooms):
    by = {}
    for at, faces in items:
        room = next(r for r in rooms if all(abs(at[k] - r.location[k]) <= r.scale[k]
                                            for k in range(3)))
        by.setdefault(room.name, (room, []))[1].extend(faces)
    for room, faces in by.values():
        if faces:
            hang(polygons(name, faces, mat), room)


# a door's leaf so wide, a metre and a tenth unless told, and two tall, hung by its left edge at
# at, in the middle of its wall's thickness
def leaf(at, wide=1.1):
    deep, high = 0.03, 2.0
    o = shaped("leaf", [
        (0, -deep, 0), (wide, -deep, 0), (wide, deep, 0), (0, deep, 0),
        (0, -deep, high), (wide, -deep, high), (wide, deep, high), (0, deep, high),
    ], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7), (4, 5, 6, 7)],
        paint("door", DOOR, rough=0.7))
    o.location = (at[0] - wide / 2, at[1], 0)
    return o


def chimney(x, y, low, high, mat):
    c = 0.22
    shaped("chimney", [
        (x - c, y - c, low), (x + c, y - c, low), (x + c, y + c, low), (x - c, y + c, low),
        (x - c, y - c, high), (x + c, y - c, high), (x + c, y + c, high), (x - c, y + c, high),
    ], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7), (4, 5, 6, 7)], mat)


def export(name):
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name + ".glb"), export_format="GLB",
                              export_yup=True)


# the cabin is as large as a cell of the demo's board, 8 m a side, its walls' outer faces on the
# cell's edges and its room the cell within them, its door in the middle of its front
def cabin():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick = 4.0, 4.0, 2.6, 2.2, 0.3, 0.25
    # the front's picture over the back's and the sides' on one image
    front = wall(2 * a, tall, (1.6, 4.0, 6.4), door=1)
    back = wall(2 * a, tall, (2.0, 6.0))
    gable = wall(2 * a, tall, (2.0, 6.0))
    lime = pictured("lime", np.concatenate([front, back, gable]))
    f = walled((
        ((-a, -b), (1, 0), 2 * a, 2 / 3, [pane(1.6), door(4.0), pane(6.4)], ()),
        ((a, b), (-1, 0), 2 * a, 1 / 3, [pane(2.0), pane(6.0)], ()),
        ((a, -b), (0, 1), 2 * b, 0.0, [pane(2.0), pane(6.0)], ()),
        ((-a, b), (0, -1), 2 * b, 0.0, [pane(2.0), pane(6.0)], ()),
    ), thick, tall, 2 * a)
    polygons("walls", f["outer"] + f["bottoms"], lime, uv=f["uvs"] + f["bottom_uvs"])
    plaster = paint("plaster", PLASTER, rough=0.95)
    polygons("inside", f["inner"], plaster)
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", f["reveals"], frame)
    # drawn where the cabin is seen plainly, open where it stands whole (Spec.Glass)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    A, B = a - thick, b - thick
    polygons("floor", [[(-A, -B, 0.03), (A, -B, 0.03), (A, B, 0.03), (-A, B, 0.03)]],
             paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", [[(-A, B, tall - 0.02), (A, B, tall - 0.02), (A, -B, tall - 0.02),
                          (-A, -B, tall - 0.02)]], paint("ceiling", CEILING, rough=0.95))
    leaf((0, -b + thick / 2))
    room = cube("room", (0, 0, tall / 2), (A, B, tall / 2 - 0.03))
    tied("reveals", f["within"], frame, [room])
    cube("door.front", (0, -b + thick / 2, 1.0), (0.55, thick / 2, 1.0))
    lamp("lamp", (0, 0, tall - 0.25))
    # a pyramid, its eaves out over the walls and a little under their tops
    A, B, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-A, -B, eave), (A, -B, eave), (A, B, eave), (-A, B, eave), (0, 0, top),
    ], [(0, 1, 4), (1, 2, 4), (2, 3, 4), (3, 0, 4)], paint("tiles", TILE))
    chimney(1.6, 1.0, tall + 0.3, tall + rise + 0.35, paint("chimney", (255, 255, 255), 0.9))
    export("cabin")


# the hut, 3.4 m by 4, two to a cell of the demo's board side by side: one room within its walls,
# its door in the middle of its front, a window in each other wall, a lamp, under a pyramid
def hut():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick = 1.7, 2.0, 2.4, 1.5, 0.25, 0.2
    # the front's picture over the back's and the sides' on one image as wide as a side
    front = wall(2 * a, tall, (a,), door=0, wide=2 * b)
    back = wall(2 * a, tall, (a,), wide=2 * b)
    side = wall(2 * b, tall, (b,))
    lime = pictured("lime", np.concatenate([front, back, side]))
    f = walled((
        ((-a, -b), (1, 0), 2 * a, 2 / 3, [door(a)], ()),
        ((a, b), (-1, 0), 2 * a, 1 / 3, [pane(a)], ()),
        ((a, -b), (0, 1), 2 * b, 0.0, [pane(b)], ()),
        ((-a, b), (0, -1), 2 * b, 0.0, [pane(b)], ()),
    ), thick, tall, 2 * b)
    polygons("walls", f["outer"] + f["bottoms"], lime, uv=f["uvs"] + f["bottom_uvs"])
    polygons("inside", f["inner"], paint("plaster", PLASTER, rough=0.95))
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", f["reveals"], frame)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    A, B = a - thick, b - thick
    polygons("floor", [[(-A, -B, 0.03), (A, -B, 0.03), (A, B, 0.03), (-A, B, 0.03)]],
             paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", [[(-A, B, tall - 0.02), (A, B, tall - 0.02), (A, -B, tall - 0.02),
                          (-A, -B, tall - 0.02)]], paint("ceiling", CEILING, rough=0.95))
    leaf((0, -b + thick / 2))
    room = cube("room", (0, 0, tall / 2), (A, B, tall / 2 - 0.03))
    tied("reveals", f["within"], frame, [room])
    cube("door.front", (0, -b + thick / 2, 1.0), (0.55, thick / 2, 1.0))
    lamp("lamp", (0, 0, tall - 0.25))
    A, B, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-A, -B, eave), (A, -B, eave), (A, B, eave), (-A, B, eave), (0, 0, top),
    ], [(0, 1, 4), (1, 2, 4), (2, 3, 4), (3, 0, 4)], paint("tiles", TILE))
    export("hut")


# the house of two rooms on two cells of the board side by side, 16 m by 8: its walls' outer
# faces on the cells' edges, a partition a tenth of a metre thick on the edge between them with
# a doorway in its middle, its door in the middle of the front of the west room's cell, a lamp
# in each room, under a gabled roof running along it with a chimney on its ridge
def lodge():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick, half = 8.0, 4.0, 2.6, 2.4, 0.3, 0.25, 0.05
    # the front, the back and an end on one image as wide as the front
    front = wall(2 * a, tall, (1.6, 4.0, 6.4, 10.0, 14.0), door=1)
    back = wall(2 * a, tall, (2.0, 6.0, 10.0, 14.0))
    end = wall(2 * b, tall, (2.0, 6.0), wide=2 * a)
    lime = pictured("lime", np.concatenate([front, back, end]))
    # the partition stands against the front and the back at their middles
    gap = ((a - half, a + half),)
    f = walled((
        ((-a, -b), (1, 0), 2 * a, 2 / 3,
         [pane(1.6), door(4.0), pane(6.4), pane(10.0), pane(14.0)], gap),
        ((a, b), (-1, 0), 2 * a, 1 / 3, [pane(2.0), pane(6.0), pane(10.0), pane(14.0)], gap),
        ((a, -b), (0, 1), 2 * b, 0.0, [pane(2.0), pane(6.0)], ()),
        ((-a, b), (0, -1), 2 * b, 0.0, [pane(2.0), pane(6.0)], ()),
    ), thick, tall, 2 * a)
    # the gables over the ends, under the roof, painted the lime alone
    over_b = tall - 0.15 + (rise + 0.15) * over / (b + over)
    gables, gable_uvs = [], []
    for x in (-a, a):
        ys = (-b, b) if x > 0 else (b, -b)
        gables.append([(x, ys[0], tall), (x, ys[1], tall), (x, ys[1], over_b), (x, 0, tall + rise),
                       (x, ys[0], over_b)])
        u0, u1 = (2 * b + 1) / (2 * a), (2 * a - 1) / (2 * a)
        gable_uvs.append([(u0, 0.2), (u1, 0.2), (u1, 0.25), ((u0 + u1) / 2, 0.3), (u0, 0.25)])
    polygons("walls", f["outer"] + f["bottoms"] + gables, lime,
             uv=f["uvs"] + f["bottom_uvs"] + gable_uvs)
    # the partition: its faces either side, each in its room, about its doorway, the doorway's
    # reveals split down the middle so each half lies in a room, and its foot
    A, B = a - thick, b - thick
    way, wide, high = 0.0, 1.2, 2.0
    inner, reveals = list(f["inner"]), list(f["reveals"])
    for u0, u1, z0, z1 in pierced(2 * B, tall, [(B + way - wide / 2, B + way + wide / 2, 0, high)]):
        y0, y1 = -B + u0, -B + u1
        inner.append([(-half, y1, z0), (-half, y0, z0), (-half, y0, z1), (-half, y1, z1)])
        inner.append([(half, y0, z0), (half, y1, z0), (half, y1, z1), (half, y0, z1)])
    y0, y1 = way - wide / 2, way + wide / 2
    for x0, x1 in ((-half, 0), (0, half)):
        reveals += [
            [(x0, y0, 0), (x1, y0, 0), (x1, y0, high), (x0, y0, high)],
            [(x1, y1, 0), (x0, y1, 0), (x0, y1, high), (x1, y1, high)],
            [(x0, y1, high), (x1, y1, high), (x1, y0, high), (x0, y0, high)],
        ]
    feet, feet_uvs = [], []
    for v0, v1 in ((-B, y0), (y1, B)):
        feet.append([(-half, v0, 0), (-half, v1, 0), (half, v1, 0), (half, v0, 0)])
        feet_uvs.append(clear_uv(2 * a, tall))
    plaster = paint("plaster", PLASTER, rough=0.95)
    polygons("inside", inner, plaster)
    polygons("partition", feet, lime, uv=feet_uvs)
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", reveals, frame)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    # a room's floor and ceiling each to the partition's middle, so each lies in its room
    floors, ceilings = [], []
    for x0, x1 in ((-A, 0), (0, A)):
        floors.append([(x0, -B, 0.03), (x1, -B, 0.03), (x1, B, 0.03), (x0, B, 0.03)])
        ceilings.append([(x0, B, tall - 0.02), (x1, B, tall - 0.02), (x1, -B, tall - 0.02),
                         (x0, -B, tall - 0.02)])
    polygons("floor", floors, paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", ceilings, paint("ceiling", CEILING, rough=0.95))
    leaf((-a + 4.0, -b + thick / 2))
    rooms = []
    for name, x0, x1 in (("room.west", -A, -half), ("room.east", half, A)):
        rooms.append(cube(name, ((x0 + x1) / 2, 0, tall / 2), ((x1 - x0) / 2, B, tall / 2 - 0.03)))
        lamp("lamp." + name[5:], ((x0 + x1) / 2, 0, tall - 0.25))
    tied("reveals", f["within"], frame, rooms)
    cube("door.front", (-a + 4.0, -b + thick / 2, 1.0), (0.55, thick / 2, 1.0))
    cube("door.between", (0, way, 1.0), (half, wide / 2, 1.0))
    # two slopes from the eaves over the front and the back to the ridge, out past the gables
    X, Y, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-X, -Y, eave), (X, -Y, eave), (X, 0, top), (-X, 0, top),
        (X, Y, eave), (-X, Y, eave),
    ], [(0, 1, 2, 3), (4, 5, 3, 2)], paint("tiles", TILE))
    chimney(4.0, 0.0, tall + 1.2, top + 0.55, paint("chimney", (255, 255, 255), 0.9))
    export("lodge")


# a wall of storeys so long and tall, metres, as its picture `wide` metres wide: lime over a plinth
# of stone as wall's, each storey's windows between shutters at its xs over its floor, a door in
# place of the ground floor's at door
def storeys_wall(long, tall, storeys, door=None, wide=None):
    w, h = round((wide or long) * PX), round(tall * PX)
    rows = np.zeros((h, w, 4), np.float32)
    rows[..., :3] = 255
    rows[..., :3] *= np.linspace(1.0, 0.93, h, dtype=np.float32)[:, None, None]

    def fill(x0, x1, z0, z1, rgb):
        rows[h - round(z1 * PX):h - round(z0 * PX), round(x0 * PX):round(x1 * PX)] = (*rgb, 255)

    fill(0, long, 0, 0.35, STONE)
    for k, (floor, xs) in enumerate(storeys):
        for i, x in enumerate(xs):
            if k == 0 and i == door:
                fill(x - 0.65, x + 0.65, 0, 2.1, FRAME)
                fill(x - 0.55, x + 0.55, 0, 2.0, DOOR)
                continue
            fill(x - 0.85, x + 0.85, floor + 0.95, floor + 2.0, SHUTTER)
            fill(x - 0.5, x + 0.5, floor + 0.9, floor + 2.05, FRAME)
            fill(x - 0.4, x + 0.4, floor + 1.0, floor + 1.95, GLASS)
            fill(x - 0.03, x + 0.03, floor + 1.0, floor + 1.95, FRAME)
    return rows


def pane_at(u, floor):
    return (u - 0.4, u + 0.4, floor + WINDOWS[0], floor + WINDOWS[1])


# walled's faces of walls of storeys, their inner faces standing within the storeys' bands alone
# (z0, z1), so each lies in its room, the floors between them hiding the rest
def storeys_walled(walls, thick, tall, wide, bands, count=3):
    f = walled(walls, thick, tall, wide, count)
    inner = []
    for face in f["inner"]:
        z0, z1 = face[0][2], face[2][2]
        for b0, b1 in bands:
            lo, hi = max(z0, b0), min(z1, b1)
            if hi - lo > 1e-6:
                inner.append([(p[0], p[1], lo if p[2] == z0 else hi) for p in face])
    f["inner"] = inner
    return f


# the polygon p of (x, y) wound counter-clockwise seen from above
def ccw(p):
    n = len(p)
    area = sum(p[i][0] * p[(i + 1) % n][1] - p[(i + 1) % n][0] * p[i][1] for i in range(n))
    return p if area > 0 else p[::-1]


# the faces of a solid over the polygon p from z0 up to z1: its top and its sides
def prism(p, z0, z1):
    p = ccw(p)
    faces = [[(x, y, z1) for x, y in p]]
    for i in range(len(p)):
        a, b = p[i], p[(i + 1) % len(p)]
        faces.append([(a[0], a[1], z0), (b[0], b[1], z0), (b[0], b[1], z1), (a[0], a[1], z1)])
    return faces


# the rectangle from x0, y0 to x1, y1 at z, facing up or down
def flat(x0, y0, x1, y1, z, up=True):
    face = [(x0, y0, z), (x1, y0, z), (x1, y1, z), (x0, y1, z)]
    return face if up else face[::-1]


# a bar th wide and deep from (a, za) to (b, zb), its middle on that line: a rail
def bar(a, za, b, zb, th, deep=None):
    deep = deep or th
    dx, dy = b[0] - a[0], b[1] - a[1]
    l = (dx * dx + dy * dy) ** 0.5
    nx, ny = -dy / l * th / 2, dx / l * th / 2
    ring = [(-1, -1), (1, -1), (1, 1), (-1, 1)]

    def corner(p, z, k):
        sx, sz = ring[k]
        return (p[0] + sx * nx, p[1] + sx * ny, z + sz * deep / 2)

    faces = []
    for k in range(4):
        j = (k + 1) % 4
        faces.append([corner(a, za, k), corner(b, zb, k), corner(b, zb, j), corner(a, za, j)])
    faces.append([corner(a, za, k) for k in (3, 2, 1, 0)])
    faces.append([corner(b, zb, k) for k in range(4)])
    return faces


# a post th square at p from z0 up to z1
def post(p, z0, z1, th):
    x, y, h = p[0], p[1], th / 2
    return prism([(x - h, y - h), (x + h, y - h), (x + h, y + h), (x - h, y + h)], z0, z1)


# a flight's line from its foot through where it turns to its head, wide wide: where along it a
# place lies and the band it covers between two places along it, its turns' squares swept by
# winders round their inner corners (cell.Stair)
class Line:
    def __init__(self, points, wide):
        self.p, self.half = points, wide / 2
        self.u, self.start = [], [0.0]
        for a, b in zip(points, points[1:]):
            l = ((b[0] - a[0]) ** 2 + (b[1] - a[1]) ** 2) ** 0.5
            self.u.append(((b[0] - a[0]) / l, (b[1] - a[1]) / l))
            self.start.append(self.start[-1] + l)
        self.length = self.start[-1]

    def at(self, leg, s):
        a, u = self.p[leg], self.u[leg]
        return (a[0] + u[0] * (s - self.start[leg]), a[1] + u[1] * (s - self.start[leg]))

    # the zones along it: ("leg", j, from, to) and ("turn", k, from, to)
    def zones(self):
        h, out = self.half, []
        legs = len(self.u)
        for j in range(legs):
            lo = self.start[j] + (h if j > 0 else 0)
            hi = self.start[j + 1] - (h if j < legs - 1 else 0)
            out.append(("leg", j, lo, hi))
            if j < legs - 1:
                k = j + 1
                out.append(("turn", k, self.start[k] - h, self.start[k] + h))
        return out

    # the polygons covering the band from s0 to s1 along it
    def band(self, s0, s1):
        h, polys = self.half, []
        for kind, j, lo, hi in self.zones():
            a, b = max(s0, lo), min(s1, hi)
            if b - a <= 1e-6:
                continue
            if kind == "leg":
                n = (-self.u[j][1], self.u[j][0])
                pa, pb = self.at(j, a), self.at(j, b)
                polys.append([(pa[0] - n[0] * h, pa[1] - n[1] * h),
                              (pb[0] - n[0] * h, pb[1] - n[1] * h),
                              (pb[0] + n[0] * h, pb[1] + n[1] * h),
                              (pa[0] + n[0] * h, pa[1] + n[1] * h)])
                continue
            i, o = self.u[j - 1], self.u[j]
            c = self.p[j]
            inner = (c[0] - i[0] * h + o[0] * h, c[1] - i[1] * h + o[1] * h)

            def hit(t):
                c, s = math.cos(t), math.sin(t)
                d = (-o[0] * c + i[0] * s, -o[1] * c + i[1] * s)
                r = min(2 * h / max(c, 1e-9), 2 * h / max(s, 1e-9))
                return (inner[0] + d[0] * r, inner[1] + d[1] * r)

            ta = (a - lo) / (2 * h) * math.pi / 2
            tb = (b - lo) / (2 * h) * math.pi / 2
            poly = [inner, hit(ta)]
            if ta < math.pi / 4 < tb:
                poly.append(hit(math.pi / 4))
            poly.append(hit(tb))
            polys.append(poly)
        return polys

    # the place on its side a share of half its width off its line, at s along it, by the leg or
    # the turn s lies in; side 1 its left
    def beside(self, s, side, share=1.0):
        for kind, j, lo, hi in self.zones():
            if lo - 1e-6 <= s <= hi + 1e-6 and kind == "leg":
                n = (-self.u[j][1], self.u[j][0])
                p = self.at(j, s)
                off = self.half * side * share
                return (p[0] + n[0] * off, p[1] + n[1] * off)
        return None


# the treads of a flight of n risers along line from z0 to z1, solid from z0, each tread its
# riser's height over the last, the line through the middle of each, the last at z1 its head's
# half, and the risers and sides under them; and its rails: a handrail a metre over the nosings
# on each of its sides free (+1 its left, -1 its right), its posts a metre apart, a newel at its
# foot and at each turn's inner corner, all as thick as a figure's arm
def flight(line, n, z0, z1, free):
    t, r = line.length / n, (z1 - z0) / n
    treads, risers, rails = [], [], []
    for k in range(1, n + 1):
        a, b = k * t - t / 2, min(k * t + t / 2, line.length)
        for poly in line.band(a, b):
            top, *sides = prism(poly, z0, z0 + k * r)
            treads.append(top)
            risers += sides
    up = lambda s: z0 + (z1 - z0) * s / line.length
    arm, high = 0.07, 0.95
    for side in free:
        inset = 1 - arm / line.half
        legs = [z for z in line.zones() if z[0] == "leg"]
        for kind, j, lo, hi in legs:
            a, b = line.beside(lo + 1e-4, side, inset), line.beside(hi - 1e-4, side, inset)
            rails += bar(a, up(lo) + high, b, up(hi) + high, arm, 0.05)
            m = max(1, round((hi - lo) / 0.9))
            for q in range(m + 1):
                s = lo + (hi - lo) * q / m
                p = line.beside(min(max(s, lo + 1e-4), hi - 1e-4), side, inset)
                floor = z0 + math.floor(s / t + 0.5) * r
                rails += post(p, floor, up(s) + high, 0.045 if 0 < q < m else 0.08)
    return treads, risers, rails


# a balustrade a metre over a floor at z along the points, posts a metre apart, as thick as an arm
def balustrade(points, z):
    faces = []
    for a, b in zip(points, points[1:]):
        faces += bar(a, z + 0.95, b, z + 0.95, 0.07, 0.05)
        faces += bar(a, z + 0.1, b, z + 0.1, 0.04, 0.04)
        l = ((b[0] - a[0]) ** 2 + (b[1] - a[1]) ** 2) ** 0.5
        m = max(1, round(l / 0.9))
        for q in range(m + 1):
            p = (a[0] + (b[0] - a[0]) * q / m, a[1] + (b[1] - a[1]) * q / m)
            faces += post(p, z, z + 0.95, 0.045 if 0 < q < m else 0.08)
    return faces


# the rectangles of the rectangle x0, y0 to x1, y1 left about the holes, each (x0, y0, x1, y1)
def holed(x0, y0, x1, y1, holes):
    xs = sorted({x0, x1, *(h[0] for h in holes), *(h[2] for h in holes)})
    ys = sorted({y0, y1, *(h[1] for h in holes), *(h[3] for h in holes)})
    out = []
    for a, b in zip(xs, xs[1:]):
        for c, d in zip(ys, ys[1:]):
            if a < x0 or b > x1 or c < y0 or d > y1:
                continue
            x, y = (a + b) / 2, (c + d) / 2
            if not any(h[0] < x < h[2] and h[1] < y < h[3] for h in holes):
                out.append((a, c, b, d))
    return out


# a floor between two storeys over the rooms, each (x0, y0, x1, y1), open over the holes, each a
# box (x0, y0, x1, y1): the boards of the one over it at top, the ceiling of the one under it at
# low, and the sides of each hole between them where its edge lies within a room
def storey_floor(rooms, holes, low, top):
    boards, ceilings, edges = [], [], []
    for x0, y0, x1, y1 in rooms:
        for a, c, b, d in holed(x0, y0, x1, y1, holes):
            boards.append(flat(a, c, b, d, top))
            ceilings.append(flat(a, c, b, d, low, up=False))
    cuts = sorted({c for h in holes for c in h})
    inside = lambda x, y, boxes: any(b[0] < x < b[2] and b[1] < y < b[3] for b in boxes)
    for h in holes:
        for (ax, ay), (bx, by) in (((h[0], h[1]), (h[2], h[1])), ((h[2], h[1]), (h[2], h[3])),
                                   ((h[2], h[3]), (h[0], h[3])), ((h[0], h[3]), (h[0], h[1]))):
            # in pieces between where the other holes' edges cross it, each with the floor
            # beside it, out of the hole, within a room and over no other hole
            dx, dy = bx - ax, by - ay
            l = abs(dx) + abs(dy)
            ts = sorted({0.0, 1.0, *((c - ax) / dx for c in cuts if dx and 0 < (c - ax) / dx < 1),
                         *((c - ay) / dy for c in cuts if dy and 0 < (c - ay) / dy < 1)})
            for t0, t1 in zip(ts, ts[1:]):
                p = (ax + dx * t0, ay + dy * t0)
                q = (ax + dx * t1, ay + dy * t1)
                m = ((p[0] + q[0]) / 2 + dy / l * 1e-3, (p[1] + q[1]) / 2 - dx / l * 1e-3)
                if not inside(*m, rooms) or inside(*m, holes):
                    continue
                # facing into the hole: its ring runs counter-clockwise
                edges.append([(p[0], p[1], low), (p[0], p[1], top), (q[0], q[1], top),
                              (q[0], q[1], low)])
    return boards, ceilings, edges


# a farmhouse of two storeys on two cells of the board side by side, 16 m by 8: two rooms a
# storey either side of a partition with a doorway in its middle, the ground floor's 2.6 m high,
# the upper one's from 2.93 to 5.1, a lamp in each room, its door in the middle of the front of
# the west room's cell; a straight flight 1.1 m wide in the east room along its back wall, from
# 1.5 m east of the partition to 6 m, railed on its free side, a balustrade round the hole it
# leaves upstairs; under a gabled roof running along it with a chimney on its ridge
def farmhouse():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick, half = 8.0, 4.0, 5.4, 2.6, 0.3, 0.25, 0.05
    ceil0, floor1, ceil1 = 2.6, 2.93, 5.1
    up = floor1
    front = storeys_wall(2 * a, tall, ((0, (1.6, 4.0, 6.4, 10.0, 14.0)),
                                       (up, (2.0, 6.0, 10.0, 14.0))), door=1)
    back = storeys_wall(2 * a, tall, ((0, (10.0, 14.0)), (up, (2.0, 6.0, 10.0, 14.0))))
    end = storeys_wall(2 * b, tall, ((0, (2.0, 6.0)), (up, (4.0,))), wide=2 * a)
    lime = pictured("lime", np.concatenate([front, back, end]))
    gap = ((a - half, a + half),)
    f = storeys_walled((
        ((-a, -b), (1, 0), 2 * a, 2 / 3,
         [pane(1.6), door(4.0), pane(6.4), pane(10.0), pane(14.0)] +
         [pane_at(x, up) for x in (2.0, 6.0, 10.0, 14.0)], gap),
        ((a, b), (-1, 0), 2 * a, 1 / 3,
         [pane(10.0), pane(14.0)] + [pane_at(x, up) for x in (2.0, 6.0, 10.0, 14.0)], gap),
        ((a, -b), (0, 1), 2 * b, 0.0, [pane(2.0), pane(6.0), pane_at(4.0, up)], ()),
        ((-a, b), (0, -1), 2 * b, 0.0, [pane(2.0), pane(6.0), pane_at(4.0, up)], ()),
    ), thick, tall, 2 * a, ((0, ceil0), (floor1 - 0.03, ceil1)))
    over_b = tall - 0.15 + (rise + 0.15) * over / (b + over)
    gables, gable_uvs = [], []
    for x in (-a, a):
        ys = (-b, b) if x > 0 else (b, -b)
        gables.append([(x, ys[0], tall), (x, ys[1], tall), (x, ys[1], over_b), (x, 0, tall + rise),
                       (x, ys[0], over_b)])
        u0, u1 = (2 * b + 1) / (2 * a), (2 * a - 1) / (2 * a)
        gable_uvs.append([(u0, 0.2), (u1, 0.2), (u1, 0.25), ((u0 + u1) / 2, 0.3), (u0, 0.25)])
    polygons("walls", f["outer"] + f["bottoms"] + gables, lime,
             uv=f["uvs"] + f["bottom_uvs"] + gable_uvs)
    A, B = a - thick, b - thick
    wide, high = 1.2, 2.0
    inner, reveals, feet, feet_uvs = list(f["inner"]), list(f["reveals"]), [], []
    # the partition each storey: its faces either side, each in its room, about its doorway in
    # the middle, the doorway's reveals split down the middle, its foot
    y0, y1 = -wide / 2, wide / 2
    for z0, z1 in ((0, ceil0), (floor1 - 0.03, ceil1)):
        for u0, u1, v0, v1 in pierced(2 * B, z1 - z0, [(B - wide / 2, B + wide / 2, 0, high)]):
            ya, yb = -B + u0, -B + u1
            inner.append([(-half, yb, z0 + v0), (-half, ya, z0 + v0), (-half, ya, z0 + v1),
                          (-half, yb, z0 + v1)])
            inner.append([(half, ya, z0 + v0), (half, yb, z0 + v0), (half, yb, z0 + v1),
                          (half, ya, z0 + v1)])
        for x0, x1 in ((-half, 0), (0, half)):
            reveals += [
                [(x0, y0, z0), (x1, y0, z0), (x1, y0, z0 + high), (x0, y0, z0 + high)],
                [(x1, y1, z0), (x0, y1, z0), (x0, y1, z0 + high), (x1, y1, z0 + high)],
                [(x0, y1, z0 + high), (x1, y1, z0 + high), (x1, y0, z0 + high),
                 (x0, y0, z0 + high)],
            ]
        for v0, v1 in ((-B, y0), (y1, B)):
            feet.append([(-half, v0, z0), (-half, v1, z0), (half, v1, z0), (half, v0, z0)])
            feet_uvs.append(clear_uv(2 * a, tall))
    plaster = paint("plaster", PLASTER, rough=0.95)
    polygons("inside", inner, plaster)
    polygons("partition", feet, lime, uv=feet_uvs)
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", reveals, frame)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    # the flight, its line 0.55 m off the back wall's inner face, and the hole it leaves
    wide_flight = 1.1
    line = Line([(1.5, B - wide_flight / 2), (6.0, B - wide_flight / 2)], wide_flight)
    hole = (1.5, B - wide_flight, 6.0, B)
    rooms = [(-A, -B, -half, B), (half, -B, A, B)]
    boards0 = [flat(x0, y0, x1, y1, 0.03) for x0, y0, x1, y1 in rooms]
    boards1, ceilings0, edges = storey_floor(rooms, [hole], ceil0 - 0.02, floor1)
    ceilings1 = [flat(x0, y0, x1, y1, ceil1 - 0.02, up=False) for x0, y0, x1, y1 in rooms]
    polygons("floor", boards0 + boards1, paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", ceilings0 + ceilings1, paint("ceiling", CEILING, rough=0.95))
    leaf((-a + 4.0, -b + thick / 2))
    cubes = {}
    for side, x0, x1 in (("west", -A, -half), ("east", half, A)):
        x = (x0 + x1) / 2
        cubes[side, 0] = cube("room.%s.ground" % side, (x, 0, ceil0 / 2),
                              ((x1 - x0) / 2, B, ceil0 / 2 - 0.03))
        cubes[side, 1] = cube("room.%s.upper" % side, (x, 0, (floor1 + ceil1 - 0.03) / 2),
                              ((x1 - x0) / 2, B, (ceil1 - 0.03 - floor1) / 2))
        lamp("lamp.%s.ground" % side, (x, 0, ceil0 - 0.25))
        lamp("lamp.%s.upper" % side, (x, 0, ceil1 - 0.25))
    tied("reveals", f["within"], frame, list(cubes.values()))
    # the flight is of the room it climbs from, the sides of its hole of the one over it
    hang(polygons("slab", edges, plaster), cubes["east", 1])
    treads, risers, rails = flight(line, 16, 0, floor1, free=(-1,))
    rail = paint("rail", DOOR, rough=0.6)
    hang(polygons("treads", treads, paint("treads", OAK, rough=0.7)), cubes["east", 0])
    hang(polygons("risers", risers, paint("risers", FRAME, rough=0.9)), cubes["east", 0])
    hang(polygons("rails", rails, rail), cubes["east", 0])
    hang(polygons("balustrade", balustrade([(hole[0] - 0.04, hole[3]),
                                            (hole[0] - 0.04, hole[1] - 0.04),
                                            (hole[2], hole[1] - 0.04)], floor1), rail),
         cubes["east", 1])
    cube("door.front", (-a + 4.0, -b + thick / 2, 1.0), (0.55, thick / 2, 1.0))
    cube("door.between", (0, 0, high / 2), (half, wide / 2, high / 2))
    cube("door.upper", (0, 0, floor1 + high / 2), (half, wide / 2, high / 2))
    cube("stairs", ((1.5 + 6.0) / 2, B - wide_flight / 2, floor1 / 2),
         ((6.0 - 1.5) / 2, wide_flight / 2, floor1 / 2))
    X, Y, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-X, -Y, eave), (X, -Y, eave), (X, 0, top), (-X, 0, top),
        (X, Y, eave), (-X, Y, eave),
    ], [(0, 1, 2, 3), (4, 5, 3, 2)], paint("tiles", TILE))
    chimney(-4.0, 0.0, tall + 1.2, top + 0.55, paint("chimney", (255, 255, 255), 0.9))
    export("farmhouse")


# a tower of two storeys on a cell of the board, 8 m a side, its walls of 0.6 m: its ground room
# 3.7 m high, its upper one from 4.03 to 6.8, too high a storey for a straight flight within it,
# so a flight 1.1 m wide climbs along its back wall, turns a quarter by winders in the corner
# and on along its east wall, railed on its inner side, a balustrade round the hole it leaves
# upstairs; a lamp a room, its door in the middle of its front, under a pyramid
def tower():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick = 4.0, 4.0, 7.1, 3.0, 0.3, 0.6
    ceil0, floor1, ceil1 = 3.7, 4.03, 6.8
    up = floor1
    front = storeys_wall(2 * a, tall, ((0, (4.0, 6.0)), (up, (2.0, 6.0))), door=0)
    back = storeys_wall(2 * a, tall, ((0, ()), (up, (2.0, 6.0))))
    side = storeys_wall(2 * b, tall, ((0, (4.0,)), (up, (4.0,))))
    east = storeys_wall(2 * b, tall, ((0, (2.0,)), (up, (4.0,))))
    lime = pictured("lime", np.concatenate([front, back, side, east]))
    f = storeys_walled((
        ((-a, -b), (1, 0), 2 * a, 3 / 4, [door(4.0), pane(6.0), pane_at(2.0, up),
                                        pane_at(6.0, up)], ()),
        ((a, b), (-1, 0), 2 * a, 2 / 4, [pane_at(2.0, up), pane_at(6.0, up)], ()),
        ((-a, b), (0, -1), 2 * b, 1 / 4, [pane(4.0), pane_at(4.0, up)], ()),
        ((a, -b), (0, 1), 2 * b, 0.0, [pane(2.0), pane_at(4.0, up)], ()),
    ), thick, tall, 2 * a, ((0, ceil0), (floor1 - 0.03, ceil1)), count=4)
    polygons("walls", f["outer"] + f["bottoms"], lime, uv=f["uvs"] + f["bottom_uvs"])
    plaster = paint("plaster", PLASTER, rough=0.95)
    polygons("inside", f["inner"], plaster)
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", f["reveals"], frame)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    A, B = a - thick, b - thick
    w = 1.1
    corner = (A - w / 2, B - w / 2)
    line = Line([(-0.2, corner[1]), corner, (corner[0], 0.1)], w)
    holes = [(-0.2, B - w, A, B), (A - w, 0.1, A, B - w)]
    rooms = [(-A, -B, A, B)]
    boards1, ceilings0, edges = storey_floor(rooms, holes, ceil0 - 0.02, floor1)
    polygons("floor", [flat(-A, -B, A, B, 0.03)] + boards1, paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", ceilings0 + [flat(-A, -B, A, B, ceil1 - 0.02, up=False)],
             paint("ceiling", CEILING, rough=0.95))
    leaf((0, -b + thick / 2))
    ground = cube("room.ground", (0, 0, ceil0 / 2), (A, B, ceil0 / 2 - 0.03))
    upper = cube("room.upper", (0, 0, (floor1 + ceil1 - 0.03) / 2),
                 (A, B, (ceil1 - 0.03 - floor1) / 2))
    tied("reveals", f["within"], frame, [ground, upper])
    # the flight is of the room it climbs from, the sides of its hole of the one over it
    hang(polygons("slab", edges, plaster), upper)
    treads, risers, rails = flight(line, 22, 0, floor1, free=(-1,))
    rail = paint("rail", DOOR, rough=0.6)
    hang(polygons("treads", treads, paint("treads", OAK, rough=0.7)), ground)
    hang(polygons("risers", risers, paint("risers", STONE, rough=0.9)), ground)
    hang(polygons("rails", rails, rail), ground)
    hang(polygons("balustrade", balustrade([(-0.24, B), (-0.24, B - w - 0.04),
                                            (A - w - 0.04, B - w - 0.04),
                                            (A - w - 0.04, 0.1)], floor1), rail), upper)
    lamp("lamp.ground", (0, 0, ceil0 - 0.25))
    lamp("lamp.upper", (0, 0, ceil1 - 0.25))
    cube("door.front", (0, -b + thick / 2, 1.0), (0.55, thick / 2, 1.0))
    # the flight's first leg its cube, the turn and its head points hung on it
    run = corner[0] + w / 2 - (-0.2)
    leg = cube("stairs", (-0.2 + run / 2, corner[1], floor1 / 2), (run / 2, w / 2, floor1 / 2))
    for name, at in (("point.1", corner), ("point.2", (corner[0], 0.1))):
        bpy.ops.object.empty_add(location=(at[0], at[1], floor1))
        o = bpy.context.active_object
        o.name = name
        o.parent = leg
        bpy.context.view_layer.update()
        o.matrix_world = Matrix.Translation((at[0], at[1], floor1))
    X, Y, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-X, -Y, eave), (X, -Y, eave), (X, Y, eave), (-X, Y, eave), (0, 0, top),
    ], [(0, 1, 4), (1, 2, 4), (2, 3, 4), (3, 0, 4)], paint("tiles", TILE))
    export("tower")


# a partition thick from (x0, y0) to (x1, y1), along x or y, of storeys each (z0, z1, at) its
# band and where its doorway 0.9 m wide and 2 m tall lies along it: its faces either side, each
# in the room on its side, cut on its side split, -1 or 1, about the partitions of that thickness
# meeting it at splits along it, its doorways' reveals and its foot
def partition(x0, y0, x1, y1, thick, storeys, split=0, splits=()):
    along_x = y0 == y1
    long = abs(x1 - x0) if along_x else abs(y1 - y0)
    start = min(x0, x1) if along_x else min(y0, y1)
    h = thick / 2

    def at(u, side, z):
        if along_x:
            return (start + u, y0 + side * h, z)
        return (x0 + side * h, start + u, z)

    faces, reveals, feet = [], [], []
    for z0, z1, mid in storeys:
        d0, d1 = mid - 0.45 - start, mid + 0.45 - start
        for r0, r1, v0, v1 in pierced(long, z1 - z0, [(d0, d1, 0, 2.0)]):
            for side in (-1, 1):
                cuts = [(c - start - h, c - start + h) for c in splits] if side == split else []
                for u0, u1 in apart(r0, r1, cuts):
                    face = [at(u0, side, z0 + v0), at(u1, side, z0 + v0),
                            at(u1, side, z0 + v1), at(u0, side, z0 + v1)]
                    # each facing out of the partition into the room on its side
                    faces.append(face if (side < 0) == along_x else face[::-1])
        jambs = [[at(d0, -1, z0), at(d0, 1, z0), at(d0, 1, z0 + 2.0), at(d0, -1, z0 + 2.0)],
                 [at(d1, 1, z0), at(d1, -1, z0), at(d1, -1, z0 + 2.0), at(d1, 1, z0 + 2.0)]]
        head = [at(d0, 1, z0 + 2.0), at(d1, 1, z0 + 2.0), at(d1, -1, z0 + 2.0),
                at(d0, -1, z0 + 2.0)]
        reveals += [j if along_x else j[::-1] for j in jambs] + [head if along_x else head[::-1]]
        for u0, u1 in ((0, d0), (d1, long)):
            foot = [at(u0, 1, z0), at(u1, 1, z0), at(u1, -1, z0), at(u0, -1, z0)]
            feet.append(foot if along_x else foot[::-1])
    return faces, reveals, feet


# a house of flats 14 by 10 m, two storeys 2.9 m apart, its walls of 0.3 m: on each storey a
# stair hall 2.6 m wide in its middle, entered by its door in the middle of the front, and a
# flat of two rooms either side of it, front and back, doorways 0.9 m wide between them where
# its plan says, upstairs elsewhere than below; in the hall's back a stair of two flights 1.2 m
# wide over a landing, up north along the west side of the hall onto the landing against the back
# wall and back south to the upper floor, railed along the well between them, a balustrade round
# the hole it leaves upstairs; a lamp in each of its ten rooms, under a gabled roof
def flats():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    a, b, tall, rise, over, thick = 7.0, 5.0, 5.8, 2.5, 0.3, 0.3
    ceil0, floor1, ceil1 = 2.6, 2.9, 5.5
    up = floor1
    door9 = lambda u: (u - 0.45, u + 0.45, 0, 2.0)
    front = storeys_wall(2 * a, tall, ((0, (2.5, 7.0, 11.5)), (up, (2.5, 7.0, 11.5))), door=1)
    back = storeys_wall(2 * a, tall, ((0, (2.5, 11.5)), (up, (2.5, 7.0, 11.5))))
    end = storeys_wall(2 * b, tall, ((0, (2.5, 7.5)), (up, (2.5, 7.5))), wide=2 * a)
    lime = pictured("lime", np.concatenate([front, back, end]))
    # the partitions against the walls inside: the hall's either side, the flats' across
    hall_gaps = ((a - 1.36 - 0.06, a - 1.36 + 0.06), (a + 1.36 - 0.06, a + 1.36 + 0.06))
    end_gaps = ((b - 0.06, b + 0.06),)
    f = storeys_walled((
        ((-a, -b), (1, 0), 2 * a, 2 / 3,
         [pane(2.5), door9(7.0), pane(11.5)] + [pane_at(x, up) for x in (2.5, 7.0, 11.5)],
         hall_gaps),
        ((a, b), (-1, 0), 2 * a, 1 / 3,
         [pane(2.5), pane(11.5)] + [pane_at(x, up) for x in (2.5, 7.0, 11.5)], hall_gaps),
        ((a, -b), (0, 1), 2 * b, 0.0,
         [pane(2.5), pane(7.5), pane_at(2.5, up), pane_at(7.5, up)], end_gaps),
        ((-a, b), (0, -1), 2 * b, 0.0,
         [pane(2.5), pane(7.5), pane_at(2.5, up), pane_at(7.5, up)], end_gaps),
    ), thick, tall, 2 * a, ((0, ceil0), (floor1 - 0.03, ceil1)))
    over_b = tall - 0.15 + (rise + 0.15) * over / (b + over)
    gables, gable_uvs = [], []
    for x in (-a, a):
        ys = (-b, b) if x > 0 else (b, -b)
        gables.append([(x, ys[0], tall), (x, ys[1], tall), (x, ys[1], over_b), (x, 0, tall + rise),
                       (x, ys[0], over_b)])
        u0, u1 = (2 * b + 1) / (2 * a), (2 * a - 1) / (2 * a)
        gable_uvs.append([(u0, 0.2), (u1, 0.2), (u1, 0.25), ((u0 + u1) / 2, 0.3), (u0, 0.25)])
    polygons("walls", f["outer"] + f["bottoms"] + gables, lime,
             uv=f["uvs"] + f["bottom_uvs"] + gable_uvs)
    A, B, H, P = a - thick, b - thick, 1.30, 1.42
    # the rooms, (name, x0, y0, x1, y1): the hall, and the flats' front and back rooms
    rooms = [("hall", -H, -B, H, B), ("west.front", -A, -B, -P, -0.06),
             ("west.back", -A, 0.06, -P, B), ("east.front", P, -B, A, -0.06),
             ("east.back", P, 0.06, A, B)]
    inner, reveals, feet, feet_uvs = list(f["inner"]), list(f["reveals"]), [], []
    for wall, storeys, split in (
            ((-1.36, -B, -1.36, B), ((0, ceil0, -2.5), (floor1 - 0.03, ceil1, -3.6)), -1),
            ((1.36, -B, 1.36, B), ((0, ceil0, -2.5), (floor1 - 0.03, ceil1, -3.6)), 1),
            ((-A, 0, -P, 0), ((0, ceil0, -4.0), (floor1 - 0.03, ceil1, -5.2)), 0),
            ((P, 0, A, 0), ((0, ceil0, 4.0), (floor1 - 0.03, ceil1, 5.2)), 0)):
        # the hall's partitions cut on the flats' side about the partitions between their rooms
        faces, rev, foot = partition(*wall, 0.12, storeys, split, (0,) if split else ())
        inner += faces
        reveals += rev
        feet += foot
        feet_uvs += [clear_uv(2 * a, tall)] * len(foot)
    plaster = paint("plaster", PLASTER, rough=0.95)
    polygons("inside", inner, plaster)
    polygons("partition", feet, lime, uv=feet_uvs)
    frame = paint("frame", FRAME, rough=0.9)
    polygons("reveals", reveals, frame)
    polygons("panes", f["glass"], paint("glass", GLASS, rough=0.2))
    # the hole the stair leaves upstairs: the hall's back from the flights' feet to the wall
    hole = (-H, 1.1, H, B)
    boxes = [(x0, y0, x1, y1) for _, x0, y0, x1, y1 in rooms]
    boards0 = [flat(x0, y0, x1, y1, 0.03) for x0, y0, x1, y1 in boxes]
    boards1, ceilings0, edges = storey_floor(boxes, [hole], ceil0 - 0.02, floor1)
    ceilings1 = [flat(x0, y0, x1, y1, ceil1 - 0.02, up=False) for x0, y0, x1, y1 in boxes]
    polygons("floor", boards0 + boards1, paint("boards", BOARDS, rough=0.85))
    polygons("ceiling", ceilings0 + ceilings1, paint("ceiling", CEILING, rough=0.95))
    leaf((0, -b + thick / 2), wide=0.9)
    cubes = {}
    for name, x0, y0, x1, y1 in rooms:
        x, y = (x0 + x1) / 2, (y0 + y1) / 2
        cubes[name, 0] = cube("room.%s.ground" % name, (x, y, ceil0 / 2),
                              ((x1 - x0) / 2, (y1 - y0) / 2, ceil0 / 2 - 0.03))
        cubes[name, 1] = cube("room.%s.upper" % name, (x, y, (floor1 + ceil1 - 0.03) / 2),
                              ((x1 - x0) / 2, (y1 - y0) / 2, (ceil1 - 0.03 - floor1) / 2))
        lamp("lamp.%s.ground" % name, (x, y - 2.0 if name == "hall" else y, ceil0 - 0.25))
        lamp("lamp.%s.upper" % name, (x, y - 2.0 if name == "hall" else y, ceil1 - 0.25))
    tied("reveals", f["within"], frame, list(cubes.values()))
    # the stair is of the hall it climbs from, the sides of its hole of the hall over it: two
    # flights of nine risers, the landing at half the storey solid down to the floor, and the
    # second flight on a solid block
    mid, w = floor1 / 2, 1.2
    hall0, hall1 = cubes["hall", 0], cubes["hall", 1]
    hang(polygons("slab", edges, plaster), hall1)
    treads0, risers0, rails0 = flight(Line([(-0.65, 1.1), (-0.65, B - w)], w), 9, 0, mid,
                                      free=(-1,))
    treads1, risers1, rails1 = flight(Line([(0.65, B - w), (0.65, 1.1)], w), 9, mid, floor1,
                                      free=(-1,))
    landing = prism([(-H, B - w), (H, B - w), (H, B), (-H, B)], 0, mid)
    under = prism([(0.05, 1.1), (1.25, 1.1), (1.25, B - w), (0.05, B - w)], 0, mid)[1:]
    rail = paint("rail", DOOR, rough=0.6)
    hang(polygons("treads", treads0 + treads1 + landing[:1], paint("treads", OAK, rough=0.7)),
         hall0)
    hang(polygons("risers", risers0 + risers1 + landing[1:] + under,
                  paint("risers", FRAME, rough=0.9)), hall0)
    hang(polygons("rails", rails0 + rails1, rail), hall0)
    hang(polygons("balustrade", balustrade([(-H, 1.06), (-0.01, 1.06)], floor1), rail), hall1)
    cube("door.front", (0, -b + thick / 2, 1.0), (0.45, thick / 2, 1.0))
    for name, at, half in (
            ("door.west", (-1.36, -2.5, 1.0), (0.06, 0.45, 1.0)),
            ("door.east", (1.36, -2.5, 1.0), (0.06, 0.45, 1.0)),
            ("door.west.rooms", (-4.0, 0, 1.0), (0.45, 0.06, 1.0)),
            ("door.east.rooms", (4.0, 0, 1.0), (0.45, 0.06, 1.0)),
            ("door.west.upper", (-1.36, -3.6, floor1 + 1.0), (0.06, 0.45, 1.0)),
            ("door.east.upper", (1.36, -3.6, floor1 + 1.0), (0.06, 0.45, 1.0)),
            ("door.west.rooms.upper", (-5.2, 0, floor1 + 1.0), (0.45, 0.06, 1.0)),
            ("door.east.rooms.upper", (5.2, 0, floor1 + 1.0), (0.45, 0.06, 1.0))):
        cube(name, at, half)
    # the first flight's leg its cube, climbing along its x north; the landing's two turns and
    # the head points hung on it, the turns named so
    leg = cube("stairs", (-0.65, (1.1 + B) / 2, floor1 / 2), ((B - 1.1) / 2, w / 2, floor1 / 2))
    leg.rotation_euler = (0, 0, math.pi / 2)
    for name, at in (("1.landing", (-0.65, B - w / 2)), ("2.landing", (0.65, B - w / 2)),
                     ("3", (0.65, 1.1))):
        bpy.ops.object.empty_add(location=(at[0], at[1], floor1))
        o = bpy.context.active_object
        o.name = name
        o.parent = leg
        bpy.context.view_layer.update()
        o.matrix_world = Matrix.Translation((at[0], at[1], floor1))
    X, Y, eave, top = a + over, b + over, tall - 0.15, tall + rise
    shaped("roof", [
        (-X, -Y, eave), (X, -Y, eave), (X, 0, top), (-X, 0, top),
        (X, Y, eave), (-X, Y, eave),
    ], [(0, 1, 2, 3), (4, 5, 3, 2)], paint("tiles", TILE))
    chimney(-3.0, 0.0, tall + 1.0, top + 0.55, paint("chimney", (255, 255, 255), 0.9))
    chimney(3.0, 0.0, tall + 1.0, top + 0.55, paint("chimney", (255, 255, 255), 0.9))
    export("flats")


cabin()
lodge()
farmhouse()
tower()
hut()
flats()

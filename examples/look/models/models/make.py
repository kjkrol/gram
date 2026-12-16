# The demo's models, made in Blender and written beside this file, a Blender unit a metre, each
# standing on the middle of its foot at the origin and looking out of the front view (-Y):
#   blender -b --python examples/look/models/models/make.py
import math
import os
import random

import bmesh
import bpy
import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))


def linear(byte):
    c = byte / 255
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


def clear():
    bpy.ops.wm.read_factory_settings(use_empty=True)


# the clips' tracks muted, so the file stands as it was modelled and not as its last clip starts;
# in parts, a .gltf with its data and its images beside it, where parts says
def export(name, parts=False):
    for o in bpy.data.objects:
        if o.animation_data:
            for track in o.animation_data.nla_tracks:
                track.mute = True
    bpy.context.scene.frame_set(1)
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name + (".gltf" if parts else ".glb")),
                              export_format="GLTF_SEPARATE" if parts else "GLB",
                              export_yup=True, export_vertex_color="ACTIVE",
                              export_animation_mode="ACTIONS", export_frame_range=False)


# the frames a second the clips are keyed at
FPS = 24


# what was made since the objects before hangs on the bone of that name, whole
def hang(bone, before):
    for o in bpy.data.objects:
        if o.type == "MESH" and o not in before and not o.vertex_groups:
            o.vertex_groups.new(name=bone).add(range(len(o.data.vertices)), 1.0, "REPLACE")


# the scene's meshes joined into one on a skeleton of bones, each (name, head, tail, parent or
# None), its bones' own x the world's or its other way, so a swing about it is a swing ahead
def rigged(name, bones):
    meshes = [o for o in bpy.data.objects if o.type == "MESH"]
    for o in meshes:
        o.select_set(True)
    bpy.context.view_layer.objects.active = meshes[0]
    bpy.ops.object.transform_apply(location=True, rotation=True, scale=True)
    bpy.ops.object.join()
    body = bpy.context.active_object
    body.name = name
    bpy.ops.object.armature_add(location=(0, 0, 0))
    arm = bpy.context.active_object
    arm.name = name + " bones"
    bpy.ops.object.mode_set(mode="EDIT")
    made = arm.data.edit_bones
    made.remove(made[0])
    for bone, head, tail, parent in bones:
        b = made.new(bone)
        b.head, b.tail = head, tail
        b.align_roll((0, -1, 0))
        if parent:
            b.parent = made[parent]
    bpy.ops.object.mode_set(mode="OBJECT")
    body.parent = arm
    body.modifiers.new("bones", "ARMATURE").object = arm
    for b in arm.pose.bones:
        b.rotation_mode = "XYZ"
    return arm


# a clip of that name on the skeleton arm: keys of {bone: [(seconds, (x, y, z) degrees)]},
# kept beside its other clips
def clip(arm, name, keys):
    if not arm.animation_data:
        arm.animation_data_create()
    action = bpy.data.actions.new(name)
    arm.animation_data.action = action
    for bone, turns in keys.items():
        b = arm.pose.bones[bone] if arm.type == "ARMATURE" else arm
        for at, turn in turns:
            b.rotation_euler = [math.radians(t) for t in turn]
            b.keyframe_insert("rotation_euler", frame=1 + round(at * FPS))
    for curve in fcurves(action):
        for k in curve.keyframe_points:
            k.interpolation = "LINEAR"
    track = arm.animation_data.nla_tracks.new()
    track.name = name
    track.strips.new(name, 1, action)
    arm.animation_data.action = None
    for bone in keys:
        b = arm.pose.bones[bone] if arm.type == "ARMATURE" else arm
        b.rotation_euler = (0, 0, 0)


# what was made since the objects before, joined into one thing that turns about at
def turning(name, before, at):
    made = [o for o in bpy.data.objects if o.type == "MESH" and o not in before]
    bpy.ops.object.select_all(action="DESELECT")
    for o in made:
        o.select_set(True)
    bpy.context.view_layer.objects.active = made[0]
    bpy.ops.object.transform_apply(location=True, rotation=True, scale=True)
    bpy.ops.object.join()
    o = bpy.context.active_object
    o.name = name
    bpy.context.scene.cursor.location = at
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    return o


def fcurves(action):
    if hasattr(action, "fcurves") and len(action.fcurves):
        return list(action.fcurves)
    out = []
    for layer in action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                out += list(bag.fcurves)
    return out


# a paint of one colour: as rough as that, 1 matt, and of metal by that share
def paint(name, rgb, glows=False, rough=0.5, metal=0.0):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    shader = m.node_tree.nodes["Principled BSDF"]
    colour = (linear(rgb[0]), linear(rgb[1]), linear(rgb[2]), 1)
    shader.inputs["Base Color"].default_value = colour
    shader.inputs["Roughness"].default_value = rough
    shader.inputs["Metallic"].default_value = metal
    if glows:
        shader.inputs["Emission Color"].default_value = colour
        shader.inputs["Emission Strength"].default_value = 1.0
    return m


# an image of rows of (r, g, b, a) bytes, the first row its top, kept in the file
def image(name, rows, data=False):
    h, w = len(rows), len(rows[0])
    img = bpy.data.images.new(name, w, h, alpha=True)
    flat = (np.flipud(np.asarray(rows, dtype=np.float32)) / 255).ravel()
    if data:
        img.colorspace_settings.name = "Non-Color"
    img.pixels = flat
    img.file_format = "PNG"
    img.pack()
    return img


# a material painted from an image of rows of (r, g, b, a) bytes, the first row its top, read
# by its nearest pixel; cut out where its alpha is clear if cut says. Its ways out are bent by
# the normal map bumps, rows alike; it glows with its image if glows says; rough as paint's;
# read blended between its pixels if blended says
def pictured(name, rows, cut=False, bumps=None, glows=False, rough=0.5, blended=False):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nodes, links = m.node_tree.nodes, m.node_tree.links
    shader = nodes["Principled BSDF"]
    shader.inputs["Roughness"].default_value = rough
    tex = nodes.new("ShaderNodeTexImage")
    tex.image = image(name, rows)
    tex.interpolation = "Linear" if blended else "Closest"
    links.new(tex.outputs["Color"], shader.inputs["Base Color"])
    if cut:
        links.new(tex.outputs["Alpha"], shader.inputs["Alpha"])
    if glows:
        links.new(tex.outputs["Color"], shader.inputs["Emission Color"])
        shader.inputs["Emission Strength"].default_value = 1.0
    if bumps:
        bent = nodes.new("ShaderNodeTexImage")
        bent.image = image(name + "-bumps", bumps, data=True)
        bent.interpolation = "Closest"
        normal = nodes.new("ShaderNodeNormalMap")
        links.new(bent.outputs["Color"], normal.inputs["Color"])
        links.new(normal.outputs["Normal"], shader.inputs["Normal"])
    return m


# o painted round: its image so many turns about its own upright and so many rises from its
# foot to its top, each face within the image whole, as a model of several images must be
# painted: one over the image's edge is laid back inside it. Aligned, the image begins at o's
# first point, so the sides of a post as many as a multiple of its turns each end on an edge
def wrapped(o, turns=1, rises=1, aligned=False):
    mesh = o.data
    layer = mesh.uv_layers.active or mesh.uv_layers.new(name="UVMap")
    low = min(v.co.z for v in mesh.vertices)
    high = max(v.co.z for v in mesh.vertices)
    first = mesh.vertices[0].co
    zero = math.atan2(first.y, first.x) if aligned else -math.pi
    for poly in mesh.polygons:
        us = []
        for loop in poly.loop_indices:
            v = mesh.vertices[mesh.loops[loop].vertex_index].co
            u = (math.atan2(v.y, v.x) - zero) / (2 * math.pi) % 1
            us.append(0 if u > 1 - 1e-6 else u)
        over = max(us) - min(us) > 0.5
        at = []
        for loop, u in zip(poly.loop_indices, us):
            v = mesh.vertices[mesh.loops[loop].vertex_index].co
            if over and u < 0.5:
                u += 1
            at.append((u * turns, (v.z - low) / max(high - low, 1e-6) * rises))
        # an end of a post, which runs all the way round, takes the image once
        wide = max(max(p[0] for p in at) - min(p[0] for p in at), 1)
        at = [(p[0] / wide, p[1]) for p in at]
        off = []
        for k in range(2):
            base = math.floor(min(p[k] for p in at) + 1e-6)
            off.append(-base - max(max(p[k] for p in at) - base - 1, 0))
        for loop, p in zip(poly.loop_indices, at):
            layer.data[loop].uv = (p[0] + off[0], p[1] + off[1])
    return o


def done(mat, turn=None):
    o = bpy.context.active_object
    if turn:
        o.rotation_euler = turn
    o.data.materials.append(mat)
    return o


def box(at, size, mat, turn=None):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at)
    bpy.context.active_object.scale = size
    return done(mat, turn)


# the meshes made since those before joined into one object of that name, its origin at at
def joined(name, before, at=(0, 0, 0)):
    made = [o for o in bpy.data.objects if o.type == "MESH" and o not in before]
    bpy.ops.object.select_all(action="DESELECT")
    for o in made:
        o.select_set(True)
    bpy.context.view_layer.objects.active = made[0]
    bpy.ops.object.transform_apply(location=True, rotation=True, scale=True)
    bpy.ops.object.join()
    o = bpy.context.active_object
    o.name = name
    bpy.context.scene.cursor.location = at
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    return o


# o hung on the object on, where it lies
def hung(o, on):
    bpy.context.view_layer.update()
    o.parent = on
    o.matrix_parent_inverse = on.matrix_world.inverted()
    return o


# a point the model rests on the ground by: of the model whole on its root, the tip a part
# hung on the model comes down on, about its own origin, on that part
def rest(name, at, on):
    bpy.ops.object.empty_add(location=at)
    o = bpy.context.active_object
    o.name = "rest." + name
    return hung(o, on)


# a round post from the height low to high about (x, y), its radius foot below and tip above
def post(x, y, low, high, foot, tip, mat, sides=10):
    bpy.ops.mesh.primitive_cone_add(vertices=sides, radius1=foot, radius2=tip,
                                    depth=high - low, location=(x, y, (low + high) / 2))
    return done(mat)


# a round bar along a line, lying or leaning
def bar(at, long, radius, mat, turn, sides=8, tip=None):
    bpy.ops.mesh.primitive_cone_add(vertices=sides, radius1=radius,
                                    radius2=radius if tip is None else tip, depth=long,
                                    location=at)
    return done(mat, turn)


def ball(at, radius, mat, squash=(1, 1, 1), detail=2, smooth=True):
    bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=detail, radius=radius, location=at)
    o = done(mat)
    o.scale = squash
    if smooth:
        bpy.ops.object.shade_smooth()
    return o


# a globe of many faces, smooth, where a ball is a few
def globe(at, radius, mat, squash=(1, 1, 1), segments=48, rings=24):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=segments, ring_count=rings, radius=radius,
                                         location=at)
    o = done(mat)
    o.scale = squash
    bpy.ops.object.shade_smooth()
    return o


# a ring lying level about (0, 0) at the height z, round in its section, smooth
def ring(z, radius, thick, mat, segments=64, sides=16):
    bpy.ops.mesh.primitive_torus_add(major_radius=radius, minor_radius=thick,
                                     major_segments=segments, minor_segments=sides,
                                     location=(0, 0, z))
    o = done(mat)
    bpy.ops.object.shade_smooth()
    return o


# every face of the box o painted from the whole of its image
def faced(o):
    corners = [(0, 0), (1, 0), (1, 1), (0, 1)]
    uv = o.data.uv_layers.active.data
    for poly in o.data.polygons:
        for k, loop in enumerate(poly.loop_indices):
            uv[loop].uv = corners[k % 4]
    return o


# o's points moved about by as much, the same every run
def rough(o, by, seed):
    rng = random.Random(seed)
    for v in o.data.vertices:
        v.co.x += rng.uniform(-by, by)
        v.co.y += rng.uniform(-by, by)
        v.co.z += rng.uniform(-by, by)
    return o


# o's corners shaded by tone(point, way out) of the point of o each is at, 0 dark to 1 its paint
def toned(o, tone):
    mesh = o.data
    attr = mesh.color_attributes.new(name="Col", type="FLOAT_COLOR", domain="CORNER")
    mesh.color_attributes.active_color = attr
    for poly in mesh.polygons:
        for loop in poly.loop_indices:
            v = mesh.vertices[mesh.loops[loop].vertex_index]
            t = max(0.0, min(1.0, tone(v.co, v.normal)))
            attr.data[loop].color = (t, t, t, 1)
    return o


# a mesh of points and faces of its own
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
    bpy.context.view_layer.objects.active = o
    return o


QUARTER = math.pi / 2

SKIN = (232, 190, 150)
COAT = (196, 62, 54)
TROUSERS = (58, 70, 110)
LEATHER = (104, 72, 46)
FELT = (70, 86, 60)
IRON = (52, 56, 60)
GLOW = (255, 226, 160)
STONE = (150, 146, 138)
WATER = (40, 70, 96)
TIMBER = (132, 96, 62)
DARK_TIMBER = (92, 66, 44)
TILE = (170, 84, 60)
HAY = (214, 186, 96)
BARK = (96, 72, 50)
OAK_LEAF = (92, 150, 62)
PINE_BARK = (104, 72, 52)
PINE_NEEDLE = (62, 122, 78)
ROCK = (158, 156, 150)
PAINTED = (226, 214, 180)
BRONZE = (176, 124, 62)


# dressed stones in courses with mortar between them, meeting side to side: their picture and
# the normal map of their faces standing out of their joints
def masonry(n=64, courses=4):
    rng = random.Random(5)
    tall = n // courses
    high = [[0.0] * n for _ in range(n)]
    tone = [[0.5] * n for _ in range(n)]
    for c in range(courses):
        x = rng.randrange(tall)
        start = x
        while x < start + n:
            wide = min(rng.choice([tall, tall * 5 // 4, tall * 3 // 2]), start + n - x)
            if start + n - x - wide < tall // 2:
                wide = start + n - x
            shade = rng.uniform(0.74, 1.0)
            lean = rng.uniform(-0.15, 0.15)
            for dy in range(1, tall):
                for dx in range(1, wide):
                    edge = min(dx, wide - dx, dy, tall - dy)
                    px, py = (x + dx) % n, c * tall + dy
                    high[py][px] = min(1.0, edge / 2.5) + lean * (dx / wide - 0.5)
                    tone[py][px] = shade * rng.uniform(0.94, 1.04)
            x += wide
    picture, bumps = [], []
    for y in range(n):
        row, bent = [], []
        for x in range(n):
            row.append((*[min(int(v * tone[y][x]), 255) for v in STONE], 255))
            # up its image a normal map's green; the stones stand 2 pixels out
            across = (high[y][(x + 1) % n] - high[y][(x - 1) % n]) * 1.0
            up = (high[(y - 1) % n][x] - high[(y + 1) % n][x]) * 1.0
            long = math.sqrt(across * across + up * up + 1)
            bent.append((int(128 - 127 * across / long), int(128 - 127 * up / long),
                         int(128 + 127 / long), 255))
        picture.append(row)
        bumps.append(bent)
    return picture, bumps


# o clad in its image, each face of it from where it lies on its own plane, the image so many
# metres across and, where tall says, so many up, its up the face's: as fine everywhere, no
# face read past the image's edge. Faces do not meet in the image, which a picture of leaves or
# of bark does not show
def clad(o, metres, tall=None):
    mesh = o.data
    layer = mesh.uv_layers.active or mesh.uv_layers.new(name="UVMap")
    sx, sy, sz = o.scale
    for poly in mesh.polygons:
        n = poly.normal
        up = (0, 0, 1) if abs(n.z) < 0.9 else (0, 1, 0)
        d = up[0] * n.x + up[1] * n.y + up[2] * n.z
        b = (up[0] - d * n.x, up[1] - d * n.y, up[2] - d * n.z)
        long = math.sqrt(b[0] ** 2 + b[1] ** 2 + b[2] ** 2)
        b = (b[0] / long, b[1] / long, b[2] / long)
        t = (b[1] * n.z - b[2] * n.y, b[2] * n.x - b[0] * n.z, b[0] * n.y - b[1] * n.x)
        at = []
        for loop in poly.loop_indices:
            v = mesh.vertices[mesh.loops[loop].vertex_index].co
            x, y, z = v.x * sx, v.y * sy, v.z * sz
            at.append(((x * t[0] + y * t[1] + z * t[2]) / metres,
                       (x * b[0] + y * b[1] + z * b[2]) / (tall or metres)))
        off = []
        for k in range(2):
            low, high = min(p[k] for p in at), max(p[k] for p in at)
            off.append(-math.floor(low) - max(high - math.floor(low) - 1, 0))
        for loop, p in zip(poly.loop_indices, at):
            layer.data[loop].uv = (p[0] + off[0], p[1] + off[1])
    return o


# half a leaf's width at t along it from its stalk, a share of its length, by its kind
OUTLINES = {
    "oval": lambda t: 0.3 * np.sin(np.pi * t) ** 0.8,
    "lance": lambda t: 0.17 * np.sin(np.pi * t ** 0.8),
    "lobed": lambda t: 0.36 * np.sin(np.pi * t) ** 0.6 * (0.72 + 0.28 * np.cos(7 * np.pi * t)),
    "needle": lambda t: 0.07 + 0 * t,
}


# drawn is a picture in the making, n pixels a side and clear till painted: leaves laid one
# over another, each throwing its shade on what lies under it; tiled, what is laid over an edge
# comes back in at the edge across
class drawn:
    def __init__(self, n, ground=None, tiled=False):
        self.n, self.tiled = n, tiled
        self.rgb = np.zeros((n, n, 3))
        self.cover = np.zeros((n, n))
        if ground:
            self.rgb[:] = ground
            self.cover[:] = 1

    # rgb laid over the pixels xs, ys by the share cover of each; no rgb, a shade
    def lay(self, xs, ys, cover, rgb=None):
        n = self.n
        if self.tiled:
            xs, ys = xs % n, ys % n
        else:
            on = (xs >= 0) & (xs < n) & (ys >= 0) & (ys < n)
            xs, ys, cover = xs[on], ys[on], cover[on]
            if rgb is not None:
                rgb = rgb[on]
        if rgb is None:
            self.rgb[ys, xs] *= (1 - cover)[..., None]
            return
        under = self.cover[ys, xs]
        self.rgb[ys, xs] = self.rgb[ys, xs] * (1 - cover)[..., None] + rgb * cover[..., None]
        self.cover[ys, xs] = under + cover * (1 - under)

    # a stroke from (x, y) long pixels the way turn, half as wide at t along it as half(t)
    # says, a share of its length: folded along its middle, the half turned to the light
    # lit and the other in its shade, its middle light and its rim dark
    def stroke(self, x, y, long, turn, rgb, half, lit=1.0, shade=0.3):
        r = int(long) + 3
        ys, xs = np.mgrid[-r:r + 1, -r:r + 1]
        xs, ys = xs + int(x), ys + int(y)
        dx, dy = xs + 0.5 - x, ys + 0.5 - y
        ca, sa = math.cos(turn), math.sin(turn)
        t = (dx * ca + dy * sa) / long
        v = dy * ca - dx * sa
        on = (t >= 0) & (t <= 1)
        wide = half(np.clip(t, 0, 1)) * long * on
        cover = np.clip(wide - np.abs(v) + 0.5, 0, 1) * on
        # the light from the upper left
        tone = lit * (0.84 + 0.16 * (v * (0.6 * sa - 0.8 * ca) > 0) + 0.08 * t)
        tone = np.where(np.abs(v) < 0.55, tone * 1.1, tone)
        tone = np.where(wide - np.abs(v) < 1, tone * 0.86, tone)
        if shade:
            self.lay(xs + 1, ys + 2, cover * shade)
        self.lay(xs, ys, cover, np.clip(np.asarray(rgb, float) * tone[..., None], 0, 255))

    def leaf(self, x, y, long, turn, rgb, kind, lit=1.0):
        self.stroke(x, y, long, turn, rgb, OUTLINES[kind], lit)

    # its rows: a clear pixel in the painted ones' mean colour, so none blends to black
    def rows(self):
        cover = np.clip(self.cover, 0, 1)
        rgb = self.rgb / np.maximum(cover, 1e-6)[..., None]
        if (cover <= 0).any() and (cover > 0.5).any():
            rgb[cover <= 0] = rgb[cover > 0.5].mean(axis=0)
        return np.dstack([np.clip(rgb, 0, 255), cover * 255]).astype(np.uint8)


# leaves of a kind over the shade between them, the deep ones dim under the lit, each long a
# share of the picture's side; meeting side to side and top to bottom
def foliage(greens, shade, n=128, kind="oval", long=0.2, seed=3):
    rng = random.Random(seed)
    d = drawn(n, shade, tiled=True)
    each = int(5.5 / (long * long * OUTLINES[kind](np.float64(0.5)) / 0.3))
    for lit in (0.66, 0.82, 0.96):
        for _ in range(each // 3 + 1):
            d.leaf(rng.uniform(0, n), rng.uniform(0, n), long * n * rng.uniform(0.8, 1.15),
                   rng.uniform(0, 2 * math.pi), rng.choice(greens), kind,
                   lit * rng.uniform(0.92, 1.1))
    return d.rows()


# a bough's end cut out of the clear: twigs fanning from the foot of the picture's middle, a
# leaf of the kind at each's end, long a share of the picture's side, the farther under the
# nearer
def spray(greens, twig, n=128, leaves=13, kind="oval", long=0.36, seed=1):
    rng = random.Random(seed)
    d = drawn(n)
    foot = (n / 2, n - 1.5)
    ends = []
    for k in range(leaves):
        a = math.radians(-66 + 132 * (k + rng.random()) / leaves)
        size = long * n * rng.uniform(0.82, 1.12)
        # as far as its leaf stays in the picture
        most = min(n - 4 - size, (n / 2 - 3) / max(abs(math.sin(a)), 0.01) - size)
        reach = most * rng.choice((0.22, 0.45, 0.7, 0.95))
        ends.append((reach, a, size))
    ends.sort(reverse=True)
    for reach, a, size in ends:
        d.stroke(*foot, reach + 2, a - math.pi / 2, twig, lambda t: 0.8 / (reach + 2) + 0 * t,
                 shade=0)
    for reach, a, size in ends:
        x, y = foot[0] + reach * math.sin(a), foot[1] - reach * math.cos(a)
        d.leaf(x, y, size, a - math.pi / 2 + rng.uniform(-0.45, 0.45), rng.choice(greens),
               kind, rng.uniform(0.86, 1.12))
    return d.rows()


# a bough of needles cut out of the clear: a twig up the picture's middle and twigs off it
# either side, needles all along each, leaning on towards its end
def bough(greens, twig, n=128, long=0.1, seed=1):
    rng = random.Random(seed)
    d = drawn(n)
    twigs = [(n / 2, n - 1.5, n - 6, 0.0)]
    for k in range(7):
        at = (n - 6) * (0.12 + 0.11 * k)
        for side in (-1, 1):
            a = side * math.radians(rng.uniform(48, 62))
            twigs.append((n / 2, n - 1.5 - at, (n / 2 - 5) * (1 - k / 10) / abs(math.sin(a)),
                          a))
    for x, y, reach, a in twigs:
        d.stroke(x, y, reach, a - math.pi / 2, twig, lambda t: 1.0 / reach + 0 * t, shade=0)
    for x, y, reach, a in twigs:
        for k in range(int(reach / 2.2)):
            t = (k + rng.random()) * 2.2
            lean = a + rng.choice((-1, 1)) * rng.uniform(0.6, 1.0)
            d.leaf(x + t * math.sin(a), y - t * math.cos(a), long * n * rng.uniform(0.8, 1.2),
                   lean - math.pi / 2, rng.choice(greens), "needle", rng.uniform(0.85, 1.15))
    return d.rows()


# everything made drawn in about the upright through its foot till a box wide a side holds it
# turned any way
def held(wide):
    bpy.ops.object.select_all(action="SELECT")
    bpy.ops.object.transform_apply(location=True, rotation=True, scale=True)
    meshes = [o for o in bpy.data.objects if o.type == "MESH"]
    most = max(math.hypot(v.co.x, v.co.y) for o in meshes for v in o.data.vertices)
    if 2 * most <= wide:
        return
    for o in meshes:
        for v in o.data.vertices:
            v.co.x *= wide / (2 * most)
            v.co.y *= wide / (2 * most)


# o painted as from a dome over it: the middle of its image on its top, the image's rim under
# its foot, every point of it painted once, so its faces share their points: a model's cost
# to a frame goes with its points
def domed(o):
    mesh = o.data
    layer = mesh.uv_layers.active or mesh.uv_layers.new(name="UVMap")
    low = [min(v.co[k] for v in mesh.vertices) for k in range(3)]
    high = [max(v.co[k] for v in mesh.vertices) for k in range(3)]
    mid = [(a + b) / 2 for a, b in zip(low, high)]
    for poly in mesh.polygons:
        for loop in poly.loop_indices:
            at = mesh.vertices[mesh.loops[loop].vertex_index].co
            d = unit((at.x - mid[0], at.y - mid[1], at.z - mid[2]))
            r = 0.49 * math.sqrt(max(1 - d[2], 0) / 2) / (math.hypot(d[0], d[1]) or 1)
            layer.data[loop].uv = (0.5 + r * d[0], 0.5 + r * d[1])
    return o


# o painted from above, its image wide across about its upright
def capped(o, wide):
    mesh = o.data
    layer = mesh.uv_layers.active or mesh.uv_layers.new(name="UVMap")
    for poly in mesh.polygons:
        for loop in poly.loop_indices:
            at = mesh.vertices[mesh.loops[loop].vertex_index].co
            layer.data[loop].uv = (0.5 + 0.49 * at.x / wide, 0.5 + 0.49 * at.y / wide)
    return o


def unit(v):
    long = math.sqrt(sum(c * c for c in v))
    return tuple(c / long for c in v)


def cross(a, b):
    return (a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0])


# cards painted from mat whole, each given by its foot's middle, the way it runs from it, the
# way out of what it grows on and how wide and how long it is: turned to face that way out,
# lit as a face looking that way and a little up is, toned by tone(foot) as toned's corners
def carded(name, cards, mat, tone):
    points, faces, outs = [], [], []
    for foot, along, out, wide, long in cards:
        across = unit(cross(out, along))
        for side, far in ((-1, 0), (1, 0), (1, 1), (-1, 1)):
            points.append(tuple(foot[k] + across[k] * side * wide / 2 + along[k] * far * long
                                for k in range(3)))
            outs.append(unit((out[0], out[1], out[2] + 0.35)))
        faces.append(tuple(range(len(points) - 4, len(points))))
    o = shaped(name, points, faces, mat, [((0, 0), (1, 0), (1, 1), (0, 1))] * len(faces))
    attr = o.data.color_attributes.new(name="Col", type="FLOAT_COLOR", domain="CORNER")
    o.data.color_attributes.active_color = attr
    for poly, card in zip(o.data.polygons, cards):
        t = max(0.0, min(1.0, tone(card[0])))
        for loop in poly.loop_indices:
            attr.data[loop].color = (t, t, t, 1)
    o.data.normals_split_custom_set_from_vertices(outs)
    return o


# the cards of sprays standing out of the balls given, each (x, y, z, radius): each so many
# round a ball from its top to under its waist, its foot in the ball, its end out of it and
# hanging
def sprayed(balls, each, wide, long, seed):
    rng = random.Random(seed)
    cards = []
    for x, y, z, r in balls:
        for k in range(each):
            h = 1 - 1.45 * (k + rng.random()) / each
            a = rng.uniform(0, 2 * math.pi)
            s = math.sqrt(max(1 - h * h, 0))
            out = (s * math.cos(a), s * math.sin(a), h)
            down = (h * math.cos(a), h * math.sin(a), -s)
            lift = math.radians(rng.uniform(28, 52))
            along = unit(tuple(down[k] * math.cos(lift) + out[k] * math.sin(lift)
                               for k in range(3)))
            size = rng.uniform(0.85, 1.15)
            foot = tuple(c + o * r * 0.78 - d * long * size * 0.1
                         for c, o, d in zip((x, y, z), out, along))
            cards.append((foot, along, out, wide * size, long * size))
    return cards


# bark in ridges running up it, furrows between them, meeting side to side
def ridged(rgb, n=64, seed=5):
    rng = random.Random(seed)
    ridge = []
    while len(ridge) < n:
        ridge += [0.5] + [rng.uniform(0.85, 1.15)] * (rng.choice([2, 3, 3, 4, 5]) - 1)
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            # a ridge breaks and shifts now and then as it climbs
            k = ridge[(x + (1 if (y // 9 + x // 7) % 3 == 0 else 0)) % n]
            k *= rng.uniform(0.92, 1.08)
            if k > 0.6 and rng.random() < 0.03:
                k *= 0.7
            row.append((*[min(int(c * k), 255) for c in rgb], 255))
        rows.append(row)
    return rows


# cloth woven of threads over and under, a rib every few
def woven(rgb, n=64, seed=11):
    rng = random.Random(seed)
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            k = (0.9 if (x + y) % 2 else 1.05) * rng.uniform(0.96, 1.04)
            if x % 4 == 0:
                k *= 0.92
            row.append((*[min(int(c * k), 255) for c in rgb], 255))
        rows.append(row)
    return rows


# timber sawn along its grain, which runs up the image, or across it
def grained(rgb, n=32, seed=13, across=False):
    rng = random.Random(seed)
    streak = [rng.uniform(0.84, 1.1) for _ in range(n)]
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            k = streak[y if across else x] * rng.uniform(0.96, 1.04)
            row.append((*[min(int(c * k), 255) for c in rgb], 255))
        rows.append(row)
    return rows


# stone in grains, a dark fleck here and there
def speckled(rgb, n=32, seed=17):
    rng = random.Random(seed)
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            k = rng.choice([0.86, 0.94, 1, 1, 1.06])
            if rng.random() < 0.04:
                k = 0.7
            row.append((*[min(int(c * k), 255) for c in rgb], 255))
        rows.append(row)
    return rows


# roof tiles in rows, each row half a tile along from the one over it, a tile's foot in shade
def tiled(rgb, n=32, rows_of=4, across=4):
    rng = random.Random(19)
    tall, wide = n // rows_of, n // across
    tone = {}
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            course = y // tall
            along = (x + (wide // 2 if course % 2 else 0)) % n
            key = (course, along // wide)
            k = tone.setdefault(key, rng.uniform(0.88, 1.08))
            if y % tall == tall - 1:
                k *= 0.6
            elif along % wide == 0:
                k *= 0.78
            row.append((*[min(int(c * k), 255) for c in rgb], 255))
        rows.append(row)
    return rows


# a head once round: skin, hair behind and at its sides, brows, eyes and a mouth on its front,
# which wrapped lays a quarter of the way along
def face(hair=(84, 58, 40), n=32):
    rows = [[(*SKIN, 255)] * n for _ in range(n)]
    front = n // 4
    for y in range(n):
        for x in range(n):
            off = min((x - front) % n, (front - x) % n)
            if off > n * 0.3 and y < n * 0.62 or off > n * 0.22 and y < n * 0.3:
                rows[y][x] = (*hair, 255)
    eye, brow, lip = (36, 30, 30, 255), (*hair, 255), (168, 96, 88, 255)
    for side in (-1, 1):
        x = front + side * (n * 3 // 32)
        rows[n * 13 // 32][x] = eye
        rows[n * 14 // 32][x] = eye
        for dx in (0, side):
            rows[n * 11 // 32][x + dx] = brow
    for dx in (-1, 0, 1):
        rows[n * 22 // 32][front + dx] = lip
    return rows


# a flame behind glass: bright at its heart, dim by the frame
def flame(n=16):
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            off = math.hypot((x + 0.5) / n - 0.5, ((y + 0.5) / n - 0.6) * 0.8) * 2
            k = max(0.28, min(1.0, 1.25 - off * 1.1))
            row.append((int(GLOW[0] * k), int(GLOW[1] * k * k), int(GLOW[2] * k * k * k), 255))
        rows.append(row)
    return rows


# planks side by side with their joints, their grain and a nail at either end of each
def planks(n=16, boards=4, rgb=None):
    rng = random.Random(7)
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            board = x * boards // n
            r, g, b = rgb or TIMBER
            k = 0.86 + 0.07 * (board % 2) + rng.uniform(-0.04, 0.04)
            if x * boards % n < boards:
                k = 0.55
            if y in (1, n - 2) and x * boards % n >= n // 2 and x * boards % n < n // 2 + boards:
                k = 0.4
            row.append((int(r * k), int(g * k), int(b * k), 255))
        rows.append(row)
    return rows


# a walker in a coat and a hat of those colours, a pack on its back if packed
# on a skeleton: it walks (Walk), looks about (Look) and waves (Wave)
def person(name, coat, felt, trousers, packed):
    clear()
    coat, skin = pictured("coat", woven(coat), blended=True), paint("skin", SKIN)
    trousers = pictured("trousers", woven(trousers, seed=12), blended=True)
    leather, felt = paint("leather", LEATHER), paint("felt", felt)
    bones = [("body", (0, 0, 0.84), (0, 0, 1.5), None),
             ("head", (0, 0, 1.52), (0, 0, 1.9), "body")]
    for x, side in ((-0.12, "L"), (0.12, "R")):
        before = set(bpy.data.objects)
        box((x, -0.04, 0.06), (0.16, 0.28, 0.12), leather)
        clad(box((x, 0, 0.48), (0.15, 0.17, 0.72), trousers), CLOTH_SPAN)
        hang("leg." + side, before)
        before = set(bpy.data.objects)
        clad(box((x * 2.55, 0, 1.2), (0.12, 0.15, 0.5), coat), CLOTH_SPAN)
        box((x * 2.55, -0.01, 0.9), (0.1, 0.12, 0.12), skin)
        hang("arm." + side, before)
        bones.append(("leg." + side, (x, 0, 0.84), (x, 0, 0), "body"))
        bones.append(("arm." + side, (x * 2.55, 0, 1.44), (x * 2.55, 0, 0.84), "body"))
    before = set(bpy.data.objects)
    box((0, 0, 0.88), (0.44, 0.24, 0.08), leather)
    clad(box((0, 0, 1.2), (0.46, 0.26, 0.58), coat), CLOTH_SPAN)
    box((0, -0.135, 1.2), (0.05, 0.02, 0.5), leather)
    clad(box((0, 0, 1.5), (0.5, 0.3, 0.06), coat), CLOTH_SPAN)
    if packed:
        box((0, 0.2, 1.22), (0.34, 0.16, 0.42), leather)
        box((0, 0.24, 1.47), (0.3, 0.12, 0.1), paint("roll", HAY))
    hang("body", before)
    before = set(bpy.data.objects)
    box((0, 0, 1.55), (0.14, 0.14, 0.08), skin)
    wrapped(ball((0, 0, 1.68), 0.14, pictured("face", face())))
    box((0, -0.14, 1.67), (0.05, 0.06, 0.06), skin)
    post(0, 0, 1.76, 1.79, 0.26, 0.26, felt, sides=12)
    post(0, 0, 1.79, 1.9, 0.15, 0.12, felt, sides=12)
    hang("head", before)
    arm = rigged(name, bones)
    stride = [(0, (28, 0, 0)), (0.25, (0, 0, 0)), (0.5, (-28, 0, 0)), (0.75, (0, 0, 0)),
              (1, (28, 0, 0))]
    back = [(at, (-x, y, z)) for at, (x, y, z) in stride]
    clip(arm, "Walk", {"leg.L": stride, "leg.R": back,
                       "arm.L": [(at, (0.7 * x, y, z)) for at, (x, y, z) in back],
                       "arm.R": [(at, (0.7 * x, y, z)) for at, (x, y, z) in stride]})
    clip(arm, "Look", {"head": [(0, (0, 0, 0)), (0.6, (0, 50, 0)), (1.4, (0, 50, 0)),
                                (2.2, (0, -50, 0)), (3, (0, -50, 0)), (3.6, (0, 0, 0))]})
    clip(arm, "Wave", {"arm.R": [(0, (0, 0, 0)), (0.3, (0, 0, 150)), (0.5, (0, 0, 125)),
                                 (0.7, (0, 0, 150)), (0.9, (0, 0, 125)), (1.2, (0, 0, 0))]})
    export(name)


# the metres a side a picture of cloth is laid at: more than the longest face clad in it
CLOTH_SPAN = 0.8


def hero():
    person("hero", COAT, FELT, TROUSERS, True)


def villager():
    person("villager", (72, 110, 150), (150, 120, 70), (96, 84, 70), False)


# a post mill, its sails going round (Turn)
def mill():
    clear()
    board, timber = pictured("board", planks(32, 8, PAINTED)), paint("timber", DARK_TIMBER)
    picture, bumps = masonry()
    stone = pictured("stone", picture, bumps=bumps, rough=0.9)
    wrapped(post(0, 0, 0, 0.5, 1.7, 1.6, stone, sides=8), turns=4, rises=0.5, aligned=True)
    wrapped(post(0, 0, 0.5, 4.6, 1.5, 1.05, board, sides=8), turns=2, aligned=True)
    wrapped(post(0, 0, 4.6, 5.9, 1.3, 0.1, pictured("tile", tiled(TILE)), sides=8), turns=4,
            aligned=True)
    box((0, -1.42, 0.95), (0.7, 0.08, 1.5), timber)
    box((0, -1.2, 3.0), (0.4, 0.08, 0.5), paint("pane", WATER))
    bar((0, -0.9, 4.2), 1.5, 0.09, timber, (QUARTER, 0, 0))
    before = set(bpy.data.objects)
    hub = (0, -1.6, 4.2)
    bar(hub, 0.2, 0.22, timber, (QUARTER, 0, 0), sides=10)
    cloth = paint("cloth", HAY)
    for k in range(4):
        turn = k * QUARTER
        out = (math.sin(turn), math.cos(turn))
        box((1.5 * out[0], -1.6, 4.2 + 1.5 * out[1]), (0.08, 0.08, 3.0), timber, (0, turn, 0))
        box((1.85 * out[0] + 0.26 * out[1], -1.63, 4.2 + 1.85 * out[1] - 0.26 * out[0]),
            (0.5, 0.03, 2.1), cloth, (0, turn, 0))
    sails = turning("sails", before, hub)
    clip(sails, "Turn", {"": [(0, (0, 0, 0)), (2, (0, 90, 0)), (4, (0, 180, 0)),
                              (6, (0, 270, 0)), (8, (0, 360, 0))]})
    export("mill")


# a field gate between its posts, its leaf swinging open (Open) and shut (Shut)
def gate():
    clear()
    timber = pictured("timber", grained(TIMBER, across=True), blended=True)
    iron = paint("iron", IRON)
    for x in (-1.5, 1.5):
        box((x, 0, 0.75), (0.16, 0.16, 1.5), paint("post", DARK_TIMBER))
        post(x, 0, 1.5, 1.6, 0.11, 0.01, iron, sides=4)
    before = set(bpy.data.objects)
    for z in (0.3, 0.62, 0.94, 1.26):
        clad(box((0, 0, z), (2.76, 0.05, 0.1), timber), 3, 0.4)
    for x in (-1.34, 0, 1.34):
        box((x, 0, 0.78), (0.1, 0.06, 1.1), timber)
    box((0, -0.01, 0.78), (2.9, 0.04, 0.08), timber, (0, -0.34, 0))
    leaf = turning("leaf", before, (-1.42, 0, 0))
    clip(leaf, "Open", {"": [(0, (0, 0, 0)), (0.25, (0, 0, -12)), (0.9, (0, 0, -98)),
                             (1.2, (0, 0, -105))]})
    clip(leaf, "Shut", {"": [(0, (0, 0, -105)), (0.3, (0, 0, -92)), (0.95, (0, 0, -6)),
                             (1.2, (0, 0, 0))]})
    export("gate")


# a lantern of wrought iron, a metal that gleams, its glass glowing with its flame's picture;
# written in parts, a .gltf with its data and its picture beside it
def lantern():
    clear()
    iron = paint("iron", IRON, rough=0.5, metal=1.0)
    glow = pictured("lantern-flame", flame(), glows=True)
    post(0, 0, 0, 0.12, 0.2, 0.16, iron, sides=8)
    post(0, 0, 0.12, 0.5, 0.09, 0.06, iron, sides=8)
    post(0, 0, 0.5, 2.6, 0.05, 0.04, iron, sides=8)
    post(0, 0, 2.6, 2.68, 0.06, 0.16, iron, sides=4)
    faced(box((0, 0, 2.86), (0.2, 0.2, 0.36), glow))
    for x, y in ((-0.11, -0.11), (0.11, -0.11), (0.11, 0.11), (-0.11, 0.11)):
        box((x, y, 2.86), (0.025, 0.025, 0.38), iron)
    post(0, 0, 3.04, 3.24, 0.22, 0.04, iron, sides=4)
    ball((0, 0, 3.27), 0.04, iron, detail=1)
    export("lantern", parts=True)


def well():
    clear()
    timber = paint("timber", DARK_TIMBER)
    # stones in courses, their faces standing out of their joints by a normal map
    picture, bumps = masonry()
    stone = pictured("stone", picture, bumps=bumps, rough=0.9)
    wrapped(post(0, 0, 0, 0.8, 0.95, 0.9, stone, sides=15), turns=3, rises=0.5, aligned=True)
    post(0, 0, 0.8, 0.84, 0.97, 0.97, paint("coping", (176, 172, 162)), sides=15)
    post(0, 0, 0.84, 0.845, 0.72, 0.72, paint("water", WATER), sides=15)
    for x in (-0.84, 0.84):
        box((x, 0, 1.55), (0.12, 0.14, 1.5), timber)
    bar((0, 0, 1.95), 1.6, 0.05, timber, (0, QUARTER, 0))
    box((0.98, 0, 1.95), (0.04, 0.04, 0.3), paint("crank", IRON))
    box((0, 0, 1.5), (0.03, 0.03, 0.9), paint("rope", HAY))
    post(0, 0, 0.98, 1.24, 0.13, 0.17, paint("bucket", TIMBER), sides=8)
    # a roof of two slopes, its ridge along the bar
    roof = [(-1.15, -0.75, 2.25), (1.15, -0.75, 2.25), (1.15, 0.75, 2.25), (-1.15, 0.75, 2.25),
            (-1.15, 0, 2.85), (1.15, 0, 2.85)]
    clad(shaped("roof", roof, [(0, 1, 5, 4), (2, 3, 4, 5), (3, 0, 4), (1, 2, 5), (3, 2, 1, 0)],
                pictured("tiles", tiled(TILE, 32, 8, 8))), 2.4)
    export("well")


# a fountain turned of stone, round in many faces: what a coarser mesh is made of; a ball of
# bronze on it
def fountain():
    clear()
    stone, pale = paint("stone", STONE), paint("coping", (176, 172, 162))
    water = paint("water", WATER, rough=0.2)
    post(0, 0, 0, 0.5, 1.6, 1.55, stone, sides=64)
    ring(0.5, 1.5, 0.12, pale)
    post(0, 0, 0.5, 0.505, 1.4, 1.4, water, sides=64)
    post(0, 0, 0.5, 1.7, 0.24, 0.16, stone, sides=32)
    ring(0.62, 0.26, 0.07, pale, segments=32, sides=12)
    globe((0, 0, 1.78), 0.62, pale, squash=(1, 1, 0.3))
    post(0, 0, 1.8, 2.2, 0.09, 0.06, stone, sides=24)
    # a ball of bronze, a metal that gleams where it throws the sun at the eye
    globe((0, 0, 2.3), 0.17, paint("bronze", BRONZE, rough=0.4, metal=1.0), segments=32,
          rings=16)
    export("fountain")


def cart():
    clear()
    boards = pictured("planks", planks())
    timber, iron = paint("timber", DARK_TIMBER), paint("iron", IRON)
    faced(box((0, 0, 0.72), (1.2, 2.2, 0.1), boards))
    for x in (-0.6, 0.6):
        faced(box((x, 0, 0.98), (0.06, 2.2, 0.42), boards))
    for y in (-1.1, 1.1):
        faced(box((0, y, 0.98), (1.26, 0.06, 0.42), boards))
    for y in (-0.7, 0.7):
        bar((0, y, 0.48), 1.6, 0.05, iron, (0, QUARTER, 0))
        for x in (-0.74, 0.74):
            bar((x, y, 0.48), 0.1, 0.48, timber, (0, QUARTER, 0), sides=14)
            bar((x * 1.09, y, 0.48), 0.06, 0.1, iron, (0, QUARTER, 0))
            for spoke in range(4):
                box((x * 1.075, y, 0.48), (0.02, 0.07, 0.9), paint("spoke", TIMBER),
                    (spoke * math.pi / 4, 0, 0))
    hay = ball((0, 0.05, 1.2), 0.6, paint("hay", HAY), squash=(0.92, 1.7, 0.62), smooth=False)
    rough(hay, 0.05, 5)
    body = joined("cart", [])
    # it stands on its wheels, and its shaft, hung on its front board, comes down on its bar
    for x in (-0.74, 0.74):
        for y in (-0.7, 0.7):
            rest("wheel", (x, y, 0), body)
    before = list(bpy.data.objects)
    for x in (-0.4, 0.4):
        box((x, -1.75, 0.66), (0.07, 1.3, 0.07), timber)
    box((0, -2.36, 0.66), (0.9, 0.07, 0.07), timber)
    shaft = hung(joined("shaft", before, at=(0, -1.1, 0.66)), body)
    rest("shaft", (0, -2.36, 0.625), shaft)
    export("cart")


def crate():
    clear()
    faced(box((0, 0, 0.4), (0.8, 0.8, 0.8), pictured("planks", planks())))
    dark = paint("batten", DARK_TIMBER)
    for z in (0.06, 0.74):
        box((0, 0, z), (0.84, 0.84, 0.08), dark)
    export("crate")


def barrel():
    clear()
    stave = pictured("stave", planks(32, 8))
    hoop = paint("hoop", IRON, metal=1.0)
    wrapped(post(0, 0, 0, 0.45, 0.3, 0.38, stave, sides=12), aligned=True)
    wrapped(post(0, 0, 0.45, 0.9, 0.38, 0.3, stave, sides=12), aligned=True)
    post(0, 0, 0.9, 0.905, 0.27, 0.27, paint("lid", DARK_TIMBER), sides=12)
    for low, wide in ((0.12, 0.335), (0.43, 0.39), (0.74, 0.335)):
        post(0, 0, low, low + 0.05, wide, wide, hoop, sides=12)
    export("barrel")


def bench():
    clear()
    plank = pictured("plank", grained(TIMBER, across=True), blended=True)
    leg = paint("leg", DARK_TIMBER)
    for y in (-0.14, 0, 0.14):
        clad(box((0, y, 0.46), (1.6, 0.12, 0.05), plank), 1.7, 0.4)
    for z in (0.72, 0.9):
        clad(box((0, 0.24, z), (1.6, 0.04, 0.14), plank), 1.7, 0.4)
    for x in (-0.68, 0.68):
        box((x, -0.16, 0.22), (0.07, 0.07, 0.44), leg)
        box((x, 0.22, 0.5), (0.07, 0.07, 1.0), leg)
        box((x, 0.03, 0.4), (0.06, 0.44, 0.06), leg)
    export("bench")


def sign():
    clear()
    timber, board = paint("post", DARK_TIMBER), paint("board", PAINTED)
    box((0, 0, 1.2), (0.1, 0.1, 2.4), timber)
    post(0, 0, 2.4, 2.5, 0.09, 0.01, timber, sides=4)
    # two arms pointing two ways, each a board ending in a point
    arm = lambda low, high, to: [(0, 0, low), (0.85 * to, 0, low), (1.05 * to, 0, (low + high) / 2),
                                 (0.85 * to, 0, high), (0, 0, high)]
    for k, (low, to, turn) in enumerate(((1.95, 1, 0.0), (1.55, -1, 1.2))):
        pts = arm(low, low + 0.28, to)
        front = [(x, -0.03, z) for x, _, z in pts]
        back = [(x, 0.03, z) for x, _, z in pts]
        faces = [(0, 1, 2, 3, 4), (9, 8, 7, 6, 5)]
        faces += [(i, i + 5, (i + 1) % 5 + 5, (i + 1) % 5) for i in range(5)]
        o = shaped("arm%d" % k, front + back, faces, board)
        o.rotation_euler = (0, 0, turn)
        box((0.3 * to * math.cos(turn), 0.3 * to * math.sin(turn) - 0.035 * math.cos(turn),
             low + 0.14), (0.4, 0.012, 0.05), paint("letters%d" % k, IRON), (0, 0, turn))
    export("sign")


def rock():
    clear()
    o = ball((0, 0, 0.42), 0.8, pictured("rock", speckled(ROCK), blended=True),
             squash=(1.25, 0.95, 0.62), smooth=False)
    rough(o, 0.12, 9)
    clad(o, 0.9)
    toned(o, lambda p, n: 0.62 + 0.38 * max(n.z, 0) + 0.1 * math.sin(p.x * 9 + p.y * 7))
    moss = ball((0.25, 0.1, 0.74), 0.42, paint("moss", (96, 132, 70)), squash=(1, 0.9, 0.3),
                detail=1, smooth=False)
    rough(moss, 0.04, 2)
    export("rock")


def bush():
    clear()
    greens = [(74, 132, 58), (96, 156, 66), (58, 112, 52), (120, 170, 78)]
    leaf = pictured("leaf", foliage(greens, (38, 72, 36), n=64, long=0.16, seed=4),
                    blended=True)
    twig = pictured("spray", spray(greens, DARK_TIMBER, n=64, leaves=12, long=0.3, seed=6),
                    cut=True, blended=True)
    heart = ball((0, 0, 0.6), 0.52, leaf, squash=(1.15, 1.15, 0.85), detail=1)
    rough(heart, 0.07, 4)
    domed(heart)
    toned(heart, lambda p, n: 0.6 + 0.3 * max(n.z, 0))
    carded("sprays", sprayed([(0, 0, 0.55, 0.5)], 12, 0.75, 0.75, 8), twig,
           lambda p: 0.72 + 0.28 * p[2])
    export("bush")


OAK_LEAVES = [(92, 150, 62), (78, 134, 54), (112, 168, 72), (66, 118, 50)]
PINE_NEEDLES = [(62, 122, 78), (52, 108, 70), (74, 136, 86)]
# the metres across and up a picture of bark is laid at
BARK_SPAN = (1.5, 12)


def oak():
    clear()
    bark = pictured("bark", ridged(BARK), blended=True)
    leaf = pictured("leaf", foliage(OAK_LEAVES, (48, 92, 42), n=256, kind="lobed",
                                    long=0.11), blended=True)
    twig = pictured("spray", spray(OAK_LEAVES, DARK_TIMBER, kind="lobed"), cut=True,
                    blended=True)
    clad(post(0, 0, 0, 0.5, 0.42, 0.3, bark, sides=8), *BARK_SPAN)
    clad(post(0, 0, 0.5, 5.2, 0.3, 0.2, bark, sides=8), *BARK_SPAN)
    for turn, lean in ((0.4, 0.7), (2.5, 0.8), (4.4, 0.65)):
        clad(bar((0.75 * math.cos(turn), 0.75 * math.sin(turn), 5.0), 2.4, 0.13, bark,
                 (0, lean, turn), tip=0.07), *BARK_SPAN)
    clumps = [(-1.25, -1.2, 5.0, 1.5), (1.3, -1.15, 5.1, 1.45), (1.2, 1.25, 4.9, 1.5),
              (-1.3, 1.2, 5.2, 1.4), (0, -1.35, 6.4, 1.6), (1.2, 0.7, 6.5, 1.6),
              (-1.2, 0.65, 6.6, 1.55), (0, 0, 7.3, 1.6)]
    for k, (x, y, z, r) in enumerate(clumps):
        c = ball((x, y, z), r, leaf, squash=(1, 1, 0.85))
        rough(c, 0.16, 20 + k)
        domed(c)
        toned(c, lambda p, n: 0.6 + 0.2 * (p.z / 1.6 + 1) / 2 + 0.2 * max(n.z, 0))
    # boughs' ends standing out of the clumps all round: what the crown shows of its leaves
    carded("sprays", sprayed(clumps, 7, 1.7, 1.7, 5), twig,
           lambda p: 0.62 + 0.38 * (p[2] - 3.4) / 5.6)
    held(7.9)
    export("oak")


def pine():
    clear()
    bark = pictured("bark", ridged(PINE_BARK), blended=True)
    needle = pictured("needle", foliage(PINE_NEEDLES, (30, 66, 48), n=256, kind="needle",
                                        long=0.06, seed=9), blended=True)
    twig = pictured("bough", bough(PINE_NEEDLES, DARK_TIMBER), cut=True, blended=True)
    clad(post(0, 0, 0, 10.6, 0.22, 0.03, bark, sides=8), *BARK_SPAN)
    tiers = 6
    cards = []
    for k in range(tiers):
        low = 1.6 + k * 1.5
        wide = 2.2 * (1 - k / (tiers + 0.6))
        tall = 2.3 if k < tiers - 1 else 11 - low
        skirt = post(0, 0, low, low + tall, wide * 0.82, 0.02, needle, sides=12)
        bpy.ops.object.shade_smooth()
        skirt.rotation_euler = (0, 0, k * 0.5)
        # every other point of its hem drawn in and up: boughs, not a cone
        for v in skirt.data.vertices:
            if v.co.z < 0 and v.index % 2 == 0:
                v.co.x *= 0.72
                v.co.y *= 0.72
                v.co.z += 0.22 * tall
        capped(skirt, wide)
        toned(skirt, lambda p, n, t=tall: 0.45 + 0.35 * math.hypot(p.x, p.y) / 2.2
              + 0.2 * (p.z / t + 0.5))
        # boughs lying down the skirt all round and hanging past its hem, but for the tip's
        if k == tiers - 1:
            continue
        slope = math.hypot(wide, tall)
        for j in range(7):
            a = 2 * math.pi * j / 7 + k * 0.5
            out = unit((math.cos(a) * tall, math.sin(a) * tall, wide))
            down = unit((math.cos(a) * wide, math.sin(a) * wide, -tall * 0.55))
            foot = (math.cos(a) * wide * 0.3, math.sin(a) * wide * 0.3, low + tall * 0.6)
            cards.append((foot, down, out, 1.25 * wide + 0.5, 0.62 * slope + 0.3))
    carded("boughs", cards, twig, lambda p: 0.6 + 0.4 * math.hypot(p[0], p[1]) / 2.2
           + 0.03 * p[2])
    export("pine")


for make in (hero, villager, mill, gate, lantern, well, fountain, cart, crate, barrel, bench,
             sign, rock, bush, oak, pine):
    make()

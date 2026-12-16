# The demo's models, made in Blender and written beside this file, a Blender unit a metre, each
# standing on the middle of its foot at the origin and looking out of the front view (-Y):
#   blender -b --python examples/look/models/models/make.py
import math
import os
import random

import bmesh
import bpy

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
    flat = []
    for row in reversed(rows):
        for r, g, b, a in row:
            flat += [r / 255, g / 255, b / 255, a / 255]
    if data:
        img.colorspace_settings.name = "Non-Color"
    img.pixels = flat
    img.file_format = "PNG"
    img.pack()
    return img


# a material painted from an image of rows of (r, g, b, a) bytes, the first row its top, read
# by its nearest pixel; cut out where its alpha is clear if cut says. Its ways out are bent by
# the normal map bumps, rows alike; it glows with its image if glows says; rough as paint's
def pictured(name, rows, cut=False, bumps=None, glows=False, rough=0.5):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nodes, links = m.node_tree.nodes, m.node_tree.links
    shader = nodes["Principled BSDF"]
    shader.inputs["Roughness"].default_value = rough
    tex = nodes.new("ShaderNodeTexImage")
    tex.image = image(name, rows)
    tex.interpolation = "Closest"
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
# foot to its top, a face over the seam laid out past it
def wrapped(o, turns=1, rises=1):
    mesh = o.data
    layer = mesh.uv_layers.active or mesh.uv_layers.new(name="UVMap")
    low = min(v.co.z for v in mesh.vertices)
    high = max(v.co.z for v in mesh.vertices)
    for poly in mesh.polygons:
        us = []
        for loop in poly.loop_indices:
            v = mesh.vertices[mesh.loops[loop].vertex_index].co
            us.append(math.atan2(v.y, v.x) / (2 * math.pi) + 0.5)
        over = max(us) - min(us) > 0.5
        for loop, u in zip(poly.loop_indices, us):
            v = mesh.vertices[mesh.loops[loop].vertex_index].co
            if over and u < 0.5:
                u += 1
            layer.data[loop].uv = (u * turns, (v.z - low) / max(high - low, 1e-6) * rises)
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
def planks(n=16, boards=4):
    rng = random.Random(7)
    rows = []
    for y in range(n):
        row = []
        for x in range(n):
            board = x * boards // n
            r, g, b = TIMBER
            k = 0.86 + 0.07 * (board % 2) + rng.uniform(-0.04, 0.04)
            if x * boards % n < boards:
                k = 0.55
            if y in (1, n - 2) and x * boards % n >= n // 2 and x * boards % n < n // 2 + boards:
                k = 0.4
            row.append((int(r * k), int(g * k), int(b * k), 255))
        rows.append(row)
    return rows


# leaves on their twigs over nothing
def sprays(n=32):
    rng = random.Random(11)
    rows = [[(0, 0, 0, 0)] * n for _ in range(n)]
    for _ in range(46):
        cx = rng.uniform(2, n - 3)
        top = rng.uniform(1, n - 6)
        # no leaf hangs past the foot of the bush's middle, where its twigs meet
        reach = abs(cx - n / 2) / (n / 2)
        if top > n - 4 - reach * n * 0.55:
            continue
        r, g, b = rng.choice([(74, 132, 58), (96, 156, 66), (58, 112, 52), (120, 170, 78)])
        size = rng.choice([2, 3, 3, 4])
        for dy in range(size + 1):
            wide = size - abs(dy - size // 2)
            for dx in range(-wide // 2, wide // 2 + 1):
                x, y = int(cx) + dx, int(top) + dy
                if 0 <= x < n and 0 <= y < n:
                    rows[y][x] = (r, g, b, 255)
    for y in range(n * 2 // 3, n):
        for x in (n // 2 - 1, n // 2):
            rows[y][x] = (*DARK_TIMBER, 255)
    return rows


# a walker in a coat and a hat of those colours, a pack on its back if packed
# on a skeleton: it walks (Walk), looks about (Look) and waves (Wave)
def person(name, coat, felt, trousers, packed):
    clear()
    coat, skin = paint("coat", coat), paint("skin", SKIN)
    trousers, leather = paint("trousers", trousers), paint("leather", LEATHER)
    felt = paint("felt", felt)
    bones = [("body", (0, 0, 0.84), (0, 0, 1.5), None),
             ("head", (0, 0, 1.52), (0, 0, 1.9), "body")]
    for x, side in ((-0.12, "L"), (0.12, "R")):
        before = set(bpy.data.objects)
        box((x, -0.04, 0.06), (0.16, 0.28, 0.12), leather)
        box((x, 0, 0.48), (0.15, 0.17, 0.72), trousers)
        hang("leg." + side, before)
        before = set(bpy.data.objects)
        box((x * 2.55, 0, 1.2), (0.12, 0.15, 0.5), coat)
        box((x * 2.55, -0.01, 0.9), (0.1, 0.12, 0.12), skin)
        hang("arm." + side, before)
        bones.append(("leg." + side, (x, 0, 0.84), (x, 0, 0), "body"))
        bones.append(("arm." + side, (x * 2.55, 0, 1.44), (x * 2.55, 0, 0.84), "body"))
    before = set(bpy.data.objects)
    box((0, 0, 0.88), (0.44, 0.24, 0.08), leather)
    box((0, 0, 1.2), (0.46, 0.26, 0.58), coat)
    box((0, -0.135, 1.2), (0.05, 0.02, 0.5), leather)
    box((0, 0, 1.5), (0.5, 0.3, 0.06), coat)
    if packed:
        box((0, 0.2, 1.22), (0.34, 0.16, 0.42), leather)
        box((0, 0.24, 1.47), (0.3, 0.12, 0.1), paint("roll", HAY))
    hang("body", before)
    before = set(bpy.data.objects)
    box((0, 0, 1.55), (0.14, 0.14, 0.08), skin)
    ball((0, 0, 1.68), 0.14, skin)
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


def hero():
    person("hero", COAT, FELT, TROUSERS, True)


def villager():
    person("villager", (72, 110, 150), (150, 120, 70), (96, 84, 70), False)


# a post mill, its sails going round (Turn)
def mill():
    clear()
    board, timber = paint("board", PAINTED), paint("timber", DARK_TIMBER)
    post(0, 0, 0, 0.5, 1.7, 1.6, paint("stone", STONE), sides=8)
    post(0, 0, 0.5, 4.6, 1.5, 1.05, board, sides=8)
    post(0, 0, 4.6, 5.9, 1.3, 0.1, paint("tile", TILE), sides=8)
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
    timber, iron = paint("timber", TIMBER), paint("iron", IRON)
    for x in (-1.5, 1.5):
        box((x, 0, 0.75), (0.16, 0.16, 1.5), paint("post", DARK_TIMBER))
        post(x, 0, 1.5, 1.6, 0.11, 0.01, iron, sides=4)
    before = set(bpy.data.objects)
    for z in (0.3, 0.62, 0.94, 1.26):
        box((0, 0, z), (2.76, 0.05, 0.1), timber)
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
    wrapped(post(0, 0, 0, 0.8, 0.95, 0.9, stone, sides=14), turns=3, rises=0.5)
    post(0, 0, 0.8, 0.84, 0.97, 0.97, paint("coping", (176, 172, 162)), sides=14)
    post(0, 0, 0.84, 0.845, 0.72, 0.72, paint("water", WATER), sides=14)
    for x in (-0.84, 0.84):
        box((x, 0, 1.55), (0.12, 0.14, 1.5), timber)
    bar((0, 0, 1.95), 1.6, 0.05, timber, (0, QUARTER, 0))
    box((0.98, 0, 1.95), (0.04, 0.04, 0.3), paint("crank", IRON))
    box((0, 0, 1.5), (0.03, 0.03, 0.9), paint("rope", HAY))
    post(0, 0, 0.98, 1.24, 0.13, 0.17, paint("bucket", TIMBER), sides=8)
    # a roof of two slopes, its ridge along the bar
    roof = [(-1.15, -0.75, 2.25), (1.15, -0.75, 2.25), (1.15, 0.75, 2.25), (-1.15, 0.75, 2.25),
            (-1.15, 0, 2.85), (1.15, 0, 2.85)]
    shaped("roof", roof, [(0, 1, 5, 4), (2, 3, 4, 5), (3, 0, 4), (1, 2, 5), (3, 2, 1, 0)],
           paint("tiles", TILE))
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
    for x in (-0.4, 0.4):
        box((x, -1.75, 0.66), (0.07, 1.3, 0.07), timber)
    box((0, -2.36, 0.66), (0.9, 0.07, 0.07), timber)
    hay = ball((0, 0.05, 1.2), 0.6, paint("hay", HAY), squash=(0.92, 1.7, 0.62), smooth=False)
    rough(hay, 0.05, 5)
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
    stave, hoop = paint("stave", TIMBER), paint("hoop", IRON)
    post(0, 0, 0, 0.45, 0.3, 0.38, stave, sides=12)
    post(0, 0, 0.45, 0.9, 0.38, 0.3, stave, sides=12)
    post(0, 0, 0.9, 0.905, 0.27, 0.27, paint("lid", DARK_TIMBER), sides=12)
    for low, wide in ((0.12, 0.335), (0.43, 0.39), (0.74, 0.335)):
        post(0, 0, low, low + 0.05, wide, wide, hoop, sides=12)
    export("barrel")


def bench():
    clear()
    plank, leg = paint("plank", TIMBER), paint("leg", DARK_TIMBER)
    for y in (-0.14, 0, 0.14):
        box((0, y, 0.46), (1.6, 0.12, 0.05), plank)
    for z in (0.72, 0.9):
        box((0, 0.24, z), (1.6, 0.04, 0.14), plank)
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
    o = ball((0, 0, 0.42), 0.8, paint("rock", ROCK), squash=(1.25, 0.95, 0.62), smooth=False)
    rough(o, 0.12, 9)
    toned(o, lambda p, n: 0.62 + 0.38 * max(n.z, 0) + 0.1 * math.sin(p.x * 9 + p.y * 7))
    moss = ball((0.25, 0.1, 0.74), 0.42, paint("moss", (96, 132, 70)), squash=(1, 0.9, 0.3),
                detail=1, smooth=False)
    rough(moss, 0.04, 2)
    export("rock")


def bush():
    clear()
    leaves = pictured("sprays", sprays(), cut=True)
    quad = [[(0, 0), (1, 0), (1, 1), (0, 1)]]
    for k in range(3):
        a = k * math.pi / 3 + 0.3
        x, y = 0.75 * math.cos(a), 0.75 * math.sin(a)
        shaped("spray%d" % k, [(-x, -y, 0), (x, y, 0), (x, y, 1.3), (-x, -y, 1.3)],
               [(0, 1, 2, 3)], leaves, quad)
    # its heart, which shows from above, where its sprays are seen edge on
    heart = ball((0, 0, 0.62), 0.5, paint("heart", (78, 136, 60)), squash=(1, 1, 0.7),
                 detail=1, smooth=False)
    rough(heart, 0.07, 4)
    toned(heart, lambda p, n: 0.7 + 0.3 * max(n.z, 0))
    export("bush")


def oak():
    clear()
    bark, leaf = paint("bark", BARK), paint("leaf", OAK_LEAF)
    post(0, 0, 0, 0.5, 0.42, 0.3, bark, sides=8)
    post(0, 0, 0.5, 5.2, 0.3, 0.2, bark, sides=8)
    for turn, lean in ((0.4, 0.7), (2.5, 0.8), (4.4, 0.65)):
        bar((0.75 * math.cos(turn), 0.75 * math.sin(turn), 5.0), 2.4, 0.13, bark,
            (0, lean, turn), tip=0.07)
    clumps = [(-1.25, -1.2, 5.0, 1.6), (1.3, -1.15, 5.1, 1.55), (1.2, 1.25, 4.9, 1.6),
              (-1.3, 1.2, 5.2, 1.5), (0, -1.35, 6.4, 1.7), (1.2, 0.7, 6.5, 1.7),
              (-1.2, 0.65, 6.6, 1.65), (0, 0, 7.3, 1.7)]
    for k, (x, y, z, r) in enumerate(clumps):
        c = ball((x, y, z), r, leaf, squash=(1, 1, 0.85), smooth=False)
        rough(c, 0.16, 20 + k)
        toned(c, lambda p, n: 0.55 + 0.25 * (p.z / 1.7 + 1) / 2 + 0.2 * max(n.z, 0))
    export("oak")


def pine():
    clear()
    bark, needle = paint("bark", PINE_BARK), paint("needle", PINE_NEEDLE)
    post(0, 0, 0, 10.6, 0.22, 0.03, bark, sides=8)
    tiers = 6
    for k in range(tiers):
        low = 1.6 + k * 1.5
        wide = 2.2 * (1 - k / (tiers + 0.6))
        tall = 2.3 if k < tiers - 1 else 11 - low
        skirt = post(0, 0, low, low + tall, wide, 0.02, needle, sides=12)
        skirt.rotation_euler = (0, 0, k * 0.5)
        # every other point of its hem drawn in and up: boughs, not a cone
        for v in skirt.data.vertices:
            if v.co.z < 0 and v.index % 2 == 0:
                v.co.x *= 0.72
                v.co.y *= 0.72
                v.co.z += 0.22 * tall
        toned(skirt, lambda p, n, t=tall: 0.5 + 0.5 * math.hypot(p.x, p.y) / 2.2
              + 0.25 * (p.z / t + 0.5))
    export("pine")


for make in (hero, villager, mill, gate, lantern, well, fountain, cart, crate, barrel, bench,
             sign, rock, bush, oak, pine):
    make()

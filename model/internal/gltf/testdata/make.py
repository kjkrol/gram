# The test models of the glTF reader, made in Blender:
#   blender -b --python model/internal/gltf/testdata/make.py
import os

import bpy
from mathutils import Matrix

HERE = os.path.dirname(os.path.abspath(__file__))


def clear():
    bpy.ops.wm.read_factory_settings(use_empty=True)


def material(name, rgba, emits=None):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    shader = m.node_tree.nodes["Principled BSDF"]
    shader.inputs["Base Color"].default_value = rgba
    if emits:
        shader.inputs["Emission Color"].default_value = emits
        shader.inputs["Emission Strength"].default_value = 1.0
    return m


def box(name, at, size, mat):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at)
    o = bpy.context.active_object
    o.name = name
    o.scale = size
    o.data.materials.append(mat)
    return o


def export(name):
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name), export_format="GLB",
                              export_yup=True, export_apply=False)


# a red box a metre a side standing on the origin
clear()
box("box", (0, 0, 0.5), (1, 1, 1), material("red", (1, 0, 0, 1)))
export("box.glb")

# a grey post two metres tall with a green fruit before it, at Blender's -Y, and a glowing
# cap: what is before, what is up and what shines are told apart
clear()
box("post", (0, 0, 1), (0.4, 0.4, 2), material("grey", (0.5, 0.5, 0.5, 1)))
box("fruit", (0, -0.6, 1), (0.2, 0.2, 0.2), material("green", (0, 1, 0, 1)))
box("cap", (0, 0, 2.1), (0.3, 0.3, 0.2),
    material("glow", (1, 1, 0, 1), emits=(1, 1, 0, 1)))
export("post.glb")

# a box under a parent turned a quarter about Z, moved and half the size: the nodes' own
# places count
clear()
bpy.ops.object.empty_add(location=(2, 0, 0))
parent = bpy.context.active_object
parent.rotation_euler = (0, 0, 1.5707963267948966)
parent.scale = (0.5, 0.5, 0.5)
child = box("arm", (1, 0, 0.5), (2, 1, 1), material("blue", (0, 0, 1, 1)))
child.parent = parent
export("nodes.glb")

# a box in a texture of four squares, red, green, blue and white
clear()
img = bpy.data.images.new("quarters", 2, 2)
img.pixels = [0, 0, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 0, 1, 0, 1]
img.file_format = "PNG"
img.pack()
m = bpy.data.materials.new("quartered")
m.use_nodes = True
tex = m.node_tree.nodes.new("ShaderNodeTexImage")
tex.image = img
tex.interpolation = "Closest"
m.node_tree.links.new(tex.outputs["Color"],
                      m.node_tree.nodes["Principled BSDF"].inputs["Base Color"])
box("crate", (0, 0, 0.5), (1, 1, 1), m)
export("textured.glb")


# the first frame's pose is the file's, whatever a clip leaves the scene in
def export_moving(name):
    bpy.context.scene.frame_set(1)
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name), export_format="GLB",
                              export_yup=True, export_apply=False,
                              export_animation_mode="ACTIONS", export_frame_range=False)


# an arm two metres tall on two bones, a metre each, its middle ring hanging half on either;
# Bend turns the upper one a quarter forward in a second, evenly, so its tip ends a metre
# before the elbow, at Blender's (0, -1, 1)
def arm(mat):
    ring = [(-0.1, -0.1), (0.1, -0.1), (0.1, 0.1), (-0.1, 0.1)]
    points = [(x, y, z) for z in (0, 1, 2) for x, y in ring]
    faces = [(0, 3, 2, 1), (8, 9, 10, 11)]
    for level in (0, 4):
        for k in range(4):
            n = (k + 1) % 4
            faces.append((level + k, level + n, level + 4 + n, level + 4 + k))
    mesh = bpy.data.meshes.new("arm")
    mesh.from_pydata(points, [], faces)
    body = bpy.data.objects.new("arm", mesh)
    bpy.context.collection.objects.link(body)
    mesh.materials.append(mat)
    lower, upper = body.vertex_groups.new(name="lower"), body.vertex_groups.new(name="upper")
    lower.add(range(0, 4), 1.0, "REPLACE")
    lower.add(range(4, 8), 0.5, "REPLACE")
    upper.add(range(4, 8), 0.5, "REPLACE")
    upper.add(range(8, 12), 1.0, "REPLACE")
    bpy.ops.object.armature_add(location=(0, 0, 0))
    bones = bpy.context.active_object
    bpy.ops.object.mode_set(mode="EDIT")
    made = bones.data.edit_bones
    made.remove(made[0])
    parent = None
    for name, low in (("lower", 0), ("upper", 1)):
        b = made.new(name)
        b.head, b.tail = (0, 0, low), (0, 0, low + 1)
        # the bone's own x the world's, so a turn about it swings forward
        b.align_roll((0, -1, 0))
        b.parent = parent
        parent = b
    bpy.ops.object.mode_set(mode="OBJECT")
    body.parent = bones
    body.modifiers.new("bones", "ARMATURE").object = bones
    bones.animation_data_create()
    bones.animation_data.action = bpy.data.actions.new("Bend")
    upper = bones.pose.bones["upper"]
    upper.rotation_mode = "XYZ"
    for frame, turn in ((1, 0), (25, 1.5707963267948966)):
        upper.rotation_euler = (turn, 0, 0)
        upper.keyframe_insert("rotation_euler", frame=frame)
    linear(bones.animation_data.action)
    return bones


def linear(action):
    for layer in action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for curve in bag.fcurves:
                    for k in curve.keyframe_points:
                        k.interpolation = "LINEAR"


clear()
arm(material("grey", (0.5, 0.5, 0.5, 1)))
export_moving("arm.glb")

# a red vane two metres long a metre up, with no bones, a green flag hanging on its end and a
# grey base standing still; Turn turns the vane a quarter about the upright in a second, its
# end at Blender's (1, 0, 1) going to (0, 1, 1)
clear()
box("base", (0, 0, 0.25), (0.5, 0.5, 0.5), material("grey", (0.5, 0.5, 0.5, 1)))
vane = box("vane", (0, 0, 1), (2, 0.2, 0.2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
flag = box("flag", (0.9, 0, 0.3), (0.2, 0.2, 0.2), material("green", (0, 1, 0, 1)))
flag.parent = vane
vane.animation_data_create()
vane.animation_data.action = bpy.data.actions.new("Turn")
for frame, turn in ((1, 0), (25, 1.5707963267948966)):
    vane.rotation_euler = (0, 0, turn)
    vane.keyframe_insert("rotation_euler", frame=frame)
linear(vane.animation_data.action)
export_moving("vane.glb")


def empty(name, at, parent):
    bpy.ops.object.empty_add(location=at)
    o = bpy.context.active_object
    o.name = name
    o.parent = parent
    return o


# a grey barrow resting by three points under it, a red shaft a metre long hung on its front,
# at Blender's -Y, three quarters of a metre up, with a point to rest by at its far end
clear()
barrow = box("barrow", (0, 0, 0.75), (1, 1, 0.5), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
for name, x, y in (("rest.left", -0.4, -0.5), ("rest.right", 0.4, -0.5), ("rest.back", 0, 0.5)):
    empty(name, (x, y, -0.75), barrow)
shaft = box("shaft", (0, -1, 0.75), (0.1, 1, 0.1), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, -0.5, 0.75)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
shaft.parent = barrow
shaft.location = (0, -0.5, 0)
empty("rest.shaft", (0, -1, 0), shaft)
export("barrow.glb")


def cube(name, at, half, parent, turn=0.0):
    bpy.ops.object.empty_add(type="CUBE", location=at)
    o = bpy.context.active_object
    o.name = name
    o.scale = half
    o.rotation_euler = (0, 0, turn)
    o.parent = parent
    return o


# a grey house 4 by 3 m and 5 m tall on the origin, its front at Blender's -Y: a red leaf a
# metre wide and two tall hung there by its left edge; a room a floor, the door out, a flight
# of stairs climbing towards Blender's +Y and a lamp a room, told by empties; brown boards in
# its ground room and a blue pane on its front
clear()
house = box("house", (0, 0, 2.5), (4, 3, 5), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (0, -1.5, 1), (1, 0.1, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-0.5, -1.5, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = house
# boards on the ground room's floor and a pane on the front, beside the door
box("floor", (0, 0, 0.1), (3, 2, 0.02), material("boards", (0.5, 0.3, 0.1, 1))).parent = house
box("pane", (1.2, -1.5, 1.5), (0.8, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = house
cube("room.ground", (0, 0, 1.25), (1.9, 1.4, 1.2), house)
cube("room.upper", (0, 0, 3.75), (1.9, 1.4, 1.2), house)
cube("door.front", (0, -1.5, 1), (0.5, 0.1, 1), house)
cube("stairs", (1.4, 0, 1.25), (1.25, 0.4, 1.25), house, turn=1.5707963)
empty("lamp.ground", (0, 0, 2.3), house)
empty("lamp.upper", (0, 0, 4.8), house)
export("house.glb")

# a grey house of two rooms side by side on two cells of 8 m, 16 by 8 m and 3 m tall, its
# front at Blender's -Y: its walls a quarter of a metre thick, a partition a fifth between its
# rooms with a door in its middle; a red leaf a metre wide hung in the middle of the west room's
# front, a blue pane on each room's front, a lamp in each room; told by empties
clear()
rooms = box("rooms", (0, 0, 1.5), (16, 8, 3), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (-4, -3.875, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-4.5, -3.875, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = rooms
glass = material("glass", (0, 0, 0.5, 1))
box("pane.west", (-6, -3.875, 1.5), (1, 0.02, 1), glass).parent = rooms
box("pane.east", (4, -3.875, 1.5), (1.2, 0.02, 1), glass).parent = rooms
cube("room.west", (-3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("room.east", (3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("door.front", (-4, -3.875, 1), (0.5, 0.125, 1), rooms)
cube("door.between", (0, 1, 1), (0.1, 0.5, 1), rooms)
empty("lamp.west", (-4, 0, 2.6), rooms)
empty("lamp.east", (4, 0, 2.6), rooms)
export("rooms.glb")


# a point drawn in nothing hung on parent at the place at, whatever parent's scale
def point(name, at, parent):
    bpy.ops.object.empty_add(location=at)
    o = bpy.context.active_object
    o.name = name
    o.parent = parent
    bpy.context.view_layer.update()
    o.matrix_world = Matrix.Translation(at)
    return o


# a grey house of two storeys of two rooms side by side on two cells of 8 m, 16 by 8 m and 5.4 m
# tall, its front at Blender's -Y: its ground rooms 2.6 m high on brown boards, its upper ones
# from 2.9 to 5.1 on green ones, a doorway 1.2 m wide in the middle between the rooms of each
# storey; a red leaf hung in the middle of the west room's front, a blue pane on each room's
# front, a lamp in each room; where flown, a straight flight a metre wide in the east room along
# its back wall from 1.5 to 6 m east, up to the upper floor, the green boards open over it
def storeys(name, flown):
    clear()
    body = box("storeys", (0, 0, 2.7), (16, 8, 5.4), material("grey", (0.5, 0.5, 0.5, 1)))
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bpy.context.scene.cursor.location = (0, 0, 0)
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    leaf = box("leaf", (-4, -3.875, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bpy.context.scene.cursor.location = (-4.5, -3.875, 0)
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    leaf.parent = body
    glass = material("glass", (0, 0, 0.5, 1))
    for x in (-6, 4):
        box("pane", (x, -3.875, 1.5), (1, 0.02, 1), glass).parent = body
        box("pane", (x, -3.875, 4.0), (1, 0.02, 1), glass).parent = body
    for side, x in (("west", -3.925), ("east", 3.925)):
        cube("room.%s.ground" % side, (x, 0, 1.315), (3.825, 3.75, 1.285), body)
        cube("room.%s.upper" % side, (x, 0, 4.0), (3.825, 3.75, 1.1), body)
        empty("lamp.%s.ground" % side, (x, 0, 2.35), body)
        empty("lamp.%s.upper" % side, (x, 0, 4.85), body)
    cube("door.front", (-4, -3.875, 1), (0.5, 0.125, 1), body)
    cube("door.between", (0, 0, 1), (0.1, 0.6, 1), body)
    cube("door.upper", (0, 0, 3.9), (0.1, 0.6, 1), body)
    box("boards", (0, 0, 0.04), (15.5, 7.5, 0.02),
        material("brown", (0.5, 0.3, 0.1, 1))).parent = body
    green = material("green", (0.1, 0.6, 0.1, 1))
    box("upper", (0, -0.5, 2.91), (15.5, 6.5, 0.02), green).parent = body
    box("upper", (-3.125, 3.25, 2.91), (9.25, 1, 0.02), green).parent = body
    box("upper", (6.875, 3.25, 2.91), (1.75, 1, 0.02), green).parent = body
    if flown:
        cube("stairs", (3.75, 3.25, 1.45), (2.25, 0.5, 1.45), body)
    export(name)


storeys("storeys.glb", True)
storeys("storeys-shut.glb", False)

# a grey tower of two storeys on a cell of 8 m, 7.6 m tall, walls 0.6 m thick, its front at
# Blender's -Y: its ground room 3.7 m high, its upper one from 4 to 6.8; a red leaf in the middle
# of its front, a blue pane on its front a storey, a lamp a room; a flight a metre wide climbing
# east along its back wall from -0.2 m, turning a quarter at (2.9, 2.9) by winders and on along
# its east wall to (2.9, 0.1), up to the upper floor: its first leg the cube, the turn and the
# head points hung on it
clear()
tower = box("tower", (0, 0, 3.8), (8, 8, 7.6), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (0, -3.7, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-0.5, -3.7, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = tower
glass = material("glass", (0, 0, 0.5, 1))
box("pane", (2, -3.7, 1.5), (1, 0.02, 1), glass).parent = tower
box("pane", (2, -3.7, 5.5), (1, 0.02, 1), glass).parent = tower
# brown boards on its ground floor, green ones upstairs open over the flight's band
box("boards", (0, 0, 0.04), (6.8, 6.8, 0.02), material("brown", (0.5, 0.3, 0.1, 1))).parent = tower
green = material("green", (0.1, 0.6, 0.1, 1))
box("upper", (0, -1.65, 4.01), (6.8, 3.5, 0.02), green).parent = tower
box("upper", (-0.5, 1.25, 4.01), (5.8, 2.3, 0.02), green).parent = tower
box("upper", (-1.8, 2.9, 4.01), (3.2, 1, 0.02), green).parent = tower
cube("room.ground", (0, 0, 1.865), (3.4, 3.4, 1.835), tower)
cube("room.upper", (0, 0, 5.4), (3.4, 3.4, 1.4), tower)
empty("lamp.ground", (0, 0, 3.4), tower)
empty("lamp.upper", (0, 0, 6.5), tower)
cube("door.front", (0, -3.7, 1), (0.5, 0.3, 1), tower)
flight = cube("stairs", (1.6, 2.9, 2.0), (1.8, 0.5, 2.0), tower)
point("point.1", (2.9, 2.9, 2.0), flight)
point("point.2", (2.9, 0.1, 4.0), flight)
export("tower.glb")


# o hung on parent where it lies, whatever parent's place and scale
def tie(o, parent):
    bpy.context.view_layer.update()
    o.parent = parent
    o.matrix_parent_inverse = parent.matrix_world.inverted()
    return o


# a grey house 4 by 3 m and 5 m tall on the origin, its walls 0.2 m thick, its front at Blender's
# -Y: a room a floor, from 0.1 to 2.4 and from 2.6 to 4.9 m up; a blue reveal in its front hung
# on the upper room, half of it in the wall, a brown tread hung on the ground room over its
# ceiling, and a white sill in the front, half in the wall too, hung on neither
clear()
body = box("tied", (0, 0, 2.5), (4, 3, 5), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
ground = cube("room.ground", (0, 0, 1.25), (1.8, 1.3, 1.15), body)
upper = cube("room.upper", (0, 0, 3.75), (1.8, 1.3, 1.15), body)
tie(box("reveal", (0.5, -1.3, 3.5), (0.6, 0.2, 0.05), material("blue", (0, 0, 1, 1))), upper)
tie(box("tread", (1.0, 0.5, 2.5), (0.8, 0.3, 0.1), material("brown", (0.5, 0.3, 0.1, 1))),
    ground)
tie(box("sill", (-0.5, -1.3, 1.0), (0.6, 0.2, 0.05), material("white", (1, 1, 1, 1))), body)
export("tied.glb")


# a grey house of two storeys 16 by 16 m on four cells of 8 m, its front at Blender's -Y: on each
# storey a hall the west half and two rooms the east half, its ground rooms from 0.1 to 2.75 m,
# its upper ones from 3 to 5.65; a red leaf 0.9 m wide in the middle of the hall's front cell's
# front; on the ground floor two doorways 0.9 m wide in the hall's east wall, 2 m off the middle
# of their cells' edges, none between the east rooms; upstairs a doorway between the east rooms,
# one from the hall into the north room 1 m off its edge's middle, none into the south room; a
# lamp a room; a stair of two flights 1.2 m wide in the hall's north cell, up west along the
# north wall onto a landing and back east, up to the upper floor: its first leg the cube, the
# landing's two turns and the head points hung on it, the turns named "landing"
clear()
hall = box("hall", (0, 0, 2.9), (16, 16, 5.8), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (-4, -7.875, 1.05), (0.9, 0.06, 2.1), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-4.45, -7.875, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = hall
glass = material("glass", (0, 0, 0.5, 1))
for x in (-6, 4):
    box("pane", (x, -7.875, 1.5), (1, 0.02, 1), glass).parent = hall
    box("pane", (x, -7.875, 4.4), (1, 0.02, 1), glass).parent = hall
for storey, z in (("", 1.425), (".upper", 4.325)):
    cube("room.hall" + storey, (-3.925, 0, z), (3.825, 7.75, 1.325), hall)
    cube("room.south" + storey, (3.925, -3.925, z), (3.825, 3.825, 1.325), hall)
    cube("room.north" + storey, (3.925, 3.925, z), (3.825, 3.825, 1.325), hall)
    for name, x, y in (("hall", -2, -4), ("south", 4, -4), ("north", 4, 4)):
        empty("lamp.%s%s" % (name, storey), (x, y, z + 1.1), hall)
cube("door.front", (-4, -7.875, 1.1), (0.45, 0.125, 1.05), hall)
cube("door.south", (0, -6, 1.1), (0.1, 0.45, 1.05), hall)
cube("door.north", (0, 6, 1.1), (0.1, 0.45, 1.05), hall)
cube("door.upper.across", (6, 0, 4.1), (0.45, 0.1, 1.05), hall)
cube("door.upper.hall", (0, 3, 4.1), (0.1, 0.45, 1.05), hall)
flight = cube("stairs", (-6.03, 6.95, 1.5), (1.72, 0.6, 1.5), hall, turn=3.141592653589793)
point("1.landing", (-7.15, 6.95, 1.5), flight)
point("2.landing", (-7.15, 5.75, 1.5), flight)
point("3", (-4.31, 5.75, 3.0), flight)
export("hall.glb")


# a grey house of rooms in a row along Blender's X, 4 m deep and wide, on three storeys 3 m apart,
# count of them in all, the first storey's first room opening by a red leaf at its front beside
# a blue pane
def many(name, count):
    clear()
    per = (count + 2) // 3
    body = box("many", (2 * per, 0, 4.5), (4 * per, 4, 9), material("grey", (0.5, 0.5, 0.5, 1)))
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bpy.context.scene.cursor.location = (0, 0, 0)
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    leaf = box("leaf", (2, -1.875, 1.05), (0.9, 0.06, 2.1), material("red", (1, 0, 0, 1)))
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bpy.context.scene.cursor.location = (1.55, -1.875, 0)
    bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
    leaf.parent = body
    box("pane", (3.2, -1.875, 1.5), (0.8, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = body
    for k in range(count):
        x, z = 4 * (k % per) + 2, 3 * (k // per) + 1.4
        cube("room.%02d" % k, (x, 0, z), (1.9, 1.8, 1.3), body)
        empty("lamp.%02d" % k, (x, 0, z + 1.1), body)
    cube("door.front", (2, -1.875, 1.1), (0.45, 0.125, 1.05), body)
    export(name)


many("rooms32.glb", 32)
many("rooms33.glb", 33)


# a grey stair hall of three storeys 2.9 m apart, 3.2 by 5.8 m and 9 m tall, its walls 0.3 m
# thick, its front at Blender's -Y: a room a storey, its floors 0.1, 3 and 5.9 m up, nothing in it
# but two stairs of two flights 1.2 m wide over a landing at its back, one over the other, up
# north from 1 m behind the front along its west half and back south along its east half, the
# floor of each storey the strip before them; a red leaf 0.9 m wide in the middle of its front,
# a lamp a storey
clear()
hall = box("stairhall", (0, 0, 4.5), (3.2, 5.8, 9), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (0, -2.75, 1.05), (0.9, 0.06, 2.1), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-0.45, -2.75, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = hall
box("pane", (0, -2.75, 4.5), (0.8, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = hall
for k, floor in enumerate((0.1, 3.0, 5.9)):
    cube("room.%d" % k, (0, 0, floor + 1.325), (1.3, 2.6, 1.325), hall)
    empty("lamp.%d" % k, (0, -1.8, floor + 2.4), hall)
cube("door.front", (0, -2.75, 1.1), (0.45, 0.15, 1.05), hall)
for name, low, high in (("stairs.a", 0.05, 3.0), ("stairs.b", 3.0, 5.9)):
    leg = cube(name, (-0.65, 0.8, (low + high) / 2), (1.8, 0.6, (high - low) / 2), hall,
               turn=1.5707963267948966)
    point("1.landing", (-0.65, 2.0, high), leg)
    point("2.landing", (0.65, 2.0, high), leg)
    point("3", (0.65, -1.0, high), leg)
export("stairhall.glb")

# a grey house of two storeys 4 by 4 m and 6 m tall, its walls 0.2 m thick, its front at
# Blender's -Y: a room a storey, its floors 0.1 and 3 m up; a flight 0.9 m wide winding half a
# turn over its middle, up north along x -0.2 from 0.3 m behind its front, a quarter by winders
# at (-0.2, 1.35) and another at (1.35, 1.35), back south to its head at (1.35, -0.2); a red leaf
# 0.9 m wide in the middle of its front, a lamp a storey
clear()
small = box("winder", (0, 0, 3), (4, 4, 6), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (0, -1.9, 1.05), (0.9, 0.06, 2.1), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-0.45, -1.9, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = small
box("pane", (1.0, -1.9, 1.5), (0.6, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = small
for k, floor in enumerate((0.1, 3.0)):
    cube("room.%d" % k, (0, 0, floor + 1.325), (1.8, 1.8, 1.325), small)
    empty("lamp.%d" % k, (0, 0, floor + 2.4), small)
cube("door.front", (0, -1.9, 1.1), (0.45, 0.1, 1.05), small)
leg = cube("stairs", (-0.2, 0.1, 1.525), (1.7, 0.45, 1.475), small, turn=1.5707963267948966)
point("point.1", (-0.2, 1.35, 3.0), leg)
point("point.2", (1.35, 1.35, 3.0), leg)
point("point.3", (1.35, -0.2, 3.0), leg)
export("winder.glb")

# the house of two rooms (rooms.glb) under eaves half a metre over its walls, a porch before its
# door on four posts from the ground, its roof 2.6 m up, 2.5 m deep and 3.2 m wide, and a solid
# tower 3.5 m a side and 6 m tall from the ground against its east wall, no room in it
clear()
rooms = box("rooms", (0, 0, 1.5), (16, 8, 3), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (-4, -3.875, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-4.5, -3.875, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = rooms
glass = material("glass", (0, 0, 0.5, 1))
box("pane.west", (-6, -3.875, 1.5), (1, 0.02, 1), glass).parent = rooms
box("pane.east", (4, -3.875, 1.5), (1.2, 0.02, 1), glass).parent = rooms
grey = material("grey", (0.5, 0.5, 0.5, 1))
box("eaves", (0, 0, 3.1), (17, 9, 0.2), grey).parent = rooms
box("porch", (-4, -5.25, 2.65), (3.2, 2.5, 0.1), grey).parent = rooms
for x in (-5.5, -2.5):
    for y in (-4.1, -6.4):
        box("post", (x, y, 1.3), (0.15, 0.15, 2.6), grey).parent = rooms
box("tower", (9.75, 0, 3), (3.5, 3.5, 6), grey).parent = rooms
cube("room.west", (-3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("room.east", (3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("door.front", (-4, -3.875, 1), (0.5, 0.125, 1), rooms)
cube("door.between", (0, 1, 1), (0.1, 0.5, 1), rooms)
empty("lamp.west", (-4, 0, 2.6), rooms)
empty("lamp.east", (4, 0, 2.6), rooms)
export("porched.glb")

# a grey house of two storeys 16 by 8 m and 5.4 m tall, its front at Blender's -Y: on each storey
# a west room, a hall and an east room in a row, its ground rooms from 0.03 to 2.6 m, its upper
# ones from 2.9 to 5.1; a red leaf a metre wide in the middle of the hall's front; on the ground
# floor a doorway 0.9 m wide from the hall into either room 2.9 m north of its middle, upstairs
# 2.5 m south of it; a straight flight 1.2 m wide along the hall's north wall from 2.5 m west of
# its middle up east to 2.5 m east of it, onto the upper floor, open over it; the line between the
# two ground doorways runs along it; a lamp a room
clear()
body = box("sidestair", (0, 0, 2.7), (16, 8, 5.4), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (0, -3.875, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-0.5, -3.875, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = body
box("pane", (-2, -3.875, 1.5), (1, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = body
for name, x, half in (("west", -6, 1.9), ("hall", 0, 3.9), ("east", 6, 1.9)):
    cube("room.%s.ground" % name, (x, 0, 1.315), (half, 3.75, 1.285), body)
    cube("room.%s.upper" % name, (x, 0, 4.0), (half, 3.75, 1.1), body)
    empty("lamp.%s.ground" % name, (x, 0, 2.35), body)
    empty("lamp.%s.upper" % name, (x, 0, 4.85), body)
cube("door.front", (0, -3.875, 1), (0.5, 0.125, 1), body)
for name, x in (("west", -4), ("east", 4)):
    cube("door.%s" % name, (x, 2.9, 1), (0.1, 0.45, 1), body)
    cube("door.%s.upper" % name, (x, -2.5, 3.9), (0.1, 0.45, 1), body)
box("boards", (0, 0, 0.04), (15.5, 7.5, 0.02), material("brown", (0.5, 0.3, 0.1, 1))).parent = body
green = material("green", (0.1, 0.6, 0.1, 1))
box("upper", (0, -0.6, 2.91), (15.5, 6.3, 0.02), green).parent = body
box("upper", (-5.2, 3.15, 2.91), (5.1, 1.2, 0.02), green).parent = body
box("upper", (5.2, 3.15, 2.91), (5.1, 1.2, 0.02), green).parent = body
cube("stairs", (0, 3.15, 1.45), (2.5, 0.6, 1.45), body)
export("sidestair.glb")

# a grey house of two storeys 9 by 7 m, its walls a quarter of a metre thick, its front at
# Blender's -Y: a room across its front, two behind it and a stair hall 1.45 m wide at its east
# end, each a storey; a straight flight a metre wide up the hall against its east wall, from a
# strip of floor at its front to one at its back; a doorway 0.9 m wide off the hall at the
# flight's foot below and at its head above; a red leaf in the front room's front
clear()
body = box("straighthall", (0, 0, 2.7), (9, 7, 5.4), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (-1, -3.375, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-1.5, -3.375, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = body
box("pane", (-3, -3.375, 1.5), (1, 0.02, 1), material("glass", (0, 0, 0.5, 1))).parent = body
for name, x0, y0, x1, y1 in (("hall", 2.8, -3.25, 4.25, 3.25),
                             ("front", -4.25, -3.25, 2.65, 0.4),
                             ("wback", -4.25, 0.55, -0.8, 3.25),
                             ("eback", -0.65, 0.55, 2.65, 3.25)):
    x, y, hx, hy = (x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2, (y1 - y0) / 2
    cube("room.%s.ground" % name, (x, y, 1.315), (hx, hy, 1.285), body)
    cube("room.%s.upper" % name, (x, y, 4.0), (hx, hy, 1.1), body)
    empty("lamp.%s.ground" % name, (x, y, 2.35), body)
    empty("lamp.%s.upper" % name, (x, y, 4.85), body)
cube("door.front", (-1, -3.375, 1), (0.5, 0.125, 1), body)
cube("door.hall", (2.725, -2.72, 1), (0.075, 0.45, 1), body)
cube("door.hall.upper", (2.725, 2.72, 3.9), (0.075, 0.45, 1), body)
for name, x in (("west", -2.4), ("east", 1.0)):
    cube("door.%s" % name, (x, 0.475, 1), (0.45, 0.075, 1), body)
    cube("door.%s.upper" % name, (x, 0.475, 3.9), (0.45, 0.075, 1), body)
box("boards", (0, 0, 0.04), (8.5, 6.5, 0.02), material("brown", (0.5, 0.3, 0.1, 1))).parent = body
cube("stairs", (3.75, -0.14, 1.45), (2.04, 0.5, 1.45), body, turn=1.5707963267948966)
export("straighthall.glb")

# the house of two rooms (rooms.glb) entered by the west room's front 1.5 m from the partition,
# the door through it 0.8 m off the front wall's inner face: the room is left nearer its front
# than its leaf, a body and its wall carry whoever comes in; a blue pane on each room's front
clear()
rooms = box("rooms", (0, 0, 1.5), (16, 8, 3), material("grey", (0.5, 0.5, 0.5, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (0, 0, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf = box("leaf", (-1.5, -3.875, 1), (1, 0.06, 2), material("red", (1, 0, 0, 1)))
bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
bpy.context.scene.cursor.location = (-2, -3.875, 0)
bpy.ops.object.origin_set(type="ORIGIN_CURSOR")
leaf.parent = rooms
glass = material("glass", (0, 0, 0.5, 1))
box("pane.west", (-5, -3.875, 1.5), (1, 0.02, 1), glass).parent = rooms
box("pane.east", (4, -3.875, 1.5), (1.2, 0.02, 1), glass).parent = rooms
cube("room.west", (-3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("room.east", (3.925, 0, 1.465), (3.825, 3.75, 1.435), rooms)
cube("door.front", (-1.5, -3.875, 1), (0.5, 0.125, 1), rooms)
cube("door.between", (0, -2.95, 1), (0.1, 0.5, 1), rooms)
export("sidedoor.glb")

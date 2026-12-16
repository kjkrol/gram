# The test models of the glTF reader, made in Blender:
#   blender -b --python model/internal/gltf/testdata/make.py
import os

import bpy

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

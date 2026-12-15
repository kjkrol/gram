# The models the world's tests photograph, made in Blender:
#   blender -b --python plugins/world/testdata/make.py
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


def pictured(name, wide, pixels, cut=False):
    """A material painted from an image wide across, read by its nearest pixel, cut out where
    its alpha is under half if cut."""
    img = bpy.data.images.new(name, wide, len(pixels) // (4 * wide), alpha=True)
    img.pixels = pixels
    img.file_format = "PNG"
    img.pack()
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    tex = m.node_tree.nodes.new("ShaderNodeTexImage")
    tex.image = img
    tex.interpolation = "Closest"
    shader = m.node_tree.nodes["Principled BSDF"]
    m.node_tree.links.new(tex.outputs["Color"], shader.inputs["Base Color"])
    if cut:
        m.node_tree.links.new(tex.outputs["Alpha"], shader.inputs["Alpha"])
    return m


def box(name, at, size, mat):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at)
    o = bpy.context.active_object
    o.name = name
    o.scale = size
    o.data.materials.append(mat)
    return o


def square(name, at, mat):
    """A square a metre a side lying level a metre up, its image whole across it."""
    bpy.ops.mesh.primitive_plane_add(size=1, location=(at[0], at[1], 1))
    o = bpy.context.active_object
    o.name = name
    o.data.materials.append(mat)
    return o


def linear(action):
    for layer in action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for curve in bag.fcurves:
                    for k in curve.keyframe_points:
                        k.interpolation = "LINEAR"


def arm(mat, mark):
    """An arm two metres tall on two bones, a metre each, a mark at its tip; Bend turns the
    upper one a quarter forward in a second, evenly: the tip ends a metre before the elbow."""
    ring = [(-0.1, -0.1), (0.1, -0.1), (0.1, 0.1), (-0.1, 0.1)]
    points = [(x, y, z) for z in (0, 1, 2) for x, y in ring]
    points += [(1.5 * x, 1.5 * y, z) for z in (1.85, 2.15) for x, y in ring]
    faces = [(0, 3, 2, 1), (8, 9, 10, 11), (12, 15, 14, 13), (16, 17, 18, 19)]
    for level in (0, 4, 12):
        for k in range(4):
            n = (k + 1) % 4
            faces.append((level + k, level + n, level + 4 + n, level + 4 + k))
    mesh = bpy.data.meshes.new("arm")
    mesh.from_pydata(points, [], faces)
    body = bpy.data.objects.new("arm", mesh)
    bpy.context.collection.objects.link(body)
    mesh.materials.append(mat)
    mesh.materials.append(mark)
    for face in mesh.polygons:
        face.material_index = 1 if min(face.vertices) >= 12 else 0
    lower, upper = body.vertex_groups.new(name="lower"), body.vertex_groups.new(name="upper")
    lower.add(range(0, 4), 1.0, "REPLACE")
    lower.add(range(4, 8), 0.5, "REPLACE")
    upper.add(range(4, 8), 0.5, "REPLACE")
    upper.add(range(8, 20), 1.0, "REPLACE")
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
    bpy.context.scene.frame_set(1)


def export(name):
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name), export_format="GLB",
                              export_yup=True, export_apply=False)


# a red box a metre a side standing on the origin
clear()
box("box", (0, 0, 0.5), (1, 1, 1), material("red", (1, 0, 0, 1)))
export("box.glb")

# a grey post two metres tall with a green fruit before it, at Blender's -Y, and a glowing cap
clear()
box("post", (0, 0, 1), (0.4, 0.4, 2), material("grey", (0.5, 0.5, 0.5, 1)))
box("fruit", (0, -0.6, 1), (0.2, 0.2, 0.2), material("green", (0, 1, 0, 1)))
box("cap", (0, 0, 2.1), (0.3, 0.3, 0.2),
    material("glow", (1, 1, 0, 1), emits=(1, 1, 0, 1)))
export("post.glb")

# a box in a texture of four squares, red, green, blue and white
clear()
box("crate", (0, 0, 0.5), (1, 1, 1),
    pictured("quarters", 2, [0, 0, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 0, 1, 0, 1]))
export("textured.glb")

# two squares side by side, each in an image of its own: a red one behind the model, at
# Blender's +Y, a blue one before it
clear()
square("behind", (0, 0.5), pictured("red", 2, [1, 0, 0, 1] * 4))
square("before", (0, -0.5), pictured("blue", 2, [0, 0, 1, 1] * 4))
export("two.glb")

# a square in an image green on its half at Blender's -X, clear on the other, and cut out
clear()
square("half", (0, 0), pictured("half", 2, [0, 1, 0, 1, 0, 1, 0, 0] * 2, cut=True))
export("cut.glb")

# a grey arm on two bones with a green mark at its tip, bending forward in its clip Bend
clear()
arm(material("grey", (0.5, 0.5, 0.5, 1)), material("green", (0, 1, 0, 1)))
bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, "arm.glb"), export_format="GLB",
                          export_yup=True, export_apply=False,
                          export_animation_mode="ACTIONS", export_frame_range=False)

# a green globe of many faces, a metre about, standing on the level
clear()
bpy.ops.mesh.primitive_uv_sphere_add(segments=32, ring_count=16, radius=1, location=(0, 0, 1))
bpy.context.active_object.data.materials.append(material("green", (0, 1, 0, 1)))
bpy.ops.object.shade_smooth()
export("globe.glb")

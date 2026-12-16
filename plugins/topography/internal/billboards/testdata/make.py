# The models the sprites' tests stand in relief, made in Blender, a Blender unit a world unit:
#   blender -b --python plugins/topography/internal/billboards/testdata/make.py
import os

import bpy

HERE = os.path.dirname(os.path.abspath(__file__))


def light(byte):
    c = byte / 255
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


def material(name, rgb, glows=False):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    shader = m.node_tree.nodes["Principled BSDF"]
    colour = (light(rgb[0]), light(rgb[1]), light(rgb[2]), 1)
    shader.inputs["Base Color"].default_value = colour
    if glows:
        shader.inputs["Emission Color"].default_value = colour
        shader.inputs["Emission Strength"].default_value = 1.0
    return m


def box(name, at, size, mat):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at)
    o = bpy.context.active_object
    o.name = name
    o.scale = size
    o.data.materials.append(mat)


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


# a green head on a brown post, 60 tall, as the tests' bodies are; marked, with a red box on
# its front, and the head glowing or not
def headed(name, head, marked=False, glows=False):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    box("post", (0, 0, 17), (6, 6, 34), material("post", (120, 80, 50)))
    box("head", (0, 0, 44), (24, 24, 24), material("head", head, glows))
    if marked:
        box("mark", (0, -16, 44), (10, 10, 10), material("mark", (220, 40, 40)))
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name), export_format="GLB",
                              export_yup=True)


headed("marked.glb", (40, 150, 60), marked=True)
headed("green.glb", (40, 150, 60))
headed("red.glb", (220, 40, 40))
headed("glowing.glb", (40, 150, 60), glows=True)

# a brown arm on two bones, two tall, with a red mark at its tip, bending forward in its clip
# Bend
bpy.ops.wm.read_factory_settings(use_empty=True)
arm(material("arm", (120, 80, 50)), material("mark", (220, 40, 40)))
bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, "arm.glb"), export_format="GLB",
                          export_yup=True, export_animation_mode="ACTIONS",
                          export_frame_range=False)

# a green globe of many faces on a brown post, 60 tall
bpy.ops.wm.read_factory_settings(use_empty=True)
box("post", (0, 0, 17), (6, 6, 34), material("post", (120, 80, 50)))
bpy.ops.mesh.primitive_uv_sphere_add(segments=32, ring_count=16, radius=14, location=(0, 0, 46))
bpy.context.active_object.data.materials.append(material("head", (40, 150, 60)))
bpy.ops.object.shade_smooth()
bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, "globe.glb"), export_format="GLB",
                          export_yup=True)

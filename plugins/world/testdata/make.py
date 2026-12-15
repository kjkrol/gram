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

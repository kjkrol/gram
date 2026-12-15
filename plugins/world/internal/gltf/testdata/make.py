# The test models of the glTF reader, made in Blender:
#   blender -b --python plugins/world/internal/gltf/testdata/make.py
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

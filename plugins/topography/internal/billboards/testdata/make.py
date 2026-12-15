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

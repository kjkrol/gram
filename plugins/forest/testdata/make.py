# The model the forest's tests plant, made in Blender, a Blender unit a world unit:
#   blender -b --python plugins/forest/testdata/make.py
import os

import bpy

HERE = os.path.dirname(os.path.abspath(__file__))


def material(name, rgb):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    m.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (*rgb, 1)
    return m


# an oak 40 tall under a crown 20 across: a trunk and a ball
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.ops.mesh.primitive_cylinder_add(vertices=8, radius=1.5, depth=24, location=(0, 0, 12))
bpy.context.active_object.data.materials.append(material("wood", (0.11, 0.06, 0.03)))
bpy.ops.mesh.primitive_uv_sphere_add(segments=12, ring_count=8, radius=10, location=(0, 0, 30))
bpy.context.active_object.data.materials.append(material("leaves", (0.01, 0.11, 0.03)))
bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, "oak.glb"), export_format="GLB",
                          export_yup=True)

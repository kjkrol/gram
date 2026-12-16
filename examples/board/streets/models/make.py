# The models the level's bridges are baked of, made in Blender and written beside this file, a
# Blender unit a metre, the way a bridge runs each one's front view (-Y):
#   blender -b --python examples/board/streets/models/make.py
import os

import bpy

HERE = os.path.dirname(os.path.abspath(__file__))


def export(name):
    bpy.ops.export_scene.gltf(filepath=os.path.join(HERE, name + ".glb"), export_format="GLB",
                              export_yup=True)


# a block from low to high about a place, wide across the bridge and long along it
def block(low, high, wide, long, at=(0, 0)):
    bpy.ops.mesh.primitive_cube_add(size=1, location=(at[0], at[1], (low + high) / 2))
    o = bpy.context.active_object
    o.scale = (wide, long, high - low)
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    return o


# a pier across a deck, drawn out to the deck's width and from the ground to its slab: a
# footing, a wall drawn in towards its top, rounded at its ends, and a cap under the slab
def pier():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    block(0, 0.6, 8.6, 2.4)
    wall = block(0.6, 5.2, 7.6, 1.5)
    for v in wall.data.vertices:
        if v.co.z > 0:
            v.co.x *= 0.9
            v.co.y *= 0.8
    for end in (-1, 1):
        bpy.ops.mesh.primitive_cylinder_add(vertices=10, radius=0.75, depth=4.6,
                                            location=(end * 3.6, 0, 2.9))
    block(5.2, 5.5, 7.2, 1.5)
    block(5.5, 6.0, 8.0, 2.0)
    export("pier")


# a stretch of a parapet three metres long: a plinth, two posts and a coping
def rail():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    block(0, 0.22, 0.34, 3.0)
    for at in (-0.75, 0.75):
        block(0.22, 0.92, 0.26, 0.4, at=(0, at))
    block(0.92, 1.08, 0.4, 3.0)
    export("rail")


for make in (pier, rail):
    make()

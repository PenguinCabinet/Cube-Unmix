"""Build the editable studio and the browser's reusable meshes in Blender."""
from pathlib import Path

import bpy
from mathutils import Vector

ROOT = Path(__file__).resolve().parent
bpy.ops.wm.read_factory_settings(use_empty=True)


def material(name, rgb, roughness):
    mat = bpy.data.materials.new(name)
    mat.diffuse_color = (*rgb, 1)
    mat.use_nodes = True
    shader = next(node for node in mat.node_tree.nodes if node.type == "BSDF_PRINCIPLED")
    shader.inputs["Base Color"].default_value = mat.diffuse_color
    shader.inputs["Roughness"].default_value = roughness
    return mat


def box(name, dimensions, mat, bevel=0, location=(0, 0, 0)):
    bpy.ops.mesh.primitive_cube_add(size=1, location=location)
    obj = bpy.context.object
    obj.name = name
    obj.dimensions = dimensions
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    obj.data.materials.append(mat)
    if bevel:
        mod = obj.modifiers.new("Rounded edges", "BEVEL")
        mod.width = bevel
        mod.segments = 4
        mod.harden_normals = True
        obj.modifiers.new("Weighted normals", "WEIGHTED_NORMAL")
    return obj


shell = material("Carbon", (.018, .023, .031), .34)
studio = material("Porcelain", (.88, .90, .94), .82)
palette = [
    ("Red", (.69, .035, .065)), ("Orange", (.92, .22, .035)),
    ("White", (.84, .85, .88)), ("Yellow", (.91, .67, .045)),
    ("Green", (.025, .46, .24)), ("Blue", (.035, .23, .72)),
]
inks = [material(name, tuple(channel + .008 for channel in rgb), .31) for name, rgb in palette]
body = box("Body", (.948, .948, .948), shell, .065)
sticker = box("Sticker", (.807, .807, .048), inks[2], .022)
floor = box("Floor", (200, 200, .25), studio, location=(0, 0, -2.675))
bpy.ops.object.select_all(action="DESELECT")
for obj in (body, sticker, floor):
    obj.select_set(True)
bpy.ops.export_scene.gltf(filepath=str(ROOT / "studio.glb"), use_selection=True)


def copy_mesh(template, name, location):
    obj = template.copy()
    obj.name = name
    obj.location = location
    bpy.context.collection.objects.link(obj)
    return obj


normals = [(1, 0, 0), (-1, 0, 0), (0, 0, 1), (0, 0, -1), (0, -1, 0), (0, 1, 0)]
for x in range(-1, 2):
    for y in range(-1, 2):
        for z in range(-1, 2):
            center = Vector((x, y, z))
            piece = copy_mesh(body, f"Piece {x} {y} {z}", center)
            for normal, ink in zip(normals, inks):
                axis = Vector(normal)
                if center.dot(axis) != 1:
                    continue
                tile = copy_mesh(sticker, ink.name, axis * .479)
                tile.rotation_euler = Vector((0, 0, 1)).rotation_difference(axis).to_euler()
                tile.material_slots[0].link = "OBJECT"
                tile.material_slots[0].material = ink
                tile.parent = piece

bpy.data.objects.remove(body, do_unlink=True)
bpy.data.objects.remove(sticker, do_unlink=True)
for name, location, energy, size in [
    ("Key", (0, -5, 7), 1150, 6), ("Fill", (-4, 1, 4), 750, 5), ("Rim", (4, 4, 6), 1050, 5)
]:
    data = bpy.data.lights.new(name, "AREA")
    data.energy = energy
    data.size = size
    light = bpy.data.objects.new(name, data)
    bpy.context.collection.objects.link(light)
    light.location = location
    light.rotation_euler = (-light.location).to_track_quat("-Z", "Y").to_euler()

scene = bpy.context.scene
scene.world = bpy.data.worlds.new("White studio")
scene.world.color = (.78, .8, .83)
bpy.ops.object.camera_add(location=(6.8, -9, 6))
scene.camera = bpy.context.object
scene.camera.rotation_euler = (-scene.camera.location).to_track_quat("-Z", "Y").to_euler()
scene.camera.data.lens = 50
scene.render.resolution_x = 1440
scene.render.resolution_y = 1080
bpy.ops.wm.save_as_mainfile(filepath=str(ROOT / "cube-unmix.blend"))

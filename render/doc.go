// Package render is the drawing side of gram, knowing nothing of Stages, Scenes or plugins: what
// a Scene and a plugin draw with. Everything is drawn on the GPU (internal/gpu), in WGSL; the
// engine hands render its window's device ([UseDevice], [Present]).
//
// A Scene's parts are [Renderer]s, drawing on the screen once a frame; a [Picture] is
// what is in the world before a camera, drawn through the camera it is handed and shown by a
// [Feed] at a size ([Surface]): whole, in layers or with its figures sharp. A [Reporter] adds
// lines to the telemetry panel.
//
// The world's picture is a [Composer] of [Source]s, each handing its pieces to a [Frame] where
// they lie ([At]), drawn back to front against the depth; a [Direct] source draws its part itself
// with a shader of its own ([NewMeshShaderWith], [Image.DrawMesh]; instances that stand are kept
// on the GPU, [Instances], and so are a mesh's own vertices of 32-bit words its indices number,
// [Vertices], Shader.Vertexed), in the passes it asks for: the opaque ground
// ([Frame.DrawOpaque]), the cutouts after it ([Frame.DrawCutout]: what stands whole, cut at half
// its alpha, writing the depth, in no order, so what stands behind or under it is hidden), and
// among what is seen through ([Frame.DrawAt]); [Sprites] as instances, [Sprites.Cutout] naming
// those of the cutout pass; [Sprites] lay what is seen from afar as points too, a pixel at least,
// as opaque as they cover of it. What must show under what covers it is uncovered
// ([Frame.DrawUncovered], before the cutouts, into a depth of its own, [Target].Uncovered): what
// gives way is left out in part where it lies nearer ([Sprites.Uncover], [Sprites.GiveWay]).
// What is worked out per pixel is a material ([RegisterMaterials]), what every shader of a frame
// reads beside the uniforms an image ([RegisterImage], [Frame.Image]).
//
// Pictures are [Image]s on the GPU, drawn into and filled ([Image.FillRect] and kin); sprites
// are painted on the CPU into an [Atlas] ([SpriteDrawer], [Solid] and kin, [Blob] one seen from
// afar) or shot on the GPU into their places on it ([Atlas.AddShot]), text in a [Font], and by
// points of the world, as deep as they stand, in [Labels] (text
// and badges). A [Look] is a drawer, a material or frames ([Phases], [Loops]); an
// [Appearance] is the sprite a thing is drawn from. A color.RGBA given to render is straight
// alpha; render premultiplies it for the GPU.
//
// The machinery is render/internal's: gpu (the device), wgsl (the shaders' library, the materials
// and the frame's images), gfx (images, depths, meshes, shaders), atlas, text, feed, compose (the
// composer and its frame) and instanced (sprites as instances); render names their types by alias.
package render

// Package model is a shape in three dimensions described once, for whatever draws it to draw as its
// level says: told in parts, a [Body], or read from a file, a [Mesh]. It draws nothing and knows no
// entity: the world takes one on as a kind's look (world.Atlas.AddBody, AddMesh).
//
// # Body
//
// A [Body] is up to [MaxParts] [Part]s, each a [Shape] ([Spheroid], [Cone], [Box]) from one point
// to another in the body's own frame, off the middle of its foot, in one of up to [MaxPaints]
// [Paint]s: a colour dotted with specks, one that Shines drawn no darker than itself. A game writes
// one in Go and has it checked ([Body.Check]); what draws it asks how it lies ([Body.TopAt],
// [Part.Reach]), what colour it is far off ([Body.Mean]) and its row of a table of bodies
// ([Body.Row], [TableWide]).
//
// # Mesh
//
// A [Mesh] is the triangles of a glTF 2.0 file as Blender exports it, kept whole in one .glb
// ([Read], [Must]) or a .gltf with its data and its images beside it ([ReadFS], [MustFS]): its
// front the way it heads, its origin the middle of its foot, a metre a world unit till it is
// [Mesh.Scaled]; [Mesh.Footed] stands one whose origin lies elsewhere. It is in its materials'
// colours, its vertices' own and its images, cut out where an image's alpha says, laid over it as
// the file moves, turns and stretches them (KHR_texture_transform). A material's surface is read
// with them: its normal map bends the ways out of it, its roughness and its metal, by their numbers
// and their image, say how it gleams where it throws the light at the eye and how much of a mirror
// to the sky and the ground a metal is, and what it emits shines, by its image where it has one. A
// file's animations are its [Mesh.Clips], each a [Clip] by the name it has there: what hangs on a
// skin's joints moves with them, and so does what hangs on a node a clip moves, turns or stretches;
// shapes blended (morph targets), meshes packed (Draco, meshopt), lights and cameras are left
// unread. What draws it takes its [Buffers] ([Mesh.Buffers], [VertexWords]), among them its
// surface's and its glow's images and the table of its poses, [PoseRate] a second of each clip
// ([Posed], [PoseNumbers]), and asks of it what it asks of a body ([Mesh.Size], [Mesh.Boxes],
// [Mesh.Mean], [Mesh.Shines], [Mesh.Footprint]: its outline seen from above, of [FootSides] sides
// at the most, as [Body.Footprint] is a body's, [Mesh.FootprintUnder] that of what lies no higher
// than a height; [Mesh.Corners]: its bare triangles). [Mesh.Coarser] is the same mesh in fewer
// triangles for where it is seen small: every part of it a solid still, its sharp edges and its
// paints' kept, no vertex moved further than it is told. [Mesh.Marked] marks materials by their
// names for whatever draws the mesh to paint a colour of its own into (a building its wash): all
// over a material of no image, where the image's alpha is clear over one painted from an image
// ([Mesh.Marks], [Mesh.MeanIn]). [Mesh.Rests] are the points its file says it rests on the ground
// by, its nodes drawn in nothing and named from "rest": the model's own, and the tip a part hung on
// it comes down on about its own origin ([Rests], [Bent], [BendReach]), for what stands it on
// uneven ground. [Mesh.Plan] is what its file says of its inside the same way, for whatever
// stands the mesh as a house: its rooms, cube empties named from "room", on the storeys their
// floors' heights put them on ([Plan.Storeys]); its doors, named from "door", the one its leaf
// hangs in its entrance ([Plan.Entrance]); its flights of stairs ([Flight]), a cube named from
// "stairs" their first leg, the points hung on it where they turn and their head; and its
// lamps, points named from "lamp" ([Plan], [Span]). Its leaf, the part named from "leaf",
// turns about the upright line through its own origin ([LeafReach]), and a part hung on a
// room's cube is that room's wherever it lies. [Mesh.Glazed] names the materials of its panes,
// for what draws it to see into it by, and [Mesh.Panes] are the boxes round them.
//
// # WGSL
//
// [WGSL] is the shader library reading a body's row and a mesh's vertices, registered by what draws
// them (render.RegisterMaterials): a part met by a line of sight, painted and lit in tones, and a
// vertex's place, way out and paint, put where a pose has its joints, with its surface at a pixel
// and the light it throws back: the sun's gleam, and the sky and the ground a metal shows; the
// room of the plan it is of, whether it is a pane's and where that room's lamp hangs.
//
// # Vocabulary
//
// Shapes: [Body], [Part], [Shape] ([Spheroid], [Cone], [Box]), [Paint]; [Mesh], [Buffers], [Clip],
// [Posed], [Rests], [Bent], [Plan], [Span], [Flight]. Made: [Read], [Must], [ReadFS],
// [MustFS], [Mesh.Scaled], [Mesh.Footed], [Mesh.Coarser], [Mesh.Marked], [Mesh.Glazed].
// Limits: [MaxParts], [MaxPaints], [TableWide], [VertexWords], [PoseNumbers], [PoseRate],
// [FootSides], [BendReach], [LeafReach], [MaxRooms].
package model

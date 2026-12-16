// Package model is a shape in three dimensions described once, for whatever draws it to draw as
// its level says: told in parts, a [Body], or read from a file, a [Mesh]. It draws nothing and
// knows no entity: the world takes one on as a kind's look (world.Atlas.AddBody, AddMesh).
//
// # Body
//
// A [Body] is up to [MaxParts] [Part]s, each a [Shape] ([Spheroid], [Cone], [Box]) from one
// point to another in the body's own frame, off the middle of its foot, in one of up to
// [MaxPaints] [Paint]s: a colour dotted with specks, one that Shines drawn no darker than itself.
// A game writes one in Go and has it checked ([Body.Check]); what draws it asks how it lies
// ([Body.TopAt], [Part.Reach]), what colour it is far off ([Body.Mean]) and its row of a table
// of bodies ([Body.Row], [TableWide]).
//
// # Mesh
//
// A [Mesh] is the triangles of a glTF 2.0 file kept whole in one .glb, as Blender exports it
// ([Read], [Must]): its front the way it heads, its origin the middle of its foot, a metre a world
// unit till it is [Mesh.Scaled]; [Mesh.Footed] stands one whose origin lies elsewhere. It is in its
// materials' colours, its vertices' own and its images, cut out where an image's alpha says, what a
// material emits shining. A file's animations are its [Mesh.Clips], each a [Clip] by the name it
// has there: what hangs on a skin's joints moves with them, and so does what hangs on a node a clip
// moves, turns or stretches; shapes blended (morph targets), lights and cameras are left unread.
// What draws it takes its [Buffers] ([Mesh.Buffers], [VertexWords]), among them the table of its
// poses, [PoseRate] a second of each clip ([Posed], [PoseNumbers]), and asks of it what it asks of
// a body ([Mesh.Size], [Mesh.Boxes], [Mesh.Mean], [Mesh.Shines], [Mesh.Footprint]: its outline seen
// from above, of [FootSides] sides at the most, as [Body.Footprint] is a body's,
// [Mesh.FootprintUnder] that of what lies no higher than a height; [Mesh.Corners]: its bare
// triangles). [Mesh.Coarser] is the same mesh in fewer triangles for where it is seen small: every
// part of it a solid still, its sharp edges and its paints' kept, no vertex moved further than it
// is told.
//
// # WGSL
//
// [WGSL] is the shader library reading a body's row and a mesh's vertices, registered by what
// draws them (render.RegisterMaterials): a part met by a line of sight, painted and lit in
// tones, and a vertex's place, way out and paint, put where a pose has its joints.
//
// # Vocabulary
//
// Shapes: [Body], [Part], [Shape] ([Spheroid], [Cone], [Box]), [Paint]; [Mesh], [Buffers],
// [Clip], [Posed]. Made: [Read], [Must], [Mesh.Scaled], [Mesh.Footed], [Mesh.Coarser]. Limits:
// [MaxParts], [MaxPaints], [TableWide], [VertexWords], [PoseNumbers], [PoseRate], [FootSides].
package model

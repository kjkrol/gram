// Package solid is a shape in three dimensions described once, for whatever draws it to draw as
// its level says: told in parts, a [Body], or read from a file, a [Model]. It draws nothing and
// knows no entity: the world takes one on as a kind's look (world.Atlas.AddBody, AddModel).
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
// # Model
//
// A [Model] is the triangles of a glTF 2.0 file kept whole in one .glb, as Blender exports it
// ([Read], [Must]): its front the way the model heads, its origin the middle of its foot, a
// metre a world unit till it is [Model.Scaled]; [Model.Footed] stands one whose origin lies
// elsewhere. It is in its materials' colours, its vertices' own and its images, cut out where
// an image's alpha says, what a material emits shining; a file's skins, animations, lights and
// cameras are left unread. What draws it takes its [Mesh] ([Model.Mesh], [VertexWords]) and asks
// of it what it asks of a body ([Model.Size], [Model.Boxes], [Model.Mean], [Model.Shines]).
//
// # WGSL
//
// [WGSL] is the shader library reading a body's row and a mesh's vertices, registered by what
// draws them (render.RegisterMaterials): a part met by a line of sight, painted and lit in
// tones, and a vertex's place, way out and paint.
//
// # Vocabulary
//
// Shapes: [Body], [Part], [Shape] ([Spheroid], [Cone], [Box]), [Paint]; [Model], [Mesh]. Made:
// [Read], [Must], [Model.Scaled], [Model.Footed]. Limits: [MaxParts], [MaxPaints], [TableWide],
// [VertexWords].
package solid

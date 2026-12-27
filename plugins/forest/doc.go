// Package forest plants forests over the board: fields of trees standing as a camera comes near
// and folding into the world's sheets as it goes.
//
// [NewPlugin] takes the world and the board, whose cells and heights a forest reads. It has no
// pass of its own: its trees come and go by the world's moments of an aggregate.
//
// # Kinds of trees
//
// A game defines its kinds of trees in the Kinds section ([Plugin.Types], [Types.Define] a
// [Spec]): how tall a tree stands and how wide its crown, how it looks, how it casts its shade, how
// much it bends in the wind, whether it stops what collides, and the game's roles it plays beside
// [TreeRole]. A tree is a part of its forest standing for good (world.Fixed), going as its sector
// folds. At L2 it stands in relief as a billboard of its Side, its top leaning with the wind's
// gusts as far as its Sway says, or as a body of it on the four sides and over the top of its box
// where its Spec says Body, at L3 as a billboard of its Top; from L4 out the world's sheets hold it
// as planted, or, where they lie nowhere, the plugin draws it far off. A look left out is drawn of
// its [Colours]. A Spec with Parts is a tree with a body (model.Body), its parts in the paints
// [Leaves] and [Wood]: it stands whole in relief as far as the world's bodies reach and as a card
// of itself beyond, its Side and its Top photographed of it. A Spec with a Mesh
// (model.Read) is a tree with that body in place of Parts, as tall and as wide as the model
// was made where its Height and its Crown are left zero.
// Its looks are whole, drawn in render's cutout pass (world.Slot.Cutout), and give way
// (world.Slot.GivesWay): what a game's look has uncovered (world.Slot.Uncovered) shows through
// the tree before it or over it, which is left out in part round it, before the cameras the
// world's settings say (world.GiveWay, world.GiveWayRiding). [Types.Entry] is a tree for a
// game's own rule to stand where no forest plants it.
//
// # Stands
//
// A forest is a game's kind with world.Aggregate and world.Field playing a role the plugin makes
// in the Rules section ([Plugin.Stands], [Stands.Define] a [Stand]): each of its sectors come down
// to L3 plants trees over the kinds of cells the Stand names, as many a cell as its Density or,
// over any grid and over a map's cells alone, a hectare as its PerHectare, each plot sown by the
// forest's seed (lod.Seed) and its tree drawn by weight among the [Share]s of the
// Mix growing at the height of the ground there. A forest plants the same trees each time, and
// the world previews them into its sheets before anyone comes near. A Stand's When has an effect
// of the forest's choose between two stands; [Stands.Felled] tells a forest folding short of its
// trees. The trees within a massed Stand, standing as no entity, cast the baked shadows their
// entities would through the light of [Plugin.WithLight].
//
// # Far off
//
// Where no sheet of the world stands in for them (a level's meshes lay none), the plugin draws
// the trees past their entities itself, in the Stage's picture: the trees the stands plant, in
// the same places, of the same kinds and turned the same, kept by sector, never as entities, as
// cards of their bodies' photographs facing the eye, in their photographs' mean colour where a
// card is a few pixels, lit by the frame's light and hazed by the air of [Plugin.WithAir]'s sky
// where its ground is. Every tree is drawn at lod.L4, in a sector
// of lod.L3 or finer while its forest's part there is not unfolded yet, and at lod.L5 a share of
// them drawn larger to cover as much, thinning as the [Far] of [NewPluginWith]'s [Config] says.
//
// # Figures
//
// A [Figure] is a kind of forest in one piece: Define its kinds of trees on the plugin's Types and
// its own kind, Look its own look on the world's atlas, and, [Stateful] or [Ruled], its effects
// and rules, its stands among them. [Plugin.Figures], called in the Stage's Figures link, hands
// them on to the world's figures; [Plugin.World] and [Plugin.Board] are what they stand on.
//
// # What lies in the world
//
// A tree grows where nothing lies in the world by its outline (world.Read.Outlines) within half
// its crown: a road, a square, a building, whatever plugin laid it, near and far off alike. A
// tree standing where something comes to lie goes at the next step ([Plugin.RunPlan], run after
// the board's). A town's trees stand nearer: [Config].Clear is how far off an outline a trunk
// stands, and a [Stand]'s Within the kinds of outlines its trees stand within on its cells, a
// road's for the trees of its green, each as far off the edge of those cells: none on a
// kerb. A Stand's Beside has its trees stand on its cells only Near cells of other kinds: a
// street's trees on the lawn along its pavement.
//
// # Vocabulary
//
// Roles: [TreeRole], every tree's. Words: [Stands.Felled], of a world.Fold.
package forest

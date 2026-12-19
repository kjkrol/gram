// Package light declares the light over a world: a distant light (the sun) and the lamps, how
// each thing casts its shadow and what shade it takes. It publishes them once a frame
// (render.Lights); render lights the frame by them.
//
// # Plugin
//
// [NewPlugin] makes the light over a world ([Config]: whether the lamps cast shadows). A game
// makes it after motion and before the board and the topography, which draw by it, and runs it
// after the world ([Plugin.RunPlan]). From then on the world's entities are
// marked by it as they are published (world.Lighting) and the world's picture is lit by what it
// publishes ([Plugin.Publish]: the sun and the lamps, how it is set, the blocks the ground bakes
// the shadows of, a set a sector, versioned so the shade is baked anew only where a set changed,
// the ground under them; world.Read.Lights for what draws). Its state is read
// through [Plugin.Read], the same on every goroutine: the sources as the clock's Replay left them,
// taken as each Replay ends (clock.Clock.Replayed). It is changed through [Plugin.Write], the
// game's goroutine's.
//
// # Sources
//
// What shines is an entity with a [Source], a knob: a lamp, reaching as far as its Reach from where
// the entity stands, or a [Distant] light, a source of no Reach whose way and strength whoever
// models it writes beside it each tick ([Shining]) — the atmosphere's own entity shines the sun of
// the hour; a scene without a sky has the plugin's own shine one it sets ([Plugin.WithDistant],
// once, or each tick for a sun of the game's own). Two distant lights at once panic. [Read.Distant]
// is the distant light this tick, [Read.Lamps] the lamps; [White] the light of a world without one,
// everything lit as it is.
//
// # Shadows
//
// Every entity casts and takes as its [Shadow] says, a knob its kind declares and an effect may
// turn: a [Patch] or the [Silhouette] of its sprite laid over the ground every frame, a [Baked]
// block whose shadow the ground's shade holds, gathered anew as its chunk changes or the world's
// Restills move and standing where it was baked meanwhile, or [NoShadow]; and which shade it takes
// (render.Taking), all unless it says. A kind declaring none casts a Patch taking all; what the
// board stands is Baked. A Baked shadow is its entity's box's, or, of a [Shadow.Shape], that of a
// shape's triangles ([Plugin.Shapes], [Shapes.Define] by name: a model's, model.Mesh.Corners),
// stood on the entity's foot and turned as it is headed. What stands as no entity of its own (a
// tree within a massed stand) is cast by one in its sector ([Write.Casts] of [Block]s). The shade
// of the ground — the relief's
// shadows over a [Relief] the topography gives ([Plugin.OverRelief]), level ground without one, and
// the Baked blocks' on either — is baked by render on the GPU as the sun moves, a strip a frame,
// and handed to every frame (render.GroundShade) for whoever draws the ground and what stands on it
// to read; [CoarseShadows] bakes it half as fine. render lays the live shadows over whatever ground
// the frame drew, read off its depth: the distant light's everywhere, and on level ground the
// lamps' too ([LampShadows]). The ladder shows both, as every camera sees them (the features
// "Lamps" and "Shadows"): a lamp shines where its light falls no coarser than L3 and casts shadows
// to L2, a thing casts its own shape to L2 and a patch beyond, a rectangle or, of what a source
// casts over an outline (render.Frame.CastOver: the world's bodies), that outline's shape. Every
// shadow, live or baked, the sun's or a lamp's, reaches at most render.ShadowReach times its
// caster's height: a light on the horizon would cast a shadow for ever.
//
// # Light on things
//
// [Distant] is a distant light as the shaders and the CPU take it, render's (render.Distant:
// Light, Shaded, a [Beam] ready to light many, Frame the uniforms, ShadowOf and SilhouetteOf
// where a shadow lies, an [Umbra]); [Lamp] a lamp in the world, shining all round or, where its
// [Source] points a Way, within a cone round it, a street lamp's under its shade, always or
// AtDusk alone. Every lamp reaching what a camera sees lights its picture, [MaxLamps] at most
// and [MaxLampsAt] one place: the entities as render.Frame.Lit says, the ground through the
// shaders' lampLightAt. [Read.Reporter] is the light's line on the telemetry panel,
// as the frame drawn is lit.
//
// # Under a roof
//
// A [Shelter] is a roof over part of the world, a knob of the entity standing for it, its floor
// that entity's world.Z: what of the sky's light gets under it, its lamp, hung where it says or
// lighting it evenly, and its openings, by which alone the distant light gets in. An entity
// [Sheltered] under one, as whoever keeps who stands where writes it, is drawn in the light that
// gets in there, worked out on the GPU pixel by pixel (render.Shelter), taking no shade of the
// open air and casting no shadow: of the lamps, those burning under the same shelter alone light
// it, none of the open air through a wall. A shelter's lamp shines out by its openings as the
// sky's light goes, onto the ground and the walls before each: a window's, an open door's, a
// tunnel's mouth's; an [Opening] says which way is out ([Opening.Facing]).
//
// # Vocabulary
//
// Knobs, for an effect's Alter: [Source], what an entity shines with; [Shadow], how it casts and
// what it takes; [Shelter], a roof's openings, its shares of the sky's light and its lamp.
// Components: [Sheltered], the roof an entity stands under. Commands, a player's, of the
// settings screen alone: [CoarseShadows], [LampShadows]. Settings ([Settings], saved with the
// game, in [Resources]): the shadows coarse, the lamps casting.
package light

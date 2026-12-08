// Package outline is what stands in a world for good told by the ground it takes, whether its
// entity stands there or is folded away: a road, a square, a building, whatever plugin laid it.
//
// # Outline
//
// An [Outline] is a ring in the world's units, a layer, a kind its plugin named and an owner;
// [Band] is the ring round a line. Outlines of two layers never meet: over a board a layer is
// the level of its cells, the ground or a storey.
//
// # Register
//
// A world keeps one [Register] (world.Write.Outlines): a plugin names its kind ([Register.Kind]),
// lays its outlines ([Register.Lay]) and takes them off ([Register.Lift]), again after a load,
// for the register is saved with no game. A [Read] (world.Read.Outlines) tells what lies at a
// place ([Read.At]) and what a ring would lie over ([Read.Meeting]), whichever plugin laid it,
// and counts a sector's changes ([Read.Changed]). Whether what meets may is the game's to say.
// An outline's level of detail is that of what stands over its box (world.Read.LevelOver).
//
// # Vocabulary
//
// Types: [Outline], [Lot], [Laid], [Register], [Read].
package outline

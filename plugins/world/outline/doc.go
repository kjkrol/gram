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
// takes the [Kind] its outlines carry ([Register.Named]; [Read.Name] the name again), lays its
// outlines ([Register.Lay]) and takes them off ([Register.Lift]), again after a load, for the
// register is saved with no game. A [Read] (world.Read.Outlines) tells what lies at a
// place ([Read.At]) and what a ring would lie over ([Read.Meeting]), whichever plugin laid it,
// and counts the changes of a sector ([Read.Changed]) and of those under a box
// ([Read.ChangedOver]). Whether what meets may is the game's to say.
// An outline's level of detail is that of what stands over its box (world.Read.LevelOver).
//
// # Socket
//
// A [Socket] is where a thing joins another: a place on its edge, the way out, how wide and how
// far it reaches, of a kind its plugin named ([Register.SocketKind]). It is joined to the
// outlines of the kinds fitting its own ([Register.Fits], said by whoever knows both, a game or
// a plugin given the other) lying on the ground before it ([Read.Joined]): a door to the
// street before it. It is barred by the outlines of the kinds barring its own ([Register.Bars])
// lying on its threshold, as far before it as it is wide ([Read.Barred]): a door by a wall
// built up to it. Either is asked, never kept; an entity carrying one is told as it comes and
// goes (world.Socket).
//
// # Vocabulary
//
// Types: [Outline], [Kind], [Lot], [Laid], [Socket], [SocketKind], [Register], [Read].
package outline

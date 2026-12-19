// Package cell is a board's cell as a place: what it is, who may stand on it, what runs across
// it and the moment of it rules are written for. The board (plugins/board) lays its grid of them
// and keeps their entities.
//
// # ID, Kind and Domain
//
// An [ID] names one cell. A [Kind] is a named terrain: whom it admits (Allows, of the [Domain]s
// [Land], [Water] and [Air], a game adding bits of its own), the share of its top speed a unit
// keeps on it (Pace, [Kind.PaceFor] by domain), whether it is solid, how much it veils sight; a
// board's [Kinds] holds those a game defined, by [Name]. [Ground] is the cell's kind on its
// entity, beside its [Plot], and a [Way] (a road, a river) runs across it, out towards the
// neighbours its [Links] name, bit i the grid's i-th (grid.Grid.Toward). [Terrain] is what a cell
// answers about its kind: a board is one.
//
// # Mobility
//
// A [Mobility] is how a game's units fare on the ground: the share of its top speed a unit keeps
// on a [Step] — onto a kind, on its [Level], for its domain, over the slope between the two
// cells' middles — 1 full speed and nothing faster, 0 refusing the step; its factors multiply.
// The board fills the step and asks through [PaceOf], which reads a Graded kind's slope as 0 and
// refuses a share out of [0, 1]; the planner prices a step at its length over the share and the
// pace slows a unit by it. [DefaultHiking] is Tobler's hiking function cut at the flat, a
// [Hiking] a game tunes or wraps; a game's own domain bits tell its mobility one class of unit
// from another, a cliff refused to one and climbed by another.
//
// # Terrain in maps and the Layout's entries
//
// A [TerrainMap] is terrain in plain maps: a board's seed, and a [Terrain] of its own where no
// board is wanted. The board's Layout names kinds by name, an [Entry] per cell and a [WayEntry]
// per way; an Entry also gives its cell what it is called and the roles it plays beyond its
// kind's:
//
//	cell.Entry{Kind: "well", Cell: c, Name: "well"}
//	water.Entry(c).Plays(lakeRole)
//
// # What stands on a cell
//
// An entity standing on the board carries [On], the cell it stands on. Its knobs [Floor], [Wall]
// and [Rail] build over the cell — a trapdoor over a pit, a bridge's deck, a gate, railings —
// gathered on the cell's entity as [Built], whose Over is the kind as whoever crosses the cell
// meets it. A Floor at a Height is a storey of its cell, raised over it or sunk under it with
// the room Clear over it, and makes a [Level] of the cell beside its ground: [Levels] at most,
// the Floor's Storey saying which, so a bridge crosses over a tunnel on one cell. A Floor with
// its room Clear over it, dug under the ground or Standing on it at any height, is a room
// (Room, Dug): walled round its whole cells but where its Links lead, on into its storey or out
// by its Door, a [Gap] whoever walks in fits. An effect opens a Floor by altering its Allows, a
// Wall by its Keeps, to 0, and shuts a room's door by its Door. A Floor's
// Load bears no heavier body (unit.Mover.Weight); a Wall's [Gap] lets through whom it keeps off
// where the body fits, the cell admitting them.
//
// A [Stair] beside a Floor on its entity is the flight of steps that floor is come onto by from
// the level of its cell under it ([Built.Below]): its line from its foot to its head within the
// cell, straight or turning by quarter turns, of winders or over landings it runs level on
// ([StairPoints], Stair.Landings), rising evenly along the rest, its floor open over it;
// [Stair.Check] says what keeps one from being walked. A house's storeys are joined so, a
// flight a cell. [Doorways] beside a room's Floor say where its links into its storey's rooms
// open ([Doorway], up to [MaxDoorways]); without them each opens across the middle of its edge.
//
// # Now
//
// [Now] is the cell at a step as a rule gets it, run for every cell playing a role that obeys
// one: board.Around(0) acts on the cell, board.Around(n) on the rings round it.
//
// # Occupancy
//
// An [Occupancy] tracks who holds each cell, on which level and in which domains:
// [SingleOccupancy] lets one entity per domain in on each level, [MultipleOccupancy] any number.
//
// # Vocabulary
//
// Moments, for a role's rules: [Now] (every cell a step; places board.Around). Knobs, for an
// effect's Alter: [Ground], [Floor], [Wall], [Rail]. Beside a Floor: [Stair], [Doorways].
package cell

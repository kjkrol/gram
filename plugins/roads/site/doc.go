// Package site is what a road is on the ground and where one may run: as cells of a grid, laid
// cell after cell, and as a line of a map in metres, with its cross-section and its junctions.
// It runs no game, so the roads plugin and a map maker (gramap) keep one set of rules.
//
// # Route and Plan
//
// [Route] finds the cheapest way from cell to cell over a [Ground] under the [Rules], [Plan]
// turns a way into an [Estimate] (the cells, their links, the corners levelled and what it all
// comes to) or says why not ([Refusal]). A road is a cell.Way laid cell after cell. A Graded one
// lies as Transport Tycoon lays it (ground.RoadFits: level, or an even ramp straight up across
// opposite edges), a track follows the ground as it lies. The Rules are what the game allows,
// zero allowing nothing: how far a corner may be cut or filled and how much earth moved in all,
// how far from the road the levelling may ripple, how steep a ramp may be, whether a road may
// cross another, run over a bridge's deck or through a ford, how long one plan may be and
// whether it may end loose. Route prices a step by the slope the ground would have after the
// permitted levelling, so a road goes where the game would let it be built, and refuses a step
// the levelling cannot make fit; the levelling itself and its earth go into the Estimate. A
// [Planner] keeps Route's search for one road over one Ground, reads the ground anew on every
// route and allocates nothing once warm; [Leaps] add a map maker's bridges to the ways it may
// take.
//
// Plan levels the ground as gramap graded Madeira's roads, on a square and a hex grid alike:
// the corners the neighbouring cells share classed together where a road cell lies level and
// along the edges where it ramps, the ramps relaxed to the slope allowed, the ground round the
// road following within the shaping's step, the corners that may not move holding. The
// Estimate's corners are what grading the cells of its Ways in order leaves on the ground;
// [Estimate.Levelled] is one cell's corners as the plan leaves them.
//
// # Edits
//
// An [Edit] is a road a game builds over a level's features or razes off them; [Edited] makes
// the edits to the features in turn, a road laid sharing a point with the roads its ends lie on
// and, on the ground, those it crosses, a road razed cutting the roads that ran along it. A road
// laid and razed again leaves the level's own features as they were.
//
// # Network
//
// [NewNetwork] reads a level's roads (board/mapfile) under its [Table], the level's numbers for
// each highway or each kind of one ([Table.Section]: a driveway, a track of a grade), into a
// [Network] in metres: each road's [Across] from its highway and its tags (lanes, width, one
// way, its sidewalks, a strip of [Green] behind a kerb where its section keeps one; a track's
// way its own [Track]), the [Place]s its lines meet, end or
// change their cross-section at, the [Stretch]es between, and the [Junction]s the places
// gather into with the stretches too short to stand between them, or that their shapes leave
// less than a metre of, each shaped: its arms' ends, the kerbs round its corners by the
// mosaic's meetings, composed along its inner roads where it has several places, two arms
// whose carriageways reach into each other at their end lines meeting at one place amid their
// lines (where the outline would cross itself, one reaching into the other is enough), its
// outline and islands (an outline crossing itself still is its widest loop), a roundabout's
// ring cut into sectors where the land between two arms comes nearest its middle, that land
// the ring's (not between two places of the junction farther on), round the ground its
// carriageway's inner edge closes round where its kerbs close round no island. A road ending
// loose shorter than it is wide is a crumb of the map, no road. A stretch between two
// junctions is what is left between their end lines ([Stretch.Laid]), so another package
// lays a road as cells knowing no road. A network is the same wherever its map lies: a place
// it works out is kept on a grid of 1/256 m, and each place is met in its own frame.
//
// A road on a bridge over another road runs on a level of its own, one in a tunnel below, each
// level's junctions its own, a bridge's road keeping of a verge a kerb's width alone: such a road
// is no arm of a junction on the ground, its ends there are portals to the level it goes on on. A
// junction's ground ends at a portal on the line across its road there, never rounded on past it
// over what the other level passes over or under; an arm of a junction on another level ends where
// its carriageway begins to lie over (under) a road of the ground it crosses, no nearer than its
// corners need. A stretch between a junction and a joint where its road changes its cross-section
// keeps a body as long as its carriageway is wide, or the junction takes it whole. A level whose
// table has a section for pedestrian streets lays them, each one strip as wide as the street, and
// its [Square]s; a piece of pedestrian street across a square's own ground is the square's. What
// its table has no section for, the network leaves [Aside] and counts.
//
// A level whose table has a section for footways lays the map's pavement lines as [Footway]s, each
// along its line and as wide as the map or the section says, and tells [Walked] what became of
// every metre of them. A road's side has its pavement by the kerb where a footway lies on the kerb,
// nearer than the least land, which is then laid no second time ([Walked.Stood] the pieces another
// pavement stands for); none where one runs beside it farther off, within besideMost of the kerb,
// the land between a green strip; where none runs, as its tags and its highway say, a side tagged
// separate none. A road is cut into stretches where that changes. A footway is no road: it is cut
// where it lies on a junction's ground, a carriageway, a road's pavement that stands for it, a
// pedestrian street or a square, and its end there stands on what it meets ([FootEnd]), as does an
// end that meets something straight on within a few metres; where three or more meet one runs
// through and the rest end on its edge, two alike meeting alone are one, two of other widths end on
// each other. A section for steps lays the map's flights of steps alike, footways of their own
// ([Footway.Flight]) that never stand for a road's pavement, one meeting nothing to walk on at
// either end joining nothing and laid none ([Footway.Laid]); one for parking lays its car parks
// on the ground ([Network.Parks]), those under it, in a building of storeys, on a roof, along a
// carriageway's lane or beside it left out, and a service road within a car park is its ground.
//
// A level whose table has a section for crossings lays the map's [Crossing]s across the
// carriageways of the ground: where a crossing way crosses one, or a crossing node lies on one
// with no way's crossing near, a crossing as wide along the road as the map or the section says,
// at an arm's end line where it lies near one, at the nearest end line of its road where the map
// draws it on a junction's inner road, over the whole of a stretch too short for it and road
// either side; two of a stretch near each other are one. Each side is told what it meets past
// its kerb ([CrossSide]): the road's pavement, a link through a green strip to the footway
// beyond, a refuge through the land between roads to the kerb across, a square, the carriageway
// across, or nothing, a refuge and a carriageway across with no crossing of their road there
// nothing too; a crossing meeting nothing on a side joins nothing and is none, and so is
// one that would cost a board more than two cells, its own, a lane cut in two either side of it
// and a link's or a refuge's strip; [Crossed] tells what became of every crossing the map draws.
//
// The ground's [Kerb]s close round its [Land]s; a land too narrow anywhere for a pavement and
// a verge along either side is an islet, an island between roads. Along every kerb the
// network tells what lies across the land ([Facing]): where it lies nearer than the two
// sides' room for their pavements and verges together, the run is a [Reach], the land there
// none's verge but land between roads of its own, a pavement kept only where the two run side
// by side and it has room with the pavement across and the least land between; where the two
// meet at an angle, at a tip of the land, none. A footway running beside a kerb within
// besideMost of it makes the land between a reach too, whatever its width: a green strip.
package site

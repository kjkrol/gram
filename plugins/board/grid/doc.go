// Package grid is a board's topology. A [Grid] is what every grid answers: a cell's neighbours
// one by one (Degree, Toward), which of its own neighbours a cell is (Back), the step from a
// cell's middle to a neighbour's (StepOf), the edge they share (Portal), how wide the way
// between them is (PassageWidth), the places a walk passes through them (Through) and on its
// way into the next (Into), where a cell lies, how far apart two are, which cells a box covers
// and every cell in turn. A lattice's ways have no bound and its walks run straight to where
// they go, on their way to the next middle; a map's own cells are walked along their strips'
// lines, crossed where the walker is. A [Lattice] is a grid whose cells all share their
// directions, in columns and rows — the square grid and the hex one — and answers what only
// such a grid can: a direction's way back, offset and step wherever it starts, its corners,
// the coordinates (At, Coords); [LatticeOf] finds it.
// [DefaultGrids] makes a square or a hex lattice, or a [Mapped] grid of the cells round points a
// map laid in a level's tiles (DefaultGrids.Mosaic), each cell with neighbours of its own, found
// at a place through squares that are an index alone, and the storeys the level keeps of it
// under the roads off the ground (Mapped.Storeys): found over a place by their ways
// (StoreysOn), stepped between neighbours as their nodes lead (StoreyLeg, from the ground at
// the head StoreyHead tells) and walked along their ways (StoreyInto, StoreyThrough). A cell of
// it may be walled, a building's (Mapped.Walled): entered across the stretches it shares with
// its neighbours alone, squarely by their middles, and a walk across a cell under it goes
// round its corners, a metre off its walls. A [Roomed] lattice (DefaultGrids.Roomed,
// [RoomedOf]) keeps numbers past its cells for rooms hung on it ([Room], [RoomWay]): a room of
// a house standing anywhere over the cells is a cell of its own, entered by the house's door
// from the lattice's cell before its threshold and by doorways from the house's other rooms.
//
// Nothing outside a grid spells its neighbours out: [Way] and [Link] name the neighbour one cell
// is of another, [Nearest] the one a vector points to; on a lattice [Direction] names the
// direction of an offset, [Exit] and [Rim] where one leaves a cell, [Straight] the one links run
// straight through by. [ShapeOf] tells a default grid's [Shape].
package grid

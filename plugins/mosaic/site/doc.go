// Package site is how a network of roads in metres (roads/site) is laid on the mosaic's plane
// as a board: the points of its cells, each naming its group, and what each group is. It runs
// no game, so the mosaic plugin and a map maker (gramap) keep one set of rules.
//
// [Lay] lays every stretch of the ground's level and every junction of it. A strip across a
// road (a lane, a pavement by the kerb, the verge closing it) is rows of points standing as
// far either side of each of its edges, so the cells' edges lie on them, and is one cell from
// junction to junction, cut across every 400 m at most; every cut across, a junction's end
// line, a change of the cross-section or a cut of its length, is a straight line held by a
// pair of rows mirrored in it. A junction's middle is one cell within its outline, a
// roundabout's ring its sectors round its island. A point of one thing that would lie in
// another's gives way by the roads' rank; a cell the diagram leaves in pieces has its small
// pieces given to the neighbour they share the most edge with; a cell's neighbours are
// counted, never cut for.
//
// A [Board] is plain values: its [Point]s, its [Cell]s and its masks are written and read back
// as they are, and kept in a level's tiles as board/mapfile keeps a board ([Board.Kept]) with
// the version of the rules that laid it ([Rules]).
package site

// Package site is how a network of roads in metres (roads/site) is laid on the mosaic's plane
// as a board: the points of its cells, each naming its group, and what each group is. It runs
// no game, so the mosaic plugin and a map maker (gramap) keep one set of rules.
//
// [Lay] lays every stretch of the ground's level and every junction of it. A strip across a
// road (a lane, a track's way, a pavement by the kerb, the verge closing it) is rows of points
// standing as far either side of each of its edges, so the cells' edges lie on them, and is one
// cell from junction to junction, cut across every 400 m at most; every cut across, a
// junction's end line, a change of the cross-section or a cut of its length, is a straight
// line held by a pair of rows mirrored in it. A junction's middle is one cell within its
// outline, a roundabout's ring its sectors round its island, each cut held by a pair of rows
// however narrow the ring, an island too small for its rows its innermost point. A
// pedestrian street is one strip.
//
// A footway, a pavement the map draws as a line of its own, is one cell from end to end, cut
// every 400 m at most and where another ends on it, its verge beyond each edge but where a
// kerb's reach meets it: there the land between is a green strip, one cell along the kerbs of
// its land, cut where a footway's end comes onto a kerb. A footway's end on what it meets
// stands on a line across held by a pair of rows, its own and what it meets, over its width
// and its verges', a road it meets standing its whole cross-section's rows there; what of the
// land lies within its way gives way to it; a loose end is closed by its verge. A footway's
// cross-section stands whole wherever a kerb's rows across a green strip stand on it, and a
// road with a footway near its rows stands its points as close as beside another road. A
// flight of steps the network lays is laid as a footway is, its way and its verges one cell of
// its own kind.
//
// A crossing is one cell across its stretch's whole carriageway between two lines across the
// road, each held by a pair of rows mirrored in it; at an arm's end line it meets the junction's
// middle, and the pavements, verges and green strips beside it go on past it. Its kerbs are
// dropped: the pavement or the footway across its way stands at the carriageway's height,
// rising to its kerb along it either side at one in ten. Where the network
// tells a side a link, the footway's own cell goes on from the crossing's kerb straight across
// the green strip, the strip cut there; where it tells a refuge, the crossing's own cell goes on
// straight across the land between roads to the kerb across, the land's cells cut there, of two
// crossings facing each other across it the first's; each of these lines held by pairs of rows
// mirrored in it. A car park is laid as a square is, one cell of its own outline, its closing
// row its own, lying past every road's land, every junction's ground and every footway, a road's
// last row before it mirrored past its edge.
//
// A junction's outline holds its cells: a point of its middle near it has its mirror across
// it, of an arm's lane across an end line, and across a corner's kerb a station of the
// corner's rows at its foot, the kerb's own row as deep as the point where it stands nearer
// than the middle's row, so every edge of the land beyond stays on its pairs; a point of the
// land near a kerb has its own in the middle; an end line has a pair more beside each kerb its
// lanes' rows stand far from, and no other point of the middle stands nearer it than they do;
// a kerb's row folding on a tight bend is led in nearer the kerb, paired; against a road across
// with no land between, the junction's kerb is the line. Nothing of the middle stands past the
// outline and nothing of the land within it, its own or another road's; a junction no road
// leaves is closed round by a verge of its own.
//
// What stands beyond a kerb is told at each of its places by the network's reaches: its
// pavement and its verge where the land has room for them, else the land between roads, a
// separator, one cell of the land's (every 400 m along it at most) down to its tips and the
// noses where two roads part, held along both its edges by pairs of rows mirrored in them, as
// deep along an edge whichever side lays them and square to it,
// the pavement ending on a line across where it has no room, the land two kerbs face each
// other across one land's however the network walked it; with no land left, the two kerbs
// are one line amid it. An islet, an island between roads, is one cell of its own; a
// small block, no ground's point standing in it, one verge's. A square is a cell within the
// map's outline, held by pairs of rows either side of it, its kerb the edge where a road runs
// through it, no ground's point standing in it. A point of one thing that would lie in
// another's gives way by the roads' rank, but a verge's point standing in the verge of a road
// with the say is that verge's, its kerb held still, and no bank stands within another road's;
// a row folding back over its road on a bend is none. A cell's pieces and neighbours are the
// plane's, among the ground's own points of the game's ([Config.Terrain]): a cell left in
// pieces has its small pieces given to the neighbour they share the most edge with; a
// junction's middle of more than 32 neighbours is cut in two straight along the axis of its
// widest opposite arms through the mean of its places or one of them, held by a pair of rows
// mirrored in the cut, where both halves come under and stay whole; a road's strip's cell of
// more than 32 is cut amid its stations into the fewest runs that bring each under, none of
// its points moved.
//
// What closes a cell with nothing laid past it, a road's end meeting nothing, a cap, a loose
// footway's end, a square's or a car park's closing row and a junction's closing verge, is
// closed in the picture by a row of the bank past it, as a road's verge along it is. Where the
// ground beside a road lies higher or lower than the road, its bank has a foot on the ground
// as far past it as the ground lies off, a slope of one in one, as far as the ground's own
// points give way to the road; none folds over its road's bend, comes within a row's spacing
// of a car park or stands nearer another road's bank than its own. A slope three metres wide or
// more carries a row amid it, eight metres and more along from an end of its road's land, which
// gives way where its foot does.
//
// A board is the same wherever its map lies in the world: a line's rows are laid in the frame
// of its path's start, a place the board works out is kept on a grid of 1/256 m (what a
// float32 holds 65 km from the world's corner), the points near a junction's mirrors are met
// in the board's order and a square is filled on a grid from its own corner.
//
// A strip's cell, a lane, a pavement, a verge, a separator, a pedestrian street, a footway, a
// green strip, a track's way or steps, has a line through its middle as its rows were laid:
// at every station of the path they stand at, the place amid its rows there, in order along
// the path; of a cell laid along several, the one of the most stations and those going on
// past either end of it; of a cell at one station alone, the stretch of path its rows are laid
// along, through the station.
//
// A network's roads off the ground's level are no board's ([OffGround]): a bridge's stretch is
// a [Deck] and a tunnel's a tube, a straight line in height between its places, those where it
// ends or goes on to another level at the graded ground's height there, a road of the ground
// going on from it laid at it, those within a structure as far between as the stretches run;
// its strips across are [Band]s, and a tube opens where it meets the ground, a bridge or a dead
// end. A junction off the ground is a [Hub], its middle and its islands cut into triangles, its
// height its arms' at their end lines, between them the more the nearer. A tube is sunk under
// the roads of the ground passing over it, its mouths as deep as the roads going on from them
// can be lowered to them ([Deck.Sunk], what room it still lacks [Deck.Short]). The ground under
// a deck stands its clearance under it, growing from where the deck leaves the ground, and over
// a tube its room and cover, from behind its portal all along it, within its cross-section or
// its outline and a metre, a deck's side sloping up from there a metre a metre as far as 10 m
// out but on a road of the ground; a road of the ground passing under a deck is lowered along
// its own corridor to keep its room there, its own evening kept, and one going on to a sunk
// mouth to that mouth, the lowering falling off along it ([Cut]) ([Off.Held]); a board laid
// with them ([Config.Off])
// grades its roads by the ground and holds them so, and tells what became of every stretch
// and junction off the ground ([Report]'s Told).
//
// A network's roads on the ground are told as they are drawn too, for a level that lays them
// as bands of their own and its board of the ground alone ([OnGround]): a stretch a [Bed], its
// bands across between [Section]s along its line, at the ground's height on its line evened
// along it, level across, climbing no steeper than a road may (over steeper ground as much
// banked up over it as cut into it), lowered where it passes under a deck, no steeper either,
// or goes on to a sunk mouth, ending on the line of the deck or the tube it goes on to, capped
// where it ends at nothing; a junction a [Hub] as one off the ground is, its ground one
// plane its arms' beds are drawn onto, and a bed round each of its corners, the two arms'
// bands past their kerbs led by kind from the one's end to the other's, one an arm lacks
// running out to nothing, a
// kerb stepping across where a wide arm runs on into a narrow one run straight on to the
// other instead. What is walked is told so too: a footway and a flight of steps each a bed of
// its own ([Bed.Footway]; a flight's steps its [Bed.Treads]), an end that meets a pavement, a
// road's edge, another footway or a square standing on that edge at its height, one leading to
// a building's door laid up to its sill as a path, a flight of steps or both ([On.Stand]); a
// crossing a [Zebra] on its stretch's bed, what stands past the kerbs either side of it down
// at the carriageway's; a square and a car park each a [Plaza], its ground one plane no
// steeper than 3 %, those no farther apart than 6 m on one, a car park's bays lined. A road
// on a plaza or within 2 m of one stands at each of its places as the plaza's ground does,
// its bend onto it dying away along it and adding no more than 4 % to its climb; a junction
// an arm of which stands so lies on the plaza's plane, and a building with its door or a
// wall within 3 m of one has its floor at the plaza's height there. Within 8 m of a plaza
// whose plane the ground lies on, a road's bed, a footway's and a junction's corner lie flat
// as that plane, across too, with no kerb between their bands, their kerbs back over 4 m more.
// A footway within reach of a kerb or a plaza's edge lies on one surface spanned between
// the kerbs' tops and the plazas' edges, with no kerb of its own there, and the ground by a
// road's edge and a plaza's lies as high as the edge within 3 m of it, its own again 8 m off
// ([On.Ground]).
// Where a map's lines run nearer than their roads are wide the beds are laid to meet: a bed
// stops halfway to another leg of its own line and its bands fan round the corner of a bend
// tighter than they are wide, none turned over; a verge's outer edge is eased to the height of
// another road's ground lying just past it, and a footway stands as high as the square, the
// carriageway or the way laid before it that it lies on. What is left of such meetings
// [On.Flaws] counts, and what stands off a plaza it is by: a road or a building's floor off
// its ground, rules every map holds, a road coming to one steeper than a road climbs and a
// road or a footway within 8 m of one standing off its plane.
// [Profile] is how a road laid along a line climbs as its bed is laid: what a game building
// one prices its earth by.
//
// [EstatesOf] gathers a level's buildings into [Estates]: those no farther apart than a street
// is wide, the two whose ground lies nearest one plane first, while a plane no steeper than
// 5° lies within 0.3 m of the ground under them and between them, so an estate ends where
// the ground turns. Its squares and car parks it gathers into plateaus: those no farther
// apart than 6 m, the junctions by them, and those within 28 m of each other the ground
// would climb between steeper than a road does, on one plane no steeper than 3 %, the
// nearest the ground under them.
// [Estates.Level] is the ground levelled: on a plateau's plane on it and within 14 m of it,
// its own again 38 m off, or farther by as much as it takes to come back no steeper than
// 3 % more; elsewhere on the estate's plane within 12 m of what is of it, its own again
// 28 m off, between two estates from the one's plane to the other's, moved a metre at the
// most. A map maker lays its roads, squares and buildings over the ground levelled, which
// stand on the plane with it.
//
// A [Board] is plain values: its [Point]s, its [Cell]s with their lines and its masks are
// written and read back as they are, and kept in a level's tiles as board/mapfile keeps a
// board ([Board.Kept]) with the version of the rules that laid it ([Rules]).
package site

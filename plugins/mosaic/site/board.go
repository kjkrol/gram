package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
)

// Rules is the version of the rules a board is laid by: a change that moves a point of a board
// is a new version, and a board kept in a level's tiles by other rules is refused.
const Rules = 17

// Kind is what a cell of the board is, or what a point laid for the picture alone shows.
type Kind uint8

// The kinds: a road's lane, its pavement by the kerb and the verge closing it, a junction's
// middle, a roundabout's sector and an island within a junction; the bank, the ground a road
// keeps beside its verge, in the picture alone; the separator, land between kerbs too narrow
// for their verges, the islet, an island between roads, a square and a pedestrian street; a
// footway, a pavement the map draws as a line of its own, the green strip between it and a
// carriageway beside it, and a track's way; a crossing, its stretch's carriageway shared by
// traffic and pedestrians with the land between roads it goes on through, a flight of steps
// and a car park; and a building's floor, walled round.
const (
	Lane Kind = iota
	Pavement
	Verge
	Middle
	Sector
	Island
	Bank
	Separator
	Islet
	Square
	Pedestrian
	Footway
	Green
	Track
	Crossing
	Steps
	CarPark
	Building
	Kinds
)

func (k Kind) String() string {
	return [...]string{"lane", "pavement", "verge", "middle", "sector", "island", "bank",
		"separator", "islet", "square", "pedestrian street", "footway", "green strip",
		"track", "crossing", "steps", "car park", "building"}[k]
}

// Cell is what a group of the board's points is: its kind and whose it is, -1 where none.
type Cell struct {
	Kind Kind
	// Stretch and Strip are the network's stretch and the strip of its cross-section a road's
	// cell lies along, Junction a junction's.
	Stretch  int
	Strip    int
	Junction int
	// Piece is which of a strip's pieces the cell is from its path's start, a junction's
	// sector or island, a crossing's number in the network, or, of a cell of land no road's, a
	// footway's or a green strip's, its number among those of its kind.
	Piece int
}

// Point is a point of the board and what it shows in the picture.
type Point struct {
	plane.Point
	Kind Kind
	// the station of the view's own it stands at while the board is laid, 0 none; the station
	// it is laid at among every one, 0 none, and its row's offset there
	station int32
	laid    int32
	off     float32
}

// Board is a network's roads laid as points of a plane, and what laying them did.
type Board struct {
	// Points stand in full: the board's, each naming its group, the view's own between them
	// and the banks drawn alone. Plain are the roads told plainly for the coarse tolerances.
	Points []Point
	Plain  []Point
	// Cells[g-1] is what the group g is and Ways[g-1] the line through the middle of its strip
	// as its rows were laid along a path, from its start to its end, none for a cell of no such
	// strip; Masks are where the ground's own points give way.
	Cells  []Cell
	Ways   [][]geom.Vec
	Masks  [][]geom.Vec
	Report Report
}

// Report is what laying a board did, counted.
type Report struct {
	// Stretches and Junctions are those laid; Off those on another level, laid on none, and
	// Told what became of them, drawn by the ground (Config.Off) or why not.
	Stretches int
	Junctions int
	Off       int
	Told      map[string]int
	// Stopgaps are the junctions with no shape, laid as their ground alone; Cut the roads
	// that end inside another, cut back to clear it; Footways the footways laid.
	Stopgaps int
	Cut      int
	Footways int
	// Dropped counts the points that gave way to another thing's, by why.
	Dropped map[string]int
	// Pieces counts the cells the diagram left in pieces, by kind; of their pieces, Given went
	// to the neighbour they share the most edge with and Apart became cells of their own.
	// Merged counts the cells too small to stand that went to a neighbour whole.
	Pieces [Kinds]int
	Given  int
	Apart  int
	Merged int
	// Split counts the junctions' middles cut in two to bring their neighbours under 33,
	// Crowded the strips' cells cut into runs along their roads for it.
	Split   int
	Crowded int
	// Most is the most neighbours a cell has, Over16 and Over32 the cells with more.
	Most   int
	Over16 int
	Over32 int
}

// Config is how a board is laid over a ground.
type Config struct {
	// Ground is the ground's height at a place, Far the same told from afar, which the plain
	// roads take; nil, level at zero and Ground.
	Ground func(geom.Vec) float32
	Far    func(geom.Vec) float32
	// Terrain is the ground's own points of the game's over an area, which the cells' pieces
	// and neighbours are told among, asked of squares round the roads from several goroutines
	// at once; nil, none.
	Terrain func(area geom.AABB) []plane.Point
	// Area is the ground's extent, which no point lies past, nothing of the network far off it
	// laid; zero, none.
	Area geom.AABB
	// Off is the network's roads off the ground's level, which hold the heights Ground and Far
	// tell under and over them; nil, none.
	Off *Off
	// Beside are the lines the picture's own points will stand along once the board is laid,
	// a stream's bed's: within BesideReach of one a road's own stations all stand at Detail,
	// the bed's points lying nearer its edge than its stations stand apart elsewhere.
	Beside [][]geom.Vec
	// Keep is the tolerance the board's points stand to, the game's; Detail the coarsest the
	// view's own points between them stand at, each only as far as the drawing needs it; Plain
	// the tolerance the plain roads stand from.
	// Zero, 1, 0.25 and 1.5.
	Keep   float32
	Detail float32
	Plain  float32
}

func (c Config) filled() Config {
	if c.Ground == nil {
		c.Ground = func(geom.Vec) float32 { return 0 }
	}
	if c.Far == nil {
		c.Far = c.Ground
	}
	if c.Keep == 0 {
		c.Keep = 1
	}
	if c.Detail == 0 {
		c.Detail = 0.25
	}
	if c.Plain == 0 {
		c.Plain = 1.5
	}
	return c
}

// Lay lays a network's roads of the ground's level as a board: each strip of a stretch one
// cell from junction to junction, cut across every 400 m at most, each junction's middle one
// cell, a roundabout's ring its sectors round its island, the land too narrow for the kerbs'
// verges one cell of its own, a square within its outline, a footway one cell from end to end
// and the green strip between it and a kerb one, a cell left in pieces mended.
func Lay(n *roads.Network, cfg Config) *Board {
	b := newBuilder(n, cfg.filled())
	b.ground, b.far = cfg.Off.holding(b.ground), cfg.Off.holding(b.far)
	b.plan()
	for _, r := range b.roads {
		if r != nil {
			b.layRoad(r)
		}
	}
	for _, j := range b.juncs {
		if j != nil {
			b.layJunction(j)
		}
	}
	b.layJoints()
	b.laySquares()
	for _, f := range b.foots {
		if f != nil {
			b.layFootway(f)
		}
	}
	b.layPassages()
	b.clearRibbons()
	b.holdRibbons()
	b.clearRibbons()
	b.accept()
	b.plainSquares()
	b.mirrors()
	b.settle()
	b.compact()
	b.holdEdges()
	b.ways()
	return b.board
}

// cellOf is the group of a cell, made the first time it is asked for
func (b *builder) cellOf(c Cell) plane.Group {
	g, ok := b.groups[c]
	if !ok {
		b.board.Cells = append(b.board.Cells, c)
		g = plane.Group(len(b.board.Cells))
		b.groups[c] = g
	}
	return g
}

// compact numbers the groups anew, those left with no point of the game's gone: the picture's
// own points of such a group are of none
func (b *builder) compact() {
	used := make([]bool, len(b.board.Cells)+1)
	for _, p := range b.board.Points {
		if !p.Drawn {
			used[p.Group] = true
		}
	}
	renum := make([]plane.Group, len(b.board.Cells)+1)
	var cells []Cell
	for g := 1; g < len(used); g++ {
		if used[g] {
			cells = append(cells, b.board.Cells[g-1])
			renum[g] = plane.Group(len(cells))
		}
	}
	for i := range b.board.Points {
		b.board.Points[i].Group = renum[b.board.Points[i].Group]
	}
	b.board.Cells = cells
}

// graded is a road's height where it passes at: the ground's evened over a stretch round it
func graded(ground func(geom.Vec) float32) func(xy) float32 {
	return func(at xy) float32 {
		var sum float32
		n := 0
		for dx := -12.0; dx <= 12; dx += 6 {
			for dy := -12.0; dy <= 12; dy += 6 {
				sum += ground(xy{at.x + dx, at.y + dy}.vec())
				n++
			}
		}
		return sum / float32(n)
	}
}

// bounds is the area a board's points lie in, grown by a margin
func (b *Board) bounds(grow float32) geom.AABB {
	lo := geom.NewVec(float32(math.Inf(1)), float32(math.Inf(1)))
	hi := geom.NewVec(float32(math.Inf(-1)), float32(math.Inf(-1)))
	for _, p := range slices.Concat(b.Points, b.Plain) {
		lo = geom.NewVec(min(lo.X, p.At.X), min(lo.Y, p.At.Y))
		hi = geom.NewVec(max(hi.X, p.At.X), max(hi.Y, p.At.Y))
	}
	if lo.X > hi.X {
		return geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(1, 1))
	}
	return geom.NewAABB(lo.Sub(geom.NewVec(grow, grow)), hi.Add(geom.NewVec(grow, grow)))
}

// Kept is the board as a level's tiles keep it (board/mapfile), its groups the level's.
func (b *Board) Kept() *mapfile.Board {
	kept := func(ps []Point) []mapfile.BoardPoint {
		out := make([]mapfile.BoardPoint, len(ps))
		for i, p := range ps {
			out[i] = mapfile.BoardPoint{At: p.At, Height: p.Height, Keep: p.Keep, From: p.From,
				Drawn: p.Drawn, Step: p.Step, Group: uint32(p.Group), Kind: uint8(p.Kind)}
		}
		return out
	}
	out := &mapfile.Board{Rules: Rules, Points: kept(b.Points), Plain: kept(b.Plain),
		Masks: b.Masks, Cells: make([]mapfile.BoardCell, len(b.Cells))}
	for k, c := range b.Cells {
		out.Cells[k] = mapfile.BoardCell{Group: uint32(k + 1), Kind: uint8(c.Kind),
			Stretch: int32(c.Stretch), Strip: int32(c.Strip), Junction: int32(c.Junction),
			Piece: int32(c.Piece)}
		if k < len(b.Ways) {
			out.Cells[k].Way = b.Ways[k]
		}
	}
	return out
}

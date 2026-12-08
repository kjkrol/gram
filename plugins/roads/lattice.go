package roads

import (
	"log"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// lattice is the bed of a network over a board of squares or hexes: the cells each road's line
// runs through carry a way of the road's kind, wholly faded, so the board walks it and draws
// none, and the roads are drawn as bands of their own over the tiles
type lattice struct {
	p   *Plugin
	net *network
	// how many edits the cells and the bands hold, -1 none told yet; the ways laid, by cell
	edits int
	laid  map[cell.ID]cell.Way
	bands *bands
}

var _ bed = (*lattice)(nil)

func newLattice(p *Plugin, net *network) *lattice {
	return &lattice{p: p, net: net, edits: -1, laid: map[cell.ID]cell.Way{}, bands: newBands()}
}

func (l *lattice) want(*site.Edit) {}
func (l *lattice) step()           {}

func (l *lattice) restored() {
	l.edits = -1
	clear(l.laid)
}

func (l *lattice) edited(edits []site.Edit) {
	if l.edits == len(edits) {
		return
	}
	l.net.follow(edits)
	l.edits = len(edits)
	l.lay()
	n, err := site.NewNetwork(l.net.features, l.net.table)
	if err != nil {
		log.Printf("roads: the network not drawn: %v", err)
		return
	}
	l.bands.tell(msite.OnGround(n, l.net.ground, nil))
}

// lay has the cells the roads' lines run through carry their ways, and those no road runs
// through any more carry none
func (l *lattice) lay() {
	g := l.p.board.Read(0).Board().Grid
	ways := map[cell.ID]cell.Way{}
	for _, r := range l.net.roads {
		name, ok := l.p.cfg.Cells[r.Highway]
		if !ok || !onGround(r.Tags) {
			continue
		}
		kind, ok := l.p.board.Read(0).CellKinds().Get(name)
		if !ok {
			continue
		}
		width := 2 * l.net.wide(r.Highway, r.Tags)
		cells := through(g, r.Path)
		for i, c := range cells {
			w := ways[c]
			if w.Width < width {
				w.Kind, w.Width = kind, width
			}
			w.Fade = 1
			if i > 0 {
				w.Links |= linkTo(g, c, cells[i-1])
			}
			if i+1 < len(cells) {
				w.Links |= linkTo(g, c, cells[i+1])
			}
			ways[c] = w
		}
	}
	write := l.p.board.Write().Board()
	for c, was := range l.laid {
		if _, ok := ways[c]; !ok && l.p.board.Read(0).Board().Way(c) == was {
			write.SetWay(c, cell.Way{})
		}
	}
	for c, w := range ways {
		if l.p.board.Read(0).Board().Way(c) != w {
			write.SetWay(c, w)
		}
	}
	l.laid = ways
}

// through are the cells a line runs through, in its order, each once in a row
func through(g grid.Grid, line []geom.Vec) []cell.ID {
	var out []cell.ID
	put := func(at geom.Vec) {
		if c, ok := g.CellAt(at); ok && (len(out) == 0 || out[len(out)-1] != c) {
			out = append(out, c)
		}
	}
	for k := 1; k < len(line); k++ {
		a, b := line[k-1], line[k]
		if k == 1 {
			put(a)
		}
		step := max(g.CellSpan()/4, 0.25)
		n := max(1, int(math.Ceil(float64(dist(a, b)/step))))
		for i := 1; i <= n; i++ {
			t := float32(i) / float32(n)
			put(geom.NewVec(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t))
		}
	}
	return out
}

// linkTo is the link of c towards its neighbour to, none where they are no neighbours
func linkTo(g grid.Grid, c, to cell.ID) cell.Links {
	for i := range g.Degree(c) {
		if n, ok := g.Toward(c, i); ok && n == to {
			return 1 << i
		}
	}
	return 0
}

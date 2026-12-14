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
// runs through and those a square or a car park holds carry a way of its kind, wholly faded,
// so the board walks it and draws none, and the roads are drawn as bands of their own over
// the tiles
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

func (l *lattice) restored([]site.Edit) {
	l.edits = -1
	clear(l.laid)
}

func (l *lattice) edited(edits []site.Edit) {
	if l.edits == len(edits) {
		return
	}
	l.net.follow(edits)
	l.edits = len(edits)
	n, err := site.NewNetwork(l.net.features, l.net.table)
	if err != nil {
		log.Printf("roads: the network not drawn: %v", err)
		l.lay(nil, nil)
		return
	}
	on := msite.OnGround(n, l.net.ground, nil)
	l.lay(n, on)
	l.bands.tell(on)
}

// lay has the cells the roads' and the footways' lines run through and those a square or a
// car park holds carry their ways, a crossing's its own kind, and those nothing lies on any
// more carry none
func (l *lattice) lay(n *site.Network, on *msite.On) {
	g := l.p.board.Read(0).Board().Grid
	ways := map[cell.ID]cell.Way{}
	kindOf := func(section string) (cell.Kind, bool) {
		name, ok := l.p.cfg.Cells[section]
		if !ok {
			return cell.Kind{}, false
		}
		return l.p.board.Read(0).CellKinds().Get(name)
	}
	along := func(path []geom.Vec, kind cell.Kind, width float32) {
		cells := through(g, path)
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
	for _, r := range l.net.roads {
		if kind, ok := kindOf(r.Highway); ok && onGround(r.Tags) {
			along(r.Path, kind, 2*l.net.wide(r.Highway, r.Tags))
		}
	}
	if n != nil {
		for i := range n.Footways {
			f := &n.Footways[i]
			section := "footway"
			if f.Flight() {
				section = "steps"
			}
			if kind, ok := kindOf(section); ok {
				along(f.Path, kind, 2*f.Across.Half())
			}
		}
		for i := range on.Plazas {
			l.plaza(g, &on.Plazas[i], kindOf, ways)
		}
		// a crossing's cells last: across the carriageway, the road's ways there its kind
		if kind, ok := kindOf("crossing"); ok {
			for i := range on.Beds {
				b := &on.Beds[i]
				c0, c1 := b.Carriageway()
				for _, z := range b.Zebras {
					from, to := b.Sections[z.From].At, b.Sections[z.To].At
					for _, c := range through(g, []geom.Vec{
						mid(from[c0], to[c0]), mid(from[c1+1], to[c1+1])}) {
						if w, ok := ways[c]; ok {
							w.Kind = kind
							ways[c] = w
						}
					}
				}
			}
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

// plaza has the cells a square or a car park holds the middle of, and no line runs through,
// carry its way, each on to its neighbours the plaza holds too
func (l *lattice) plaza(g grid.Grid, p *msite.Plaza, kindOf func(string) (cell.Kind, bool),
	ways map[cell.ID]cell.Way) {
	section := "pedestrian"
	if p.Park >= 0 {
		section = "parking"
	}
	kind, ok := kindOf(section)
	if !ok || len(p.Outline) < 3 {
		return
	}
	box := geom.NewAABB(p.Outline[0], p.Outline[0])
	for _, v := range p.Outline {
		box.TopLeft = geom.NewVec(min(box.TopLeft.X, v.X), min(box.TopLeft.Y, v.Y))
		box.BottomRight = geom.NewVec(max(box.BottomRight.X, v.X), max(box.BottomRight.Y, v.Y))
	}
	held := map[cell.ID]bool{}
	g.CellsUnder(box, func(c cell.ID) {
		held[c] = holds(p.Outline, g.CellCenter(c))
	})
	for c, in := range held {
		if _, taken := ways[c]; !in || taken {
			continue
		}
		w := cell.Way{Kind: kind, Width: g.CellSpan(), Fade: 1}
		for i := range g.Degree(c) {
			if n, ok := g.Toward(c, i); ok && held[n] {
				w.Links |= 1 << i
			}
		}
		ways[c] = w
	}
}

// holds reports whether a place lies within a ring
func holds(ring []geom.Vec, at geom.Vec) bool {
	in := false
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		if (a.Y > at.Y) != (b.Y > at.Y) && at.X < a.X+(b.X-a.X)*(at.Y-a.Y)/(b.Y-a.Y) {
			in = !in
		}
	}
	return in
}

func mid(a, b geom.Vec) geom.Vec { return geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2) }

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

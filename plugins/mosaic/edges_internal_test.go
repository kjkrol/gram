package mosaic

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// TestTheKindsOfFunchalMeetWhereTheirRowsMeanThem lays Funchal's stretch and samples, every 10
// cm, the pavement's edge round every junction's corner and the kerb along every narrow land
// 5 cm either side: kinds swapped there are teeth, a point of one side standing between the
// other's pairs (by the rules before, 1 612 places of 6 299 and 167 of 6 410; what is left
// stands where a corner's kerb turns sharply, its land narrows or a footway meets it). Nothing
// drawn of a strip's kind reaches farther than 8 m from its point (before, a road's open end,
// a square's and a car park's closing row reached on to the ground's own points, 48 m).
func TestTheKindsOfFunchalMeetWhereTheirRowsMeanThem(t *testing.T) {
	m, err := Load(os.DirFS("../roads/site/testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const side = 592
	g := newGround(m, side, side)
	settled(g)
	ids, err := cellIDs(g, g.board)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[uid.UID64]site.Kind{}
	for gr, id := range ids {
		kinds[id] = g.board.Cells[gr-1].Kind
	}
	kindAt := func(x, y float64) (site.Kind, bool) {
		id, ok := g.plane.CellAt(geom.NewVec(float32(x), float32(y)))
		k, mine := kinds[id]
		return k, ok && mine
	}
	n := m.Roads
	corners, cornerTeeth := 0, 0
	for ji := range n.Junctions {
		j := &n.Junctions[ji]
		if j.Level != 0 || j.Refused != "" {
			continue
		}
		for ci, c := range j.Corners {
			end, on := n.Owner(ji, ci)
			walk := float64(n.Stretches[end.Stretch].Across.Walk(on))
			if walk == 0 {
				continue
			}
			// the land lies on the kerb's right
			everyAlong(c.Path, 1, 1, func(x, y, rx, ry float64) {
				in, ok := kindAt(x+rx*(walk-0.05), y+ry*(walk-0.05))
				out, ok2 := kindAt(x+rx*(walk+0.05), y+ry*(walk+0.05))
				if !ok || !ok2 || !walkOrVerge(in) || !walkOrVerge(out) {
					return
				}
				corners++
				if in != site.Pavement || out != site.Verge {
					cornerTeeth++
				}
			})
		}
	}
	kerbs, kerbTeeth := 0, 0
	for _, re := range n.Reaches {
		s := re.Kerb.Stretch
		if s < 0 || n.Stretches[s].Inner >= 0 || n.Stretches[s].Level != 0 {
			continue
		}
		half := float64(n.Stretches[s].Across.Half())
		out := 1.0
		if re.Kerb.Left {
			out = -1
		}
		path := n.Stretches[s].Laid()
		everyAlong(path, float64(re.From)+1, length(path)-float64(re.To)+1,
			func(x, y, rx, ry float64) {
				in, ok := kindAt(x+out*rx*(half-0.05), y+out*ry*(half-0.05))
				land, ok2 := kindAt(x+out*rx*(half+0.05), y+out*ry*(half+0.05))
				if !ok || !ok2 || land != site.Separator && land != site.Green ||
					in != site.Lane && in != site.Separator && in != site.Green {
					return
				}
				kerbs++
				if in != site.Lane {
					kerbTeeth++
				}
			})
	}
	if corners < 5000 || cornerTeeth > 560 || kerbs < 4000 || kerbTeeth > 20 {
		t.Errorf("of %d places along the corners' pavements' edges %d swapped, of %d along "+
			"narrow lands' kerbs %d", corners, cornerTeeth, kerbs, kerbTeeth)
	}
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(side, side))
	g.plane.Show(edge, DefaultTolerances[3])
	updated(g.plane)
	reach := 0.0
	g.plane.Walk(edge, func(c plane.Cell) {
		if k := kindOf(uint64(c.Origin)); k == Ground || k == Roadside {
			return
		}
		for _, v := range c.Poly {
			reach = math.Max(reach, math.Hypot(float64(v.X-c.At.X), float64(v.Y-c.At.Y)))
		}
	})
	if reach > 8 {
		t.Errorf("a cell of a strip's kind drawn %.1f m from its point", reach)
	}
}

func walkOrVerge(k site.Kind) bool { return k == site.Pavement || k == site.Verge }

func length(path []geom.Vec) float64 {
	var l float64
	for i := 1; i < len(path); i++ {
		l += math.Hypot(float64(path[i].X-path[i-1].X), float64(path[i].Y-path[i-1].Y))
	}
	return l
}

// everyAlong calls fn every 10 cm along a path, clear of its start and its end by so much,
// with the place and the way to its right
func everyAlong(path []geom.Vec, start, end float64, fn func(x, y, rx, ry float64)) {
	at := 0.0
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		l := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
		if l < 1e-9 {
			continue
		}
		dx, dy := float64(b.X-a.X)/l, float64(b.Y-a.Y)/l
		for s := math.Ceil(at*10) / 10; s < at+l; s += 0.1 {
			if s >= start && s <= length(path)-end {
				fn(float64(a.X)+dx*(s-at), float64(a.Y)+dy*(s-at), dy, -dx)
			}
		}
		at += l
	}
}

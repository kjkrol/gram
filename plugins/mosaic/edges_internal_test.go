package mosaic

import (
	"math"
	"os"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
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
			kerb := roads.Kerb{Stretch: -1, Junction: ji, Corner: ci}
			s := 0.9
			// the land lies on the kerb's right; where it is narrow and keeps no pavement the
			// pavement ends on a line across, and no edge of it is meant
			everyAlong(c.Path, 1, 1, func(x, y, rx, ry float64) {
				s += 0.1
				for _, re := range n.Reaches {
					if re.Kerb == kerb && float32(s) >= re.From && float32(s) <= re.To &&
						!re.At(float32(s)).Walk {
						return
					}
				}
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
	if corners < 5000 || cornerTeeth > 540 || kerbs < 4000 || kerbTeeth > 20 {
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

// TestACrossingsKerbsAreDropped draws Funchal's stretch at the standard scale: the pavement
// meets every crossing at its height, a centimetre apart at the most but where a footway's end
// stands by it or the world ends, rises from it along a ramp with no step and keeps its kerb
// along the lanes elsewhere (by the rules before, every one of 135 a kerb, 12 cm).
func TestACrossingsKerbsAreDropped(t *testing.T) {
	m, err := Load(os.DirFS("../roads/site/testdata/funchal"), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const side = 592
	g := newGround(m, side, side)
	settled(g)
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(side, side))
	g.plane.Show(edge, DefaultTolerances[3])
	updated(g.plane)
	type drawn struct {
		k       Kind
		step    uint32
		poly    []geom.Vec
		heights []float32
		over    []geom.Vec
	}
	var cells []drawn
	at := map[geom.Vec]int{}
	g.plane.Walk(edge, func(c plane.Cell) {
		at[c.At] = len(cells)
		cells = append(cells, drawn{kindOf(uint64(c.Origin)), c.Step, slices.Clone(c.Poly),
			slices.Clone(c.Heights), slices.Clone(c.Over)})
	})
	heightAt := func(c drawn, v geom.Vec) (float32, bool) {
		for k, u := range c.poly {
			if math.Hypot(float64(u.X-v.X), float64(u.Y-v.Y)) < 1e-3 {
				return c.heights[k], true
			}
		}
		return 0, false
	}
	var crossings, over, along, kerbs int
	var most float64
	var kerb []float64
	for _, c := range cells {
		for k := range c.poly {
			j, ok := at[c.over[k]]
			if !ok {
				continue
			}
			o := cells[j]
			face := 0.0
			for _, v := range []geom.Vec{c.poly[k], c.poly[(k+1)%len(c.poly)]} {
				a, ok1 := heightAt(c, v)
				b, ok2 := heightAt(o, v)
				if ok1 && ok2 {
					face = math.Max(face, math.Abs(float64(a-b)))
				}
			}
			v := c.poly[k]
			switch {
			case v.X < 15 || v.Y < 15 || v.X > side-15 || v.Y > side-15:
			case c.k == Crossing && o.k == Pavement:
				crossings++
				if face > 0.01 {
					over++
				}
				most = math.Max(most, face)
			case c.k == Pavement && o.k == Pavement && c.step != o.step:
				along++
			case c.k == Carriageway && o.k == Pavement:
				kerbs++
				kerb = append(kerb, face)
			}
		}
	}
	slices.Sort(kerb)
	if crossings < 120 || over > 12 || most > 0.04 || along > 0 || kerb[len(kerb)/2] < 0.11 {
		t.Errorf("of %d crossings' ends %d step past 1 cm, the most %.3f m; %d steps along the "+
			"pavement; the kerb along %d lanes' edges %.3f m", crossings, over, most, along,
			kerbs, kerb[len(kerb)/2])
	}
}

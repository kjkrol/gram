package site_test

import (
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// TestABoardIsTheSameWhereverItsMapLies lays small cuts of Madeira's level, roads/site's
// testdata/cases (© OpenStreetMap contributors, under the ODbL), their crossings, steps and car
// parks among them, at their own corner, a kilometre on, where they lie on the island and at a
// corner of no whole metre: as many cells of each kind every time, none in pieces, every point
// where it stood at the corner moved, within a centimetre.
func TestABoardIsTheSameWhereverItsMapLies(t *testing.T) {
	for _, c := range []struct {
		name string
		// at is the cut's corner on the island
		at geom.Vec
	}{
		{"beside-1", geom.NewVec(46320, 23841)},
		{"beside-2", geom.NewVec(37544, 31645)},
		{"beside-3", geom.NewVec(44324, 30365)},
		{"stubs", geom.NewVec(24970, 27572)},
		{"links", geom.NewVec(48768, 28885)},
		{"faial", geom.NewVec(44210, 15162)},
		{"loop", geom.NewVec(13370, 21437)},
		{"long-ring", geom.NewVec(35472, 31357)},
		{"machico", geom.NewVec(52342, 23596)},
		{"crossings", geom.NewVec(39600, 30704)},
		{"steps", geom.NewVec(39776, 30896)},
		{"car-park", geom.NewVec(39952, 30864)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := mapfile.Load(os.DirFS("../../roads/site/testdata/cases/"+c.name),
				"level.yaml")
			if err != nil {
				t.Fatal(err)
			}
			var home *site.Board
			for _, at := range []geom.Vec{{}, geom.NewVec(1000, 1000), c.at,
				geom.NewVec(20000.5, 9000.25)} {
				b := layAt(t, f, at)
				if n := inPieces(b); n > 0 {
					t.Errorf("at %v %d cells in pieces", at, n)
				}
				if home == nil {
					home = b
					continue
				}
				if k, h := kindsOf(b), kindsOf(home); k != h {
					t.Errorf("at %v cells of each kind %v, at the corner %v", at, k, h)
				}
				if len(b.Points) != len(home.Points) {
					t.Errorf("at %v %d points, at the corner %d", at, len(b.Points),
						len(home.Points))
					continue
				}
				for i, p := range b.Points {
					q := home.Points[i]
					d := math.Hypot(float64(p.At.X)-float64(at.X)-float64(q.At.X),
						float64(p.At.Y)-float64(at.Y)-float64(q.At.Y))
					if d > 0.01 || p.Kind != q.Kind || p.Drawn != q.Drawn ||
						cellOf(b, p) != cellOf(home, q) {
						t.Errorf("at %v the point %d of a %v stands %.3f m from where it "+
							"stood at the corner, of %+v there", at, i, p.Kind, d, cellOf(home, q))
						break
					}
				}
			}
		})
	}
}

// layAt lays a level's board with its roads moved to a corner
func layAt(t *testing.T, f *mapfile.File, at geom.Vec) *site.Board {
	features := make([]mapfile.Feature, len(f.Features))
	for i, ft := range f.Features {
		features[i] = ft
		features[i].Path = make([]geom.Vec, len(ft.Path))
		for k, v := range ft.Path {
			features[i].Path[k] = v.Add(at)
		}
	}
	// no size: a road the cut's border cuts ends alike wherever the cut lies
	n, err := roads.NewNetwork(features, roads.Table{Sections: f.Sections, Corner: f.Corner})
	if err != nil {
		t.Fatal(err)
	}
	return site.Lay(n, site.Config{Ground: func(v geom.Vec) float32 {
		return f.HeightAt(v.X-at.X, v.Y-at.Y)
	}})
}

func kindsOf(b *site.Board) [site.Kinds]int {
	var out [site.Kinds]int
	for _, c := range b.Cells {
		out[c.Kind]++
	}
	return out
}

func cellOf(b *site.Board, p site.Point) site.Cell {
	if p.Group == 0 {
		return site.Cell{Stretch: -1, Strip: -1, Junction: -1, Piece: -1}
	}
	return b.Cells[p.Group-1]
}

// inPieces counts the board's cells its own diagram leaves in pieces
func inPieces(b *site.Board) int {
	lo, hi := geom.NewVec(float32(math.Inf(1)), float32(math.Inf(1))),
		geom.NewVec(float32(math.Inf(-1)), float32(math.Inf(-1)))
	for _, p := range b.Points {
		lo = geom.NewVec(min(lo.X, p.At.X), min(lo.Y, p.At.Y))
		hi = geom.NewVec(max(hi.X, p.At.X), max(hi.Y, p.At.Y))
	}
	area := geom.NewAABB(lo.Sub(geom.NewVec(80, 80)), hi.Add(geom.NewVec(80, 80)))
	grouped := plane.New(area, 10, 1)
	grouped.Show(area, float32(math.NaN()))
	ids := map[plane.Group]uid.UID64{}
	for _, p := range b.Points {
		if !p.Drawn && p.Group != 0 {
			ids[p.Group] = grouped.Put(8, p.Point)[0]
		}
	}
	for grouped.Pending() {
		grouped.Update(math.MaxInt)
	}
	n := 0
	var rings [][]geom.Vec
	for _, id := range ids {
		rings = grouped.Rings(id, rings[:0])
		pieces := 0
		for _, r := range rings {
			a := 0.0
			for k := range r {
				q, s := r[k], r[(k+1)%len(r)]
				a += float64(q.X)*float64(s.Y) - float64(s.X)*float64(q.Y)
			}
			if a > 0 {
				pieces++
			}
		}
		if pieces > 1 {
			n++
		}
	}
	return n
}

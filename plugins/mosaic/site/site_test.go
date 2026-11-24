package site_test

import (
	"bytes"
	"encoding/gob"
	"math"
	"reflect"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

var table = roads.Table{Sections: map[string]mapfile.Section{
	"residential": {Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5},
	"service":     {Lanes: 1, Lane: 3, Verge: 1.5},
	"tertiary":    {Lanes: 2, Lane: 3.5, Walk: 1, Kerb: 0.15, Verge: 1},
	"pedestrian":  {Lanes: 1, Lane: 4, Verge: 1.5},
}, Corner: 5}

type line struct {
	highway string
	tags    map[string]string
	path    []geom.Vec
}

// laid is a board's points put into a plane of their own, and the group of each cell there
type laid struct {
	*plane.Plane
	group map[uid.UID64]plane.Group
}

// board lays a network of lines and puts the board's points into a plane of their own
func board(t *testing.T, lines ...line) (*roads.Network, *site.Board, laid) {
	t.Helper()
	var fs []mapfile.Feature
	for _, l := range lines {
		fs = append(fs, l.feature())
	}
	return boardOf(t, fs...)
}

func (l line) feature() mapfile.Feature {
	tags := map[string]string{"highway": l.highway}
	for k, v := range l.tags {
		tags[k] = v
	}
	return mapfile.Feature{Tags: tags, Shape: mapfile.Line, Path: l.path}
}

// boardOf lays a network of features and puts the board's points into a plane of their own
func boardOf(t *testing.T, fs ...mapfile.Feature) (*roads.Network, *site.Board, laid) {
	t.Helper()
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	b := site.Lay(n, site.Config{})
	area := geom.NewAABB(geom.NewVec(-200, -200), geom.NewVec(1400, 1400))
	p := laid{plane.New(area, 10, 1), map[uid.UID64]plane.Group{}}
	p.Show(area, float32(math.NaN()))
	for _, pt := range b.Points {
		if !pt.Drawn {
			p.group[p.Put(8, pt.Point)[0]] = pt.Group
		}
	}
	for p.Pending() {
		p.Update(math.MaxInt)
	}
	return n, b, p
}

// cellAt is the board's cell a place lies in, and whether one does
func cellAt(b *site.Board, p laid, at geom.Vec) (site.Cell, bool) {
	id, ok := p.CellAt(at)
	if g := p.group[id]; ok && g != 0 {
		return b.Cells[g-1], true
	}
	return site.Cell{}, false
}

func TestAStripIsACellFromEndToEndCutEvery400m(t *testing.T) {
	_, b, p := board(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(0, 100), geom.NewVec(1000, 100)}})
	kinds := map[site.Kind]int{}
	for _, c := range b.Cells {
		kinds[c.Kind]++
	}
	// two lanes, a pavement and a verge either side, each in three pieces
	if kinds[site.Lane] != 6 || kinds[site.Pavement] != 6 || kinds[site.Verge] != 6 ||
		len(b.Cells) != 18 {
		t.Fatalf("the road's cells are %v", kinds)
	}
	// across the road its strips' cells change on their edges, along it on the cuts
	for _, x := range []float32{50, 333.3, 500, 666.7, 950} {
		for _, s := range []struct {
			y    float32
			kind site.Kind
		}{{94.9, site.Verge}, {95.1, site.Pavement}, {96.9, site.Pavement},
			{97.1, site.Lane}, {99.9, site.Lane}, {100.1, site.Lane}, {102.9, site.Lane},
			{103.1, site.Pavement}, {104.9, site.Pavement}, {105.1, site.Verge}} {
			c, ok := cellAt(b, p, geom.NewVec(x, s.y))
			if !ok || c.Kind != s.kind {
				t.Errorf("at %g,%g a %v's cell, want a %v's", x, s.y, c.Kind, s.kind)
			}
		}
	}
	for _, cut := range []float32{1000.0 / 3, 2000.0 / 3} {
		for _, y := range []float32{96, 98.5, 101.5, 104} {
			a, _ := cellAt(b, p, geom.NewVec(cut-0.05, y))
			c, _ := cellAt(b, p, geom.NewVec(cut+0.05, y))
			if a.Piece+1 != c.Piece || a.Strip != c.Strip {
				t.Errorf("across the cut at %g, %g: %+v and %+v", cut, y, a, c)
			}
		}
	}
}

func TestACrossSectionsChangeIsACutAcross(t *testing.T) {
	n, b, p := board(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(100, 100)}},
		line{"residential", map[string]string{"lanes": "3"},
			[]geom.Vec{geom.NewVec(100, 100), geom.NewVec(200, 100)}},
	)
	if len(n.Stretches) != 2 {
		t.Fatalf("%d stretches, want two meeting end to end", len(n.Stretches))
	}
	// the lanes and pavements of either, a place every quarter of a metre across
	for y := float32(93.6); y <= 106.4; y += 0.25 {
		a, okA := cellAt(b, p, geom.NewVec(99.75, y))
		c, okC := cellAt(b, p, geom.NewVec(100.25, y))
		if !okA || !okC || a.Stretch == c.Stretch {
			t.Errorf("across the joint at %g: %+v and %+v", y, a, c)
		}
	}
}

func TestAJunctionsMiddleIsOneCellWithinItsOutline(t *testing.T) {
	n, b, p := board(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(0, 200), geom.NewVec(200, 200),
			geom.NewVec(400, 200)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 0), geom.NewVec(200, 200),
			geom.NewVec(200, 400)}},
		line{"service", nil, []geom.Vec{geom.NewVec(400, 200), geom.NewVec(400, 260)}},
	)
	middles := 0
	for _, c := range b.Cells {
		if c.Kind == site.Middle {
			middles++
		}
	}
	if len(n.Junctions) != 2 || b.Report.Junctions != 2 || middles != 2 ||
		b.Report.Stopgaps != 0 {
		t.Fatalf("of %d junctions %d laid, %d middles", len(n.Junctions), b.Report.Junctions,
			middles)
	}
	for ji, j := range n.Junctions {
		lo, hi := j.Outline[0], j.Outline[0]
		for _, v := range j.Outline {
			lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
			hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
		}
		inside, astray := 0, 0
		for x := lo.X; x <= hi.X; x += 0.25 {
			for y := lo.Y; y <= hi.Y; y += 0.25 {
				at := geom.NewVec(x, y)
				if d, in := depth(j.Outline, at); !in || d < 0.3 {
					continue
				}
				inside++
				if c, _ := cellAt(b, p, at); c.Kind != site.Middle || c.Junction != ji {
					astray++
				}
			}
		}
		if inside == 0 || astray > 0 {
			t.Errorf("the junction %d: %d of %d places within its outline in another cell",
				ji, astray, inside)
		}
	}
}

// depth is how far within a polygon a place lies, and whether it does
func depth(poly []geom.Vec, p geom.Vec) (float64, bool) {
	in := false
	best := math.Inf(1)
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, c := poly[i], poly[j]
		if (a.Y > p.Y) != (c.Y > p.Y) && p.X < (c.X-a.X)*(p.Y-a.Y)/(c.Y-a.Y)+a.X {
			in = !in
		}
		d := c.Sub(a)
		l2 := float64(d.X*d.X + d.Y*d.Y)
		t := 0.0
		if l2 > 0 {
			t = math.Max(0, math.Min(1, float64((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/l2))
		}
		best = math.Min(best, math.Hypot(float64(p.X-a.X)-t*float64(d.X),
			float64(p.Y-a.Y)-t*float64(d.Y)))
	}
	return best, in
}

func TestRoadsSideBySideLeaveNoCellInPieces(t *testing.T) {
	_, b, _ := board(t,
		line{"tertiary", nil, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(300, 100)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(20, 108), geom.NewVec(280, 113)}},
	)
	if b.Report.Given+b.Report.Apart == 0 {
		t.Errorf("no piece was mended: %+v", b.Report)
	}
	grouped := plane.New(geom.NewAABB(geom.NewVec(-200, -200), geom.NewVec(600, 600)), 10, 1)
	grouped.Show(geom.NewAABB(geom.NewVec(-200, -200), geom.NewVec(600, 600)),
		float32(math.NaN()))
	ids := map[plane.Group]uid.UID64{}
	for _, pt := range b.Points {
		if pt.Drawn {
			continue
		}
		ids[pt.Group] = grouped.Put(8, pt.Point)[0]
	}
	for grouped.Pending() {
		grouped.Update(math.MaxInt)
	}
	var rings [][]geom.Vec
	for g, id := range ids {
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
			t.Errorf("the cell %+v is in %d pieces", b.Cells[g-1], pieces)
		}
	}
}

func TestABoardIsWrittenAndReadBackAsItIs(t *testing.T) {
	_, b, _ := board(t,
		line{"residential", nil, []geom.Vec{geom.NewVec(0, 200), geom.NewVec(200, 200),
			geom.NewVec(400, 200)}},
		line{"residential", nil, []geom.Vec{geom.NewVec(200, 0), geom.NewVec(200, 200),
			geom.NewVec(200, 400)}},
	)
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(b); err != nil {
		t.Fatal(err)
	}
	var back site.Board
	if err := gob.NewDecoder(&buf).Decode(&back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Points, back.Points) || !reflect.DeepEqual(b.Cells, back.Cells) ||
		!reflect.DeepEqual(b.Masks, back.Masks) || !reflect.DeepEqual(b.Plain, back.Plain) {
		t.Errorf("the board read back differs")
	}
}

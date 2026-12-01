package site_test

import (
	"bytes"
	"encoding/gob"
	"maps"
	"math"
	"reflect"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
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

// TestAStripsCellHasItsLineAlongItsRoad lays a straight road of two lanes in three pieces:
// each strip's cell has a line from its piece's start to its end the way the road runs, within
// its strip across.
func TestAStripsCellHasItsLineAlongItsRoad(t *testing.T) {
	_, b, _ := board(t, line{"residential", nil,
		[]geom.Vec{geom.NewVec(0, 100), geom.NewVec(1000, 100)}})
	// how far off the road's line each kind's strip lies across, metres
	bands := map[site.Kind][2]float32{
		site.Lane: {0, 3}, site.Pavement: {3, 5}, site.Verge: {5, 6.5},
	}
	for g, c := range b.Cells {
		way := b.Ways[g]
		if len(way) < 2 {
			t.Errorf("the %v's cell %+v has no line", c.Kind, c)
			continue
		}
		band := bands[c.Kind]
		for k, u := range way {
			if off := f32.Abs(u.Y - 100); off <= band[0] || off >= band[1] {
				t.Errorf("the %v's cell %+v has its line's place %v %g m off the road's", c.Kind,
					c, u, off)
			}
			if k > 0 && u.X <= way[k-1].X {
				t.Errorf("the %v's cell %+v has its line run back at %v", c.Kind, c, u)
			}
		}
		if run := way[len(way)-1].X - way[0].X; run < 320 {
			t.Errorf("the %v's cell %+v has a line of %g m along its road's piece of 333 m",
				c.Kind, c, run)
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

func TestARingsSectorsArePartedWhereTheLandBetweenTwoArmsComesNearest(t *testing.T) {
	// a small roundabout a divided street enters, the land between its carriageways reaching
	// in to the ring off midway between their places
	tags := func(width string, more ...string) map[string]string {
		out := map[string]string{"oneway": "yes", "lanes": "1", "width": width,
			"sidewalk:left": "no", "sidewalk:right": "separate"}
		for i := 0; i+1 < len(more); i += 2 {
			out[more[i]] = more[i+1]
		}
		return out
	}
	ring := func(xy ...float32) mapfile.Feature {
		return line{"tertiary", tags("6.5", "junction", "roundabout"), vecs(xy...)}.feature()
	}
	way := func(highway, width string, xy ...float32) mapfile.Feature {
		return line{highway, tags(width), vecs(xy...)}.feature()
	}
	tb := table
	tb.Sections = maps.Clone(table.Sections)
	tb.Sections["tertiary"] = mapfile.Section{Lanes: 2, Lane: 3, Walk: 2, Kerb: 0.12, Verge: 1.5}
	n, err := roads.NewNetwork([]mapfile.Feature{
		ring(58.7, 56.8, 61.4, 55.3, 63.4, 53),
		ring(51.1, 55.3, 53.4, 56.6, 56, 57.1, 58.7, 56.8),
		ring(48.3, 46.8, 48.1, 49.1, 48.5, 51.4, 49.5, 53.6, 51.1, 55.3),
		ring(63.4, 53, 64.4, 50.3, 64.4, 47.4, 63.4, 44.7, 61.5, 42.5, 59, 41.1, 56.1, 40.6, 53.2,
			41.2, 50.1, 43.4, 48.3, 46.8),
		way("residential", "3", 61.5, 42.5, 60.5, 36.2, 56.3, 27.2, 46.8, 12.6),
		way("residential", "3", 46.8, 12.6, 51.8, 29.2, 52.8, 35.2, 53.2, 41.2),
		line{"residential", map[string]string{"lanes": "2", "sidewalk": "separate"},
			vecs(46.8, 12.6, 44.1, 7.4, 33.4, -14.9)}.feature(),
		way("tertiary", "4.5", 48.3, 46.8, 36.4, 50.1),
		way("tertiary", "4.5", 36.4, 50.1, 17, 56.2, 9.3, 60.8),
		way("tertiary", "4.5", 9.3, 60.8, 17.9, 61.2, 38.4, 57.6),
		way("tertiary", "4.5", 38.4, 57.6, 46.7, 55.5, 51.1, 55.3),
		way("tertiary", "5.5", 87.8, 116, 85.2, 103.5, 81.8, 93.4, 77.6, 81.5, 68, 61.3),
		way("tertiary", "5.5", 68, 61.3, 63.4, 53),
		way("tertiary", "5", 58.7, 56.8, 66.1, 71.9),
		way("tertiary", "5", 66.1, 71.9, 71.5, 83.2, 75.3, 94.1, 78.3, 104.6, 79.6, 112.3),
	}, tb)
	if err != nil {
		t.Fatal(err)
	}
	b := site.Lay(n, site.Config{})
	if k := b.Report.Pieces[site.Sector]; k != 0 {
		t.Errorf("%d of the ring's sectors in pieces", k)
	}
}

func TestAMiddleOfMoreNeighboursThanACellMayHaveIsCutInTwoAlongItsArms(t *testing.T) {
	// eight streets meeting at one place, each with its pavements and verges
	var ls []line
	for k := range 8 {
		a := float64(k) * math.Pi / 4
		end := geom.NewVec(float32(500+150*math.Cos(a)), float32(500+150*math.Sin(a)))
		ls = append(ls, line{"residential", nil, []geom.Vec{geom.NewVec(500, 500), end}})
	}
	_, b, p := board(t, ls...)
	if b.Report.Over32 != 0 || b.Report.Split != 1 {
		t.Fatalf("cells over 32 neighbours %d (the most %d), middles cut %d", b.Report.Over32,
			b.Report.Most, b.Report.Split)
	}
	// the cut runs straight through the place along one pair of opposite arms
	straight := 0
	for k := range 4 {
		a := float64(k) * math.Pi / 4
		way, side := [2]float64{math.Cos(a), math.Sin(a)}, [2]float64{-math.Sin(a), math.Cos(a)}
		at := func(s, o float64) geom.Vec {
			return geom.NewVec(float32(500+way[0]*s+side[0]*o), float32(500+way[1]*s+side[1]*o))
		}
		ok := true
		for s := -4.0; s <= 4; s += 0.5 {
			l, r := groupAt(b, p, at(s, 0.2)), groupAt(b, p, at(s, -0.2))
			ok = ok && l != r && l != 0 && r != 0 && b.Cells[l-1].Kind == site.Middle &&
				b.Cells[r-1].Kind == site.Middle
		}
		if ok {
			straight++
		}
	}
	if straight != 1 {
		t.Errorf("the middle's halves part straight along %d of the four axes", straight)
	}
}

func TestABanksFootMeetsTheGroundAtOneInOne(t *testing.T) {
	// a road along a hillside rising a half across it: the ground 3 m past the bank's crest
	// lies higher than the road by more than a metre
	n, err := roads.NewNetwork([]mapfile.Feature{line{"service", nil,
		[]geom.Vec{vec(0, 100), vec(200, 100)}}.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	hill := func(at geom.Vec) float32 { return 0.5 * (at.Y - 100) }
	b := site.Lay(n, site.Config{Ground: hill})
	feet := 0
	for _, p := range b.Points {
		if p.Kind != site.Bank || p.At.X < 50 || p.At.X > 150 || p.At.Y < 104 {
			continue
		}
		// the crest stands at the road's height, the foot on the ground as far past it
		if math.Abs(float64(p.Height-hill(p.At))) > 0.05 {
			continue
		}
		feet++
		if rise, run := float64(p.Height), float64(p.At.Y-100)-4; rise > run+0.05 {
			t.Errorf("a bank's foot at %v rises %.2f m over %.2f m past its crest", p.At, rise,
				run)
		}
	}
	if feet == 0 {
		t.Errorf("no bank's foot stands on the hillside")
	}
}

func TestABanksFootStandsOffACarParkAndFoldsOverNoBend(t *testing.T) {
	// a street along a hillside rising across it, a car park past its verge from y 109: the
	// foot, as far past the crest as the ground lies off, would stand within the car park
	park := mapfile.Feature{Tags: map[string]string{"amenity": "parking", "parking": "surface"},
		Shape: mapfile.Area, Path: vecs(100, 109, 200, 109, 200, 140, 100, 140)}
	n, err := roads.NewNetwork([]mapfile.Feature{line{"residential", nil,
		vecs(0, 100, 150, 100, 300, 100)}.feature(), park}, walkTable)
	if err != nil {
		t.Fatal(err)
	}
	hill := func(at geom.Vec) float32 { return 0.5 * (at.Y - 100) }
	b := site.Lay(n, site.Config{Ground: hill})
	for _, p := range b.Points {
		if p.Kind == site.Bank && p.At.X > 105 && p.At.X < 195 && p.At.Y > 109-0.6 &&
			p.At.Y < 139 {
			t.Errorf("a bank's point at %v within a row's spacing of the car park", p.At)
		}
	}
	// a service road turning back round a bend 5 m across on a hill peaked within it: the foot
	// on the inside would stand past the bend's middle, nearer the road's other leg
	var path []geom.Vec
	path = append(path, vec(0, 100), vec(100, 100))
	for a := -75.0; a <= 75; a += 15 {
		r := a * math.Pi / 180
		path = append(path, vec(100+5*float32(math.Cos(r)), 105+5*float32(math.Sin(r))))
	}
	path = append(path, vec(100, 110), vec(0, 110))
	n, err = roads.NewNetwork([]mapfile.Feature{line{"service", nil, path}.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	peak := func(at geom.Vec) float32 {
		return 4 - 0.5*float32(math.Hypot(float64(at.X-100), float64(at.Y-105)))
	}
	b = site.Lay(n, site.Config{Ground: peak})
	off := func(p geom.Vec) float64 {
		best := math.Inf(1)
		for k := 1; k < len(path); k++ {
			a, c := path[k-1], path[k]
			d := c.Sub(a)
			s := math.Max(0, math.Min(1, float64((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/
				float64(d.X*d.X+d.Y*d.Y)))
			best = math.Min(best, math.Hypot(float64(p.X-a.X)-s*float64(d.X),
				float64(p.Y-a.Y)-s*float64(d.Y)))
		}
		return best
	}
	verge := 0.0
	for _, p := range b.Points {
		if p.Kind == site.Verge {
			verge = math.Max(verge, off(p.At))
		}
	}
	for _, p := range b.Points {
		if p.Kind == site.Bank && off(p.At) < verge-0.35 && p.At.X > 90 {
			t.Errorf("a bank's point at %v %.2f m off the road, within its verge's %.2f m",
				p.At, off(p.At), verge)
		}
	}
}

func TestABanksSlopeCarriesARowAmidItGivingWayAsItsFootDoes(t *testing.T) {
	// a road along a hillside rising 0.7 across it: the bank's crest 4 m off the road, its
	// foot 6.5 m past it at the most, the row amid them 7.25 m off
	hill := func(at geom.Vec) float32 { return 0.7 * (at.Y - 100) }
	amid := func(b *site.Board, y float32) (in, ends int) {
		for _, p := range b.Points {
			if p.Kind == site.Bank && math.Abs(float64(p.At.Y-y)) < 0.2 {
				if p.At.X < 8 || p.At.X > 192 {
					ends++
				} else {
					in++
				}
			}
		}
		return in, ends
	}
	n, err := roads.NewNetwork([]mapfile.Feature{line{"service", nil,
		[]geom.Vec{vec(0, 100), vec(200, 100)}}.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	in, ends := amid(site.Lay(n, site.Config{Ground: hill}), 107.25)
	if in < 20 || ends > 0 {
		t.Errorf("the slope carries %d points amid it, %d within 8 m of the road's ends", in,
			ends)
	}
	// another road 20 m up the hill: either's foot stands nearer the other's bank than its own
	// crest and gives way, and the row amid the slope with it
	n, err = roads.NewNetwork([]mapfile.Feature{line{"service", nil,
		[]geom.Vec{vec(0, 100), vec(200, 100)}}.feature(), line{"service", nil,
		[]geom.Vec{vec(0, 120), vec(200, 120)}}.feature()}, table)
	if err != nil {
		t.Fatal(err)
	}
	if in, _ := amid(site.Lay(n, site.Config{Ground: hill}), 107.25); in > 0 {
		t.Errorf("%d points amid a slope whose foot gave way", in)
	}
}

// A bank told plainly is drawn as the land: on the other carriageway of two running side by
// side it tore that road to pieces wherever a metre spans under 2.5 pixels.
func TestAPlainRoadsBanksGiveWayOnAnotherRoadsRows(t *testing.T) {
	_, b, _ := board(t,
		line{"tertiary", nil, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(300, 100)}},
		line{"tertiary", nil, []geom.Vec{geom.NewVec(0, 108), geom.NewVec(300, 108)}},
	)
	lanes, outer := 0, 0
	for _, p := range b.Plain {
		if p.At.X < 5 || p.At.X > 295 {
			continue
		}
		switch {
		case p.Kind == site.Lane:
			lanes++
		case p.Kind == site.Bank && p.At.Y > 95 && p.At.Y < 113:
			t.Errorf("a bank told plainly at %v, on the roads' own rows", p.At)
		case p.Kind == site.Bank:
			outer++
		}
	}
	if lanes == 0 || outer == 0 {
		t.Errorf("the roads told plainly: %d lanes' points, %d banks' beyond them", lanes, outer)
	}
}

// A stream's bed is laid in the picture after the board, its points nearer a road's edge than
// its stations 12 m apart hold: beside its line the road's own stations between them stand.
func TestARoadsOwnStationsStandBesideALineOfThePicturesToCome(t *testing.T) {
	n, err := roads.NewNetwork([]mapfile.Feature{
		line{"residential", nil, []geom.Vec{geom.NewVec(0, 100), geom.NewVec(600, 100)}}.feature(),
	}, table)
	if err != nil {
		t.Fatal(err)
	}
	stream := []geom.Vec{geom.NewVec(0, 112), geom.NewVec(300, 112)}
	held := func(b *site.Board, from, to float32) int {
		count := 0
		for _, p := range b.Points {
			if p.Drawn && p.Keep == 0.25 && p.At.X > from && p.At.X < to &&
				p.At.Y > 97 && p.At.Y < 103 {
				count++
			}
		}
		return count
	}
	plain := site.Lay(n, site.Config{})
	beside := site.Lay(n, site.Config{Beside: [][]geom.Vec{stream}})
	if a, b := held(plain, 30, 270), held(beside, 30, 270); b < a+60 {
		t.Errorf("beside the line %d of the lanes' own points stand at every tolerance of the "+
			"standard scale, %d with no line", b, a)
	}
	if a, b := held(plain, 350, 570), held(beside, 350, 570); a != b {
		t.Errorf("past the line's end %d of the lanes' own points stand, %d with no line", b, a)
	}
	if len(plain.Cells) != len(beside.Cells) {
		t.Errorf("the line moved the cells: %d, %d with none", len(beside.Cells),
			len(plain.Cells))
	}
}

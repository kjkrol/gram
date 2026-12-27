package mosaic

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func freeRect(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{
		geom.NewVec(x0, y0),
		geom.NewVec(x1, y0),
		geom.NewVec(x1, y1),
		geom.NewVec(x0, y1),
	}
}

func freeTurned(mid geom.Vec, w, h, angle float64) []geom.Vec {
	c, s := math.Cos(angle), math.Sin(angle)
	var out []geom.Vec
	for _, d := range [4][2]float64{{-w, -h}, {w, -h}, {w, h}, {-w, h}} {
		x, y := d[0]/2, d[1]/2
		out = append(out, geom.NewVec(mid.X+float32(x*c-y*s), mid.Y+float32(x*s+y*c)))
	}
	return out
}

// freeChecked holds every piece convex and turning left, their portals told both ways and the
// pieces covering what is free, and gives the pieces' groups joined by portals
func freeChecked(t *testing.T, pieces []freePiece, raw int, err error, free float64) [][]int {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(pieces) == 0 || len(pieces) > raw {
		t.Fatalf("%d pieces of %d cut", len(pieces), raw)
	}
	var all float64
	for i, p := range pieces {
		a := area2(p.ring)
		if a <= 0 || !convex(p.ring) {
			t.Errorf("piece %d not convex turning left: %v", i, p.ring)
		}
		all += a
		for _, w := range p.portals {
			back := false
			for _, v := range pieces[w.to].portals {
				back = back || v.to == i && v.width == w.width
			}
			if !back {
				t.Errorf("piece %d's portal to %d not told back", i, w.to)
			}
		}
	}
	if math.Abs(all-free) > 0.05 {
		t.Errorf("pieces cover %.3f, free %.3f", all, free)
	}
	group := make([]int, len(pieces))
	for i := range group {
		group[i] = -1
	}
	var groups [][]int
	for i := range pieces {
		if group[i] >= 0 {
			continue
		}
		g := len(groups)
		groups = append(groups, nil)
		group[i] = g
		for q := []int{i}; len(q) > 0; q = q[1:] {
			groups[g] = append(groups[g], q[0])
			for _, w := range pieces[q[0]].portals {
				if group[w.to] < 0 {
					group[w.to] = g
					q = append(q, w.to)
				}
			}
		}
	}
	return groups
}

func freeAt(pieces []freePiece, p geom.Vec) int {
	for i, piece := range pieces {
		if inRings([][]geom.Vec{piece.ring}, p) {
			return i
		}
	}
	return -1
}

func freeRimmed(pieces []freePiece, of []int) float64 {
	var long float64
	for _, i := range of {
		for _, r := range pieces[i].rims {
			long += dist64(r[0], r[1])
		}
	}
	return long
}

func freeCovered(pieces []freePiece, of []int) float64 {
	var a float64
	for _, i := range of {
		a += area2(pieces[i].ring)
	}
	return a
}

func TestFreePiecesRingAHouseInTheMiddle(t *testing.T) {
	cell := freeRect(1000, 2000, 1100, 2100)
	house := freeTurned(geom.NewVec(1050, 2050), 10, 20, math.Pi/6)
	pieces, raw, err := freeOf(cell, [][]geom.Vec{house})
	g := float64(freeSlack)
	groups := freeChecked(t, pieces, raw, err, 10000-(10+2*g)*(20+2*g))
	if len(groups) != 1 {
		t.Fatalf("%d groups, want the pieces round the house one", len(groups))
	}
	if long := freeRimmed(pieces, groups[0]); math.Abs(long-400) > 0.01 {
		t.Errorf("the pieces lie along %.3f of the cell's outline, want 400", long)
	}
	if freeAt(pieces, geom.NewVec(1050, 2050)) >= 0 {
		t.Error("a piece under the house")
	}
}

func TestFreePiecesOfTwoOverlappingHouses(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	houses := [][]geom.Vec{freeRect(30, 30, 50, 60), freeRect(40, 45, 70, 55)}
	pieces, raw, err := freeOf(cell, houses)
	g := float64(freeSlack)
	built := (20+2*g)*(30+2*g) + (30+2*g)*(10+2*g) - (10+2*g)*(10+2*g)
	if groups := freeChecked(t, pieces, raw, err, 10000-built); len(groups) != 1 {
		t.Errorf("%d groups, want one", len(groups))
	}
}

func TestFreePiecesOfAHouseAcrossTheCellsEdge(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	pieces, raw, err := freeOf(cell, [][]geom.Vec{freeRect(90, 40, 110, 50)})
	g := float64(freeSlack)
	groups := freeChecked(t, pieces, raw, err, 10000-(10+g)*(10+2*g))
	if len(groups) != 1 {
		t.Fatalf("%d groups, want one", len(groups))
	}
	if long := freeRimmed(pieces, groups[0]); math.Abs(long-(390-2*g)) > 0.01 {
		t.Errorf("the pieces lie along %.3f of the cell's outline, want %.3f", long, 390-2*g)
	}
}

func TestFreePiecesOfATerraceCuttingTheCellInTwoJoinNoneAcross(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	var terrace [][]geom.Vec
	for x := float32(-5); x < 100; x += 21 {
		terrace = append(terrace, freeRect(x, 45, x+22, 55))
	}
	pieces, raw, err := freeOf(cell, terrace)
	g := float64(freeSlack)
	groups := freeChecked(t, pieces, raw, err, 10000-100*(10+2*g))
	if len(groups) != 2 {
		t.Fatalf("%d groups, want the two sides", len(groups))
	}
	below, above := freeAt(pieces, geom.NewVec(50, 20)), freeAt(pieces, geom.NewVec(50, 80))
	for _, side := range groups {
		in := map[int]bool{}
		for _, i := range side {
			in[i] = true
		}
		if in[below] && in[above] {
			t.Error("a way across the terrace")
		}
		if got := freeCovered(pieces, side); math.Abs(got-50*(90-2*g)) > 0.05 {
			t.Errorf("a side covers %.3f, want %.3f", got, 50*(90-2*g))
		}
	}
}

func TestFreePiecesTellAGapNarrowerThanAWalkerByItsPortals(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	houses := [][]geom.Vec{freeRect(20, 40, 49.6, 60), freeRect(50, 40, 80, 60)}
	pieces, raw, err := freeOf(cell, houses)
	g := float64(freeSlack)
	freeChecked(t, pieces, raw, err, 10000-(59.6+4*g)*(20+2*g))
	gap := freeAt(pieces, geom.NewVec(49.8, 50))
	if gap < 0 {
		t.Fatal("no piece in the gap")
	}
	if len(pieces[gap].portals) == 0 {
		t.Fatal("the gap joins nothing")
	}
	for _, w := range pieces[gap].portals {
		if w.width >= 1 {
			t.Errorf("a portal out of the gap %.3f wide", w.width)
		}
	}
}

func TestFreePiecesOfAYardShutInByHousesHaveNoWayOut(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	houses := [][]geom.Vec{
		freeRect(30, 30, 70, 35),
		freeRect(30, 65, 70, 70),
		freeRect(30, 30, 35, 70),
		freeRect(65, 30, 70, 70),
	}
	pieces, raw, err := freeOf(cell, houses)
	g := float64(freeSlack)
	yard := (30 - 2*g) * (30 - 2*g)
	groups := freeChecked(t, pieces, raw, err, 10000-(40+2*g)*(40+2*g)+yard)
	in := freeAt(pieces, geom.NewVec(50, 50))
	if in < 0 || len(groups) != 2 {
		t.Fatalf("yard %d, %d groups, want the yard and what is round the houses", in,
			len(groups))
	}
	for _, group := range groups {
		if !slices.Contains(group, in) {
			continue
		}
		if got := freeCovered(pieces, group); math.Abs(got-yard) > 0.05 {
			t.Errorf("the yard covers %.3f, want %.3f", got, yard)
		}
		if long := freeRimmed(pieces, group); long > 0 {
			t.Errorf("the yard lies along %.3f of the cell's outline", long)
		}
	}
}

func TestFreePiecesOfACellNotConvex(t *testing.T) {
	cell := []geom.Vec{
		geom.NewVec(0, 0),
		geom.NewVec(100, 0),
		geom.NewVec(100, 40),
		geom.NewVec(40, 40),
		geom.NewVec(40, 100),
		geom.NewVec(0, 100),
	}
	pieces, raw, err := freeOf(cell, [][]geom.Vec{freeRect(30, 30, 50, 50)})
	// the house stands over the corner going in, a quarter of it off the cell
	g := float64(freeSlack)
	built := (20+2*g)*(20+2*g) - (10+g)*(10+g)
	if groups := freeChecked(t, pieces, raw, err, 6400-built); len(groups) != 1 {
		t.Errorf("%d groups, want one", len(groups))
	}
}

func TestFreePiecesBeforeATerraceOfFrontsOffsetAreNoSlivers(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	var terrace [][]geom.Vec
	for k := range 5 {
		x, y := 20+12*float32(k), 40+0.05*float32(k)
		terrace = append(terrace, freeRect(x, y, x+12, y+15))
	}
	pieces, raw, err := freeOf(cell, terrace)
	if groups := freeChecked(t, pieces, raw, err, freeOfArea(cell, terrace)); len(groups) != 1 {
		t.Errorf("%d groups, want one", len(groups))
	}
	for i, p := range pieces {
		if b := freeAcross(p.ring); b < 0.05 {
			t.Errorf("piece %d %.4f across: %v", i, b, p.ring)
		}
	}
}

func TestFreeGroundOfTwoHousesSharingAWallIsOneHole(t *testing.T) {
	cell := freeRect(0, 0, 100, 100)
	houses := [][]geom.Vec{freeRect(30, 40, 50, 60), freeRect(50, 40, 70, 60)}
	parts, broken := freeGround(freeXYs(cell), freeBlocks(houses, geom.Vec{}, cell))
	if broken != 0 || len(parts) != 1 || len(parts[0].holes) != 1 {
		t.Fatalf("%d parts, %d broken, want one with one hole", len(parts), broken)
	}
	if h := parts[0].holes[0]; len(h) != 4 {
		t.Errorf("the hole has %d corners, want 4: %v", len(h), h)
	}
}

// freeOfArea is the area of a cell less the buildings taken out by freeSlack, by the free
// ground's own rings
func freeOfArea(cell []geom.Vec, buildings [][]geom.Vec) float64 {
	parts, _ := freeGround(freeXYs(cell), freeBlocks(buildings, geom.Vec{}, cell))
	var a float64
	for _, p := range parts {
		a += freeArea(p.outer)
		for _, h := range p.holes {
			a += freeArea(h)
		}
	}
	return a
}

// two houses of Funchal whose facing walls lie a centimetre apart at a slant: a wall taken as
// lying on the other within a millimetre left a stretch of the free ground's edge meeting none
func TestFreeEdgesOfTwoFacingWallsAtASlantAllMeet(t *testing.T) {
	cell := freeRect(40, -90, 70, -60)
	houses := [][]geom.Vec{
		{
			geom.NewVec(51.661194, -79.06775),
			geom.NewVec(53.032288, -81.41931),
			geom.NewVec(59.879944, -77.43494),
			geom.NewVec(63.30182, -75.44275),
			geom.NewVec(61.93463, -73.08728),
			geom.NewVec(58.50885, -75.07947),
			geom.NewVec(55.086975, -77.071655),
		},
		{
			geom.NewVec(47.87213, -72.36853),
			geom.NewVec(49.794006, -75.677124),
			geom.NewVec(51.719788, -78.98572),
			geom.NewVec(54.743225, -77.227905),
			geom.NewVec(63.80963, -71.95056),
			geom.NewVec(59.961975, -65.333374),
			geom.NewVec(56.938538, -67.09119),
			geom.NewVec(50.891663, -70.61072),
		},
	}
	edges := freeEdges(freeXYs(cell), freeBlocks(houses, geom.Vec{}, cell))
	for _, e := range edges {
		met := false
		for _, f := range edges {
			met = met || math.Hypot(f[0].x-e[1].x, f[0].y-e[1].y) <= freeMeet
		}
		if !met {
			t.Errorf("the stretch %v to %v meets none", e[0], e[1])
		}
	}
	parts, broken := freeGround(freeXYs(cell), freeBlocks(houses, geom.Vec{}, cell))
	if broken != 0 || len(parts) != 1 || len(parts[0].holes) != 1 {
		t.Errorf("%d parts, %d broken, want one with one hole", len(parts), broken)
	}
}

// the free ground of a cell of Funchal round eleven houses: bridges of two holes reach one
// corner of a third, and an ear's apex stands where a bridge's other end does
func TestFreeTrianglesOfACellOfFunchalCoverItsGround(t *testing.T) {
	part := freePart{outer: []freeXY{
		{0.0000, 0.0000},
		{35.0700, -11.5097},
		{40.1963, -8.9119},
		{42.7984, -14.0460},
		{47.5090, -15.5920},
		{61.8689, -6.4562},
		{62.4157, 0.7575},
		{62.6469, 12.6944},
		{54.8765, 1.1624},
		{43.3863, 8.8996},
		{53.5337, 23.9640},
		{62.7451, 17.7613},
		{63.2907, 45.9251},
		{51.6367, 52.8355},
		{53.0358, 55.1954},
		{43.2748, 63.5549},
		{40.8988, 64.8028},
		{41.1833, 65.3461},
		{35.8006, 69.9559},
		{33.8620, 67.6268},
		{28.4523, 72.1290},
		{30.4521, 74.5364},
		{17.6680, 85.4850},
		{0.0000, 82.8860},
	}}
	part.holes = append(part.holes, []freeXY{
		{19.1721, 31.2955},
		{23.5194, 39.2212},
		{29.6912, 35.8348},
		{25.3439, 27.9091},
	})
	part.holes = append(part.holes, []freeXY{
		{38.5877, 38.2171},
		{33.5856, 41.5204},
		{39.2990, 50.1749},
		{44.3011, 46.8755},
	})
	part.holes = append(part.holes, []freeXY{
		{44.8553, 28.8073},
		{43.5742, 35.2997},
		{52.8751, 37.1316},
		{54.1563, 30.6393},
	})
	part.holes = append(part.holes, []freeXY{
		{36.4524, 26.5349},
		{39.2081, 29.9214},
		{45.6844, 24.6579},
		{42.9287, 21.2675},
	})
	part.holes = append(part.holes, []freeXY{
		{4.9050, 74.9125},
		{12.9372, 75.2265},
		{13.3294, 65.1944},
		{5.2972, 64.8803},
	})
	part.holes = append(part.holes, []freeXY{
		{12.7688, 37.1925},
		{4.7406, 37.6440},
		{5.3054, 47.6683},
		{13.3336, 47.2168},
	})
	part.holes = append(part.holes, []freeXY{
		{10.3384, 49.9060},
		{5.4932, 52.0314},
		{9.3374, 60.7946},
		{14.1826, 58.6653},
	})
	part.holes = append(part.holes, []freeXY{
		{24.0950, 41.2532},
		{18.6607, 43.9350},
		{23.3855, 53.5099},
		{28.8198, 50.8281},
	})
	part.holes = append(part.holes, []freeXY{
		{49.4784, -1.2321},
		{38.6090, 5.8992},
		{40.2052, 8.3311},
		{51.0746, 1.1998},
	})
	part.holes = append(part.holes, []freeXY{
		{29.9147, 16.8983},
		{39.3879, 18.3379},
		{40.4564, 11.3297},
		{30.9832, 9.8861},
	})
	part.holes = append(part.holes, []freeXY{
		{54.1354, 38.2017},
		{48.1444, 41.8985},
		{52.8919, 49.5927},
		{58.8830, 45.8959},
	})
	want := freeArea(part.outer)
	for _, h := range part.holes {
		want += freeArea(h)
	}
	tris, ok := freeTriangles(part)
	if !ok {
		t.Fatal("no ear left")
	}
	var got float64
	for _, tr := range tris {
		got += freeArea(tr[:])
	}
	if math.Abs(got-want) > 1e-4*want {
		t.Errorf("the triangles cover %.3f, the ground %.3f", got, want)
	}
}

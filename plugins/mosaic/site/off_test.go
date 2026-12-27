package site_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// a ground rising north, a metre in twenty
func rising(at geom.Vec) float32 { return 10 + at.Y/20 }

// levels is a residential road west to east crossed by a tertiary on a bridge over it and by
// another in a tunnel under it, and a third going from a tunnel straight on to a bridge over a
// service road
func levels(t *testing.T) *roads.Network {
	t.Helper()
	v := geom.NewVec
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	tunnel := map[string]string{"tunnel": "yes", "layer": "-1"}
	ls := []line{
		{"residential", nil, []geom.Vec{v(0, 300), v(1400, 300)}},
		{"tertiary", nil, []geom.Vec{v(200, 0), v(200, 240)}},
		{"tertiary", bridge, []geom.Vec{v(200, 240), v(200, 360)}},
		{"tertiary", nil, []geom.Vec{v(200, 360), v(200, 600)}},
		{"tertiary", nil, []geom.Vec{v(600, 0), v(600, 240)}},
		{"tertiary", tunnel, []geom.Vec{v(600, 240), v(600, 360)}},
		{"tertiary", nil, []geom.Vec{v(600, 360), v(600, 600)}},
		{"service", nil, []geom.Vec{v(900, 500), v(1300, 500)}},
		{"tertiary", nil, []geom.Vec{v(1100, 0), v(1100, 200)}},
		{"tertiary", tunnel, []geom.Vec{v(1100, 200), v(1100, 420)}},
		{"tertiary", bridge, []geom.Vec{v(1100, 420), v(1100, 560)}},
		{"tertiary", nil, []geom.Vec{v(1100, 560), v(1100, 800)}},
	}
	var fs []mapfile.Feature
	for _, l := range ls {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// deckAt is the deck or the tube of the stretch off the ground whose path begins at a place
func deckAt(t *testing.T, o *site.Off, at geom.Vec) *site.Deck {
	t.Helper()
	for i := range o.Decks {
		d := &o.Decks[i]
		for _, end := range []geom.Vec{d.Path[0], d.Path[len(d.Path)-1]} {
			if end.Sub(at) == (geom.Vec{}) || f32.Hypot(end.X-at.X, end.Y-at.Y) < 0.01 {
				return d
			}
		}
	}
	t.Fatalf("no deck at %v among %d", at, len(o.Decks))
	return nil
}

// first is the deck's end nearer a place: 0 its path's start, 1 its end
func first(d *site.Deck, at geom.Vec) int {
	a, b := d.Path[0], d.Path[len(d.Path)-1]
	if f32.Hypot(a.X-at.X, a.Y-at.Y) <= f32.Hypot(b.X-at.X, b.Y-at.Y) {
		return 0
	}
	return 1
}

func TestADeckIsAStraightLineInHeightBetweenTheGroundAtItsEnds(t *testing.T) {
	o := site.OffGround(levels(t), rising)
	d := deckAt(t, o, geom.NewVec(200, 240))
	if d.Tube || d.Mouths != [2]bool{} {
		t.Fatalf("the bridge is a tube or has mouths: %+v", d)
	}
	south := first(d, geom.NewVec(200, 240))
	// the graded ground over a plane is the plane
	if want := rising(geom.NewVec(200, 240)); f32.Abs(d.Ends[south]-want) > 0.01 {
		t.Errorf("the deck's southern end stands at %g, the ground at %g", d.Ends[south], want)
	}
	if want := rising(geom.NewVec(200, 360)); f32.Abs(d.Ends[1-south]-want) > 0.01 {
		t.Errorf("the deck's northern end stands at %g, the ground at %g", d.Ends[1-south], want)
	}
	l := d.Length()
	for _, s := range []float32{0, l / 4, l / 2, l} {
		want := d.Ends[0] + (d.Ends[1]-d.Ends[0])*s/l
		if got := d.Height(s, 3); f32.Abs(got-want) > 0.01 {
			t.Errorf("%g along, the deck stands at %g, its line at %g", s, got, want)
		}
	}
	kerbs := 0
	for _, b := range d.Bands {
		switch b.Kind {
		case site.Pavement, site.Verge:
			if b.Lift != 0.15 {
				t.Errorf("a %v band stands %g over the carriageway, its kerb 0.15", b.Kind, b.Lift)
			}
			kerbs++
		case site.Lane:
			if b.Lift != 0 {
				t.Errorf("a lane stands %g over the carriageway", b.Lift)
			}
		}
	}
	if kerbs != 4 || len(d.Bands) != 6 {
		t.Errorf("the deck's bands are %+v", d.Bands)
	}
}

func TestADecksEndMeetsTheRowOfTheGroundRoadGoingOnFromIt(t *testing.T) {
	n := levels(t)
	o := site.OffGround(n, rising)
	b := site.Lay(n, site.Config{Ground: rising, Off: o})
	d := deckAt(t, o, geom.NewVec(200, 240))
	e := first(d, geom.NewVec(200, 240))
	met := 0
	for _, p := range b.Points {
		if p.Drawn || p.At.Y > 240.01 || p.At.Y < 239 || f32.Abs(p.At.X-200) > 3 {
			continue
		}
		s := float32(0)
		if e == 1 {
			s = d.Length()
		}
		if got, want := p.Height, d.Height(s, 200-p.At.X); f32.Abs(got-want) > 0.05 {
			t.Errorf("the ground road's row at %v stands at %g, the deck's end at %g", p.At,
				got, want)
		}
		met++
	}
	if met == 0 {
		t.Fatal("no lane's point of the ground road at the deck's end")
	}
}

func TestATunnelGoingStraightOnToABridgeOpensOntoItAndMeetsItsHeight(t *testing.T) {
	o := site.OffGround(levels(t), rising)
	at := geom.NewVec(1100, 420)
	tube, deck := deckAt(t, o, geom.NewVec(1100, 200)), deckAt(t, o, geom.NewVec(1100, 560))
	if !tube.Tube || deck.Tube {
		t.Fatalf("the tunnel is a tube %v, the bridge %v", tube.Tube, deck.Tube)
	}
	te, de := first(tube, at), first(deck, at)
	if !tube.Mouths[te] || !tube.Mouths[1-te] {
		t.Errorf("the tube opens %v, onto the ground and onto the bridge", tube.Mouths)
	}
	if f32.Abs(tube.Ends[te]-deck.Ends[de]) > 0.001 {
		t.Errorf("the tube ends at %g where the bridge begins at %g", tube.Ends[te], deck.Ends[de])
	}
}

func TestTheGroundIsHeldUnderADeckAndBehindATubesPortals(t *testing.T) {
	o := site.OffGround(levels(t), rising)
	d := deckAt(t, o, geom.NewVec(200, 240))
	tube := deckAt(t, o, geom.NewVec(600, 240))
	v := geom.NewVec
	for _, c := range []struct {
		at   geom.Vec
		want float32
	}{
		// over the road under the deck, its room a road's, the road lowered along its own
		// corridor, falling off at 12 % from the deck's edges; past the road a deck's
		{v(200, 300), rising(v(200, 300)) - 5},
		{v(220, 307), rising(v(220, 307)) - (5 - 0.12*15)},
		{v(220, 310), rising(v(220, 310))},
		{v(250, 300), rising(v(250, 300))},
		{v(204, 330), rising(v(204, 330)) - 2},
		// the clearance grows from where the deck leaves the ground
		{v(200, 241), rising(v(200, 241)) - 1},
		// past the deck's cross-section and its metre, held nowhere
		{v(200+d.Half+5, 330), rising(v(200+d.Half+5, 330))},
		// the tube sunk 5.5 m under the road over it, 1.5 m over its floor of the ground it
		// began on: behind its portal the ground level for 3 m, then raised to its floor, its
		// room and its cover over 6 m more and all along it; never on the road over it
		{v(600+tube.Half-0.5, 241.5), rising(v(600+tube.Half-0.5, 241.5))},
		{v(600+tube.Half-0.5, 246), rising(v(600+tube.Half-0.5, 246)) + 1.5*0.5},
		{v(600, 255), rising(v(600, 255)) + 1.5},
		{v(600, 340), rising(v(600, 340)) + 1.5},
		{v(600, 300), rising(v(600, 300))},
		{v(600+tube.Half+5, 340), rising(v(600+tube.Half+5, 340))},
		// the road going on from its portal lowered to it, 12 % along it
		{v(600, 239.9), rising(v(600, 239.9)) - (5.5 - 0.12*0.1)},
		{v(600, 215), rising(v(600, 215)) - (5.5 - 0.12*25)},
		{v(600, 185), rising(v(600, 185))},
	} {
		if got := o.Held(c.at, rising(c.at)); f32.Abs(got-c.want) > 0.02 {
			t.Errorf("at %v the ground is held at %g, want %g", c.at, got, c.want)
		}
	}
}

func TestATubeIsSunkUnderTheRoadOverItAndTheRoadsGoingOnAreLoweredToItsMouths(t *testing.T) {
	n := levels(t)
	o := site.OffGround(n, rising)
	v := geom.NewVec
	tube := deckAt(t, o, v(600, 240))
	// the residential road crosses it halfway, at its floor's height as the ground lies: both
	// mouths sink till the floor lies 5.5 m under the road
	if f32.Abs(tube.Sunk[0]-5.5) > 0.06 || f32.Abs(tube.Sunk[1]-5.5) > 0.06 || tube.Short != 0 {
		t.Errorf("the tube's mouths sunk %v, short %g; want 5.5 m each, short of nothing",
			tube.Sunk, tube.Short)
	}
	for e, at := range []geom.Vec{v(600, 240), v(600, 360)} {
		want := rising(at) - tube.Sunk[first(tube, at)]
		if f32.Abs(tube.Ends[first(tube, at)]-want) > 0.01 {
			t.Errorf("its end %d stands at %g, want %g", e, tube.Ends[first(tube, at)], want)
		}
	}
	if under := rising(v(600, 300)) - tube.Height(60, 0); under < 5.49 {
		t.Errorf("its floor lies %g under the road over it, want 5.5", under)
	}
	lowered := 0
	for _, c := range o.Cuts {
		if !c.Mouth || f32.Abs(c.At.X-600) > 0.01 {
			continue
		}
		lowered++
		if f32.Abs(c.Depth-5.5) > 0.06 || c.Ramp > 0.121 || c.Under != 0 {
			t.Errorf("the road lowered to the mouth at %v: %+v", c.At, c)
		}
	}
	if lowered != 2 {
		t.Errorf("%d roads lowered to the tube's mouths, want the two going on from them",
			lowered)
	}
	// the lanes of the road going on stand at the lowered heights
	b := site.Lay(n, site.Config{Ground: rising, Off: o})
	rows := 0
	for _, p := range b.Points {
		if p.Drawn || f32.Abs(p.At.X-600) > 3 || p.At.Y < 150 || p.At.Y > 238 ||
			b.Cells[p.Group-1].Kind != site.Lane {
			continue
		}
		rows++
		want := rising(v(600, p.At.Y)) - max(0, tube.Sunk[first(tube, v(600, 240))]-
			0.12*(240-p.At.Y))
		if f32.Abs(p.Height-want) > 0.05 {
			t.Errorf("the lane's row at %v stands at %g, want %g", p.At, p.Height, want)
		}
	}
	if rows == 0 {
		t.Error("no row of the road going on to the mouth found")
	}
	// the tunnel going on to a bridge sinks at its mouth on the ground alone, as deep as it
	// may, and tells what room it still lacks under the road
	on := deckAt(t, o, v(1100, 200))
	g, br := first(on, v(1100, 200)), first(on, v(1100, 420))
	if f32.Abs(on.Sunk[g]-5.5) > 0.01 || on.Sunk[br] != 0 || on.Short <= 0 {
		t.Errorf("the tunnel going on to a bridge: sunk %v, short %g; want 5.5 m at its mouth "+
			"on the ground alone and room lacking", on.Sunk, on.Short)
	}
}

func TestEveryStretchOffTheGroundIsToldWhatBecameOfIt(t *testing.T) {
	n := levels(t)
	o := site.OffGround(n, rising)
	if o.Told[site.ToldDeck] != 2 || o.Told[site.ToldTube] != 2 || len(o.Told) != 2 {
		t.Errorf("told %v, two decks and two tubes", o.Told)
	}
	b := site.Lay(n, site.Config{Ground: rising, Off: o})
	if b.Report.Off != 4 || b.Report.Told[site.ToldDeck] != 2 || b.Report.Told[site.ToldTube] != 2 {
		t.Errorf("the board tells %d off the ground: %v", b.Report.Off, b.Report.Told)
	}
	b = site.Lay(n, site.Config{Ground: rising})
	if b.Report.Told[site.ToldUntold] != 4 {
		t.Errorf("a board laid with no roads off the ground told tells %v", b.Report.Told)
	}
}

func TestAJunctionOnABridgeIsAHubItsArmsMeetAndItsPlaceStandsBetween(t *testing.T) {
	v := geom.NewVec
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	var fs []mapfile.Feature
	for _, l := range []line{
		{"residential", nil, []geom.Vec{v(0, 330), v(1400, 330)}},
		{"tertiary", nil, []geom.Vec{v(200, 0), v(200, 240)}},
		{"tertiary", bridge, []geom.Vec{v(200, 240), v(200, 300)}},
		{"tertiary", bridge, []geom.Vec{v(200, 300), v(200, 400)}},
		{"tertiary", bridge, []geom.Vec{v(200, 300), v(300, 300)}},
		{"tertiary", nil, []geom.Vec{v(200, 400), v(200, 600)}},
		{"tertiary", nil, []geom.Vec{v(300, 300), v(500, 300)}},
	} {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	o := site.OffGround(n, rising)
	if len(o.Hubs) != 1 || o.Told[site.ToldJunction] != 1 {
		t.Fatalf("hubs %d, told %v", len(o.Hubs), o.Told)
	}
	h := &o.Hubs[0]
	if h.Tube || len(h.Lines) != 3 || len(h.Outline) < 3 {
		t.Fatalf("the hub is %+v", h)
	}
	for k, l := range h.Lines {
		mid := v((l[0].X+l[1].X)/2, (l[0].Y+l[1].Y)/2)
		if got := h.Height(mid); f32.Abs(got-h.Heights[k]) > 0.001 {
			t.Errorf("on its arm %d's end line the hub stands at %g, the arm at %g", k, got,
				h.Heights[k])
		}
		met := false
		for _, d := range o.Decks {
			for _, end := range []int{0, 1} {
				p := d.Path[0]
				if end == 1 {
					p = d.Path[len(d.Path)-1]
				}
				if lineNear(p, l) && f32.Abs(d.Ends[end]-h.Heights[k]) < 0.001 {
					met = true
				}
			}
		}
		if !met {
			t.Errorf("no deck meets the hub's arm %d at its height %g", k, h.Heights[k])
		}
	}
	// the place within, by its ends along the stretches: 240 m south 60 m off, 400 m north
	// and 300 m east 100 m off each, the nearer weighing more
	south, north, east := rising(v(200, 240)), rising(v(200, 400)), rising(v(300, 300))
	want := (south/60 + north/100 + east/100) / (1.0/60 + 2.0/100)
	mid := h.Height(v(200, 300))
	lo, hi := min(south, north, east, want), max(south, north, east, want)
	if mid < lo-0.01 || mid > hi+0.01 {
		t.Errorf("amid the hub stands at %g, its ends at %g, %g and %g", mid, south, north, east)
	}
	if got := o.Held(v(200, 300), rising(v(200, 300))); got > mid-1.99 {
		t.Errorf("the ground under the hub is held at %g, the hub at %g", got, mid)
	}
}

// lineNear reports whether a place lies on a line across, within a centimetre
func lineNear(p geom.Vec, l [2]geom.Vec) bool {
	d := l[1].Sub(l[0])
	n := d.X*d.X + d.Y*d.Y
	tt := min(max(((p.X-l[0].X)*d.X+(p.Y-l[0].Y)*d.Y)/n, 0), 1)
	return f32.Hypot(p.X-l[0].X-d.X*tt, p.Y-l[0].Y-d.Y*tt) < 0.01
}

func TestARoadPassingUnderADeckRunsInACuttingOfItsOwnEvening(t *testing.T) {
	n := levels(t)
	o := site.OffGround(n, rising)
	cuts := 0
	for _, c := range o.Cuts {
		if f32.Abs(c.At.Y-300) > 0.01 {
			continue
		}
		cuts++
		if f32.Abs(c.Depth-5) > 0.01 || c.Room != 5 || c.Ramp > 0.121 || c.Junction {
			t.Errorf("the cut at %v: %+v", c.At, c)
		}
	}
	if cuts != 1 {
		t.Fatalf("%d cuts of the road under the deck, among %+v", cuts, o.Cuts)
	}
	b := site.Lay(n, site.Config{Ground: rising, Off: o})
	for _, p := range b.Points {
		if p.Drawn || f32.Abs(p.At.Y-300) > 3 || p.At.X < 150 || p.At.X > 260 ||
			b.Cells[p.Group-1].Kind != site.Lane {
			continue
		}
		// a row stands at its station's height, on the road's line
		past := max(0, f32.Abs(p.At.X-200)-5)
		want := rising(geom.NewVec(p.At.X, 300)) - max(0, 5-0.12*past)
		if f32.Abs(p.Height-want) > 0.02 {
			t.Errorf("the lane's row at %v stands at %g, want %g", p.At, p.Height, want)
		}
	}
}

func TestACutsLoweringIsNothingByTheJunctionItsRoadEndsAt(t *testing.T) {
	v := geom.NewVec
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	var fs []mapfile.Feature
	for _, l := range []line{
		{"residential", nil, []geom.Vec{v(0, 300), v(240, 300)}},
		{"residential", nil, []geom.Vec{v(240, 150), v(240, 300)}},
		{"residential", nil, []geom.Vec{v(240, 300), v(240, 450)}},
		{"tertiary", nil, []geom.Vec{v(200, 0), v(200, 240)}},
		{"tertiary", bridge, []geom.Vec{v(200, 240), v(200, 360)}},
		{"tertiary", nil, []geom.Vec{v(200, 360), v(200, 600)}},
	} {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	o := site.OffGround(n, rising)
	if len(o.Cuts) != 1 {
		t.Fatalf("%d cuts", len(o.Cuts))
	}
	c := o.Cuts[0]
	s := n.Stretches[c.Stretch]
	if c.Ramp <= 0.12 || c.Ramp > 0.4 || !c.Junction || c.Room <= 0 || c.Room > 5 {
		t.Errorf("the cut by the junction: %+v", c)
	}
	// the stretch's end line at the junction, a point of its corridor there and past it
	set := s.Set[1]
	if s.Path[0].X > s.Path[len(s.Path)-1].X {
		set = s.Set[0]
	}
	if set < 1 {
		t.Fatalf("the stretch ends %g short of the junction", set)
	}
	for _, at := range []geom.Vec{v(240-set, 300), v(240-set, 303), v(240-set/2, 300)} {
		if got := o.Held(at, rising(at)); got != rising(at) {
			t.Errorf("at %v by the junction the ground is lowered %g", at, rising(at)-got)
		}
	}
	if got := o.Held(v(205, 300), rising(v(205, 300))); rising(v(205, 300))-got < c.Depth-0.1 {
		t.Errorf("under the deck the ground is lowered %g, the cut %g deep",
			rising(v(205, 300))-got, c.Depth)
	}
}

func TestTheGroundBesideADeckInAHillSlopesUpFromItsHold(t *testing.T) {
	// a hill either side of the bridge north of the road under it, the bridge in a cutting
	hill := func(at geom.Vec) float32 {
		if at.Y > 310 && at.Y < 345 && f32.Abs(at.X-200) > 3 {
			return rising(at) + 10
		}
		return rising(at)
	}
	o := site.OffGround(levels(t), hill)
	v := geom.NewVec
	// the tertiary's cross-section on a bridge 5 m either side, held a metre past
	edge := float32(5 + 1)
	for _, c := range []struct {
		at   geom.Vec
		want float32
	}{
		{v(204, 330), rising(v(204, 330)) - 2},
		{v(200+edge+3, 330), rising(v(200, 330)) - 2 + 3},
		{v(200-edge-3, 330), rising(v(200, 330)) - 2 + 3},
		{v(200+edge+12, 330), hill(v(200+edge+12, 330))},
	} {
		if got := o.Held(c.at, hill(c.at)); f32.Abs(got-c.want) > 0.02 {
			t.Errorf("at %v the ground is held at %g, want %g", c.at, got, c.want)
		}
	}
}

func TestARoadRunningAlongUnderADeckIsCutAllAlongIt(t *testing.T) {
	v := geom.NewVec
	bridge := map[string]string{"bridge": "yes", "layer": "1"}
	var fs []mapfile.Feature
	for _, l := range []line{
		{"residential", nil, []geom.Vec{v(0, 300), v(400, 300)}},
		{"service", nil, []geom.Vec{v(196, 312), v(196, 345)}},
		{"tertiary", nil, []geom.Vec{v(200, 0), v(200, 240)}},
		{"tertiary", bridge, []geom.Vec{v(200, 240), v(200, 360)}},
		{"tertiary", nil, []geom.Vec{v(200, 360), v(200, 600)}},
	} {
		fs = append(fs, l.feature())
	}
	n, err := roads.NewNetwork(fs, table)
	if err != nil {
		t.Fatal(err)
	}
	o := site.OffGround(n, rising)
	found := false
	for _, c := range o.Cuts {
		if f32.Abs(c.At.X-196) > 0.5 {
			continue
		}
		found = true
		if c.Under < 30 || f32.Abs(c.Depth-5) > 0.05 {
			t.Errorf("the road along under the deck: %+v", c)
		}
	}
	if !found {
		t.Fatalf("no cut of the road along under the deck among %+v", o.Cuts)
	}
	at := v(196, 330)
	if got, want := o.Held(at, rising(at)), rising(at)-5; f32.Abs(got-want) > 0.05 {
		t.Errorf("under the deck the road along it stands at %g, want %g", got, want)
	}
}

func TestABankUnderADeckEndsUnderItNotOnTheGroundAsItWas(t *testing.T) {
	n := levels(t)
	o := site.OffGround(n, rising)
	d := deckAt(t, o, geom.NewVec(200, 240))
	from, _ := d.Along(0)
	b := site.Lay(n, site.Config{Ground: rising, Off: o})
	seen := 0
	for _, p := range b.Points {
		if f32.Abs(p.At.X-200) > d.Half || p.At.Y < 250 || p.At.Y > 350 {
			continue
		}
		seen++
		if top := d.Height(p.At.Y-from.Y, 0) - 2; p.Height > top+0.05 {
			t.Errorf("the board's point at %v stands at %g under a deck at %g", p.At, p.Height,
				top+2)
		}
	}
	if seen == 0 {
		t.Fatal("no point of the board under the deck")
	}
}

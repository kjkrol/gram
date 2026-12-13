package underground_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/cameras/cameratest"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/underground"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/gram/render/gputest"
	"github.com/kjkrol/uid"
)

// tubeWays are the ways under the ground of g's storeys, their stations' places at their
// heights, and the places of the storeys' heads on the ground
func tubeWays(g grid.Mapped) (ways []mapfile.StoreyWay, heads []geom.Vec) {
	g.EachCell(func(c cell.ID) {
		for _, s := range g.Storeys(c) {
			for _, w := range s.Ways {
				if !w.Under {
					continue
				}
				ways = append(ways, w)
				for _, k := range [2]uint16{w.From, w.To} {
					if n := s.Nodes[k]; n.Kind == mapfile.NodeCrossing && n.Level == 0 {
						heads = append(heads, n.At)
					}
				}
			}
		}
	})
	return ways, heads
}

// along is how many stretches of stretches lead from w's first station to its last, each from
// one of its stations to a later one, its half width and the room 5; false where none do
func along(w mapfile.StoreyWay, stretches [][]float32) (int, bool) {
	at := func(k int) [3]float32 {
		s := w.Stations[k]
		return [3]float32{s.At.X, s.At.Y, s.Height}
	}
	n := 0
	for k := 0; k < len(w.Stations)-1; n++ {
		next := -1
		for _, s := range stretches {
			a, b := [3]float32{s[0], s[1], s[2]}, [3]float32{s[4], s[5], s[6]}
			if s[3] != w.Half || s[7] != 5 {
				continue
			}
			for j := k + 1; j < len(w.Stations); j++ {
				if a == at(k) && b == at(j) || b == at(k) && a == at(j) {
					next = max(next, j)
				}
			}
		}
		if next < 0 {
			return n, false
		}
		k = next
	}
	return n, true
}

// wallAt is where the wall of the stretch s on side (1 its left) ends, or begins, as the shader
// draws it
func wallAt(s []float32, side float32, end bool) geom.Vec {
	a, b := geom.NewVec(s[0], s[1]), geom.NewVec(s[4], s[5])
	l := f32.Hypot(b.X-a.X, b.Y-a.Y)
	d := geom.NewVec((b.X-a.X)/l, (b.Y-a.Y)/l)
	n := geom.NewVec(-d.Y*s[3], d.X*s[3])
	if end {
		return geom.NewVec(b.X+side*n.X-side*d.X*s[10], b.Y+side*n.Y-side*d.Y*s[10])
	}
	return geom.NewVec(a.X+side*n.X+side*d.X*s[11], a.Y+side*n.Y+side*d.Y*s[11])
}

func TestStoreys_AMapsTubeIsDrawnAStretchAPairOfItsWaysStationsAFrameAtEachHead(t *testing.T) {
	for name, features := range map[string]func(string) string{"straight": nil, "bent": bent} {
		g := decked(t, features)
		d := newMapped(t, g, geom.NewVec(100, 100))
		ways, heads := tubeWays(g)
		var stretches, frames [][]float32
		for _, s := range d.under.Stretches() {
			if int(s[8])&underground.Framed != 0 {
				frames = append(frames, s)
			} else {
				stretches = append(stretches, s)
			}
		}
		laid := 0
		for _, w := range ways {
			n, ok := along(w, stretches)
			if !ok {
				t.Errorf("%s: the way of the stations %v is not laid from its first to its last",
					name, w.Stations)
			}
			laid += n
		}
		if laid != len(stretches) || laid == 0 {
			t.Errorf("%s: %d stretches laid, %d of them along the tube's ways", name,
				len(stretches), laid)
		}
		if len(heads) != 2 || len(frames) != 3*len(heads) {
			t.Errorf("%s: %d pieces of frames at %d heads, want a frame of three at each of two",
				name, len(frames), len(heads))
		}
		// walked on, each stretch's walls meet the next's where the tube turns
		for _, q := range stretches {
			for _, p := range stretches {
				if p[0] != q[4] || p[1] != q[5] {
					continue
				}
				for _, side := range [2]float32{1, -1} {
					w, v := wallAt(q, side, true), wallAt(p, side, false)
					if f32.Hypot(w.X-v.X, w.Y-v.Y) > 0.01 {
						t.Errorf("%s: a wall of the stretch to %v ends at %v, the next's begins "+
							"at %v", name, q[4:6], w, v)
					}
				}
			}
		}
		for _, h := range heads {
			n := 0
			for _, f := range frames {
				if f32.Hypot(f[0]-h.X, f[1]-h.Y) < 12 {
					n++
				}
			}
			if n != 3 {
				t.Errorf("%s: %d pieces of a frame stand by the head at %v, want 3", name, n, h)
			}
		}
	}
}

func TestCage_IsFreeUnderATubesRoofOverItsFloorWhereverAlongItsStoreyTheFloorLies(t *testing.T) {
	g := decked(t, nil)
	d := newMapped(t, g, geom.NewVec(100, 100))
	// the place under the ridge whose floor lies farthest off its storey's middle
	var at geom.Vec
	var floor, off float32
	for y := float32(280); y <= 330; y++ {
		p := geom.NewVec(420, y)
		g.StoreysOn(p, func(c cell.ID, level uint8, h, _ float32) bool {
			if top, _ := g.StoreyTop(c, level); f32.Abs(h-top) > off {
				at, floor, off = p, h, f32.Abs(h-top)
			}
			return true
		})
	}
	if off < 0.3 {
		t.Fatalf("no floor lies off its storey's middle by more than %v", off)
	}
	cage := d.topo.Read(0)
	for name, tc := range map[string]struct {
		z    float32
		free bool
	}{
		"just over the floor":  {floor + 0.2, true},
		"just under the roof":  {floor + 4.8, true},
		"in the rock under it": {floor - 0.3, false},
		"in the rock over it":  {floor + 5.3, false},
	} {
		if got := cage.Free(at.X, at.Y, tc.z); got != tc.free {
			t.Errorf("%s, at %v %v, its floor at %v, %v off its storey's middle: free %v, "+
				"want %v", name, at, tc.z, floor, off, got, tc.free)
		}
	}
}

func TestStoreys_ThroughAMouthTheTubeIsSeenAndAWalkerInItTakesNoSun(t *testing.T) {
	gputest.Need(t)
	g := decked(t, nil)
	d := newMapped(t, g, geom.NewVec(100, 100))
	// outside the south mouth at (420, 356), looking north into it
	const width, height = 320, 200
	cam := cameratest.NewWithPerspective(deckedSide, deckedSide)
	cam.SetViewport(width, height)
	if !cameratest.Inside(cam, [3]float32{420, 380, 49.8}, -math.Pi/4) {
		t.Fatal("the camera does not look from an eye")
	}
	d.w.Write().Observe(observing{cam})
	d.w.Write().NewView(cam)
	picture := func(sources ...render.Source) []byte {
		screen := render.NewImage(width, height)
		defer screen.Deallocate()
		composer := d.composer(sources...)
		for range 60 {
			d.frame(composer, screen, cam)
			time.Sleep(2 * time.Millisecond)
		}
		pix := make([]byte, 4*width*height)
		screen.ReadPixels(pix)
		return pix
	}
	// under the mouth's top, a metre in, the tube's roof; lower than a dash of the tunnel's own
	// line told from afar lies on it, drawn on whatever the frame's depth holds under it
	x, y := cam.Project(420, 355, 47.15+4.3)
	at := 4 * (int(y)*width + int(x))
	whole, tube := picture(), picture(d.tube)
	if whole[at+3] != 255 || tube[at+3] != 255 {
		t.Fatalf("at [%v %v] in the mouth drawn %v, the tube alone %v, want both drawn", x, y,
			whole[at:at+4], tube[at:at+4])
	}
	for i := range 3 {
		if diff := int(whole[at+i]) - int(tube[at+i]); diff > 2 || diff < -2 {
			t.Errorf("at [%v %v] in the mouth the world drawn %v, the tube alone %v, want the "+
				"tube's", x, y, whole[at:at+3], tube[at:at+3])
			break
		}
	}
	// a walker on the tube's floor under the ridge stands in its room, under its shelter
	where := geom.NewVec(420, 300)
	floor, _ := storeyHeight(g, where)
	d.place(where, floor)
	in, sheltered := false, false
	for d.units.All(); d.units.Next(); {
		cur := d.units.Cursor()
		in, sheltered = d.inside.Slice(cur) != nil, d.sheltered.Slice(cur) != nil
		if sheltered {
			room := d.sheltered.Slice(cur)[0].In
			for d.wholes.All(); d.wholes.Next(); {
				w := d.wholes.Cursor()
				for i, id := range w.IDs {
					if s := d.shelter.Slice(w)[i]; id == room && (s.Open != 0 || s.Sky >= 0.5) {
						t.Errorf("the walker's shelter %+v lets the sun in", s)
					}
				}
			}
		}
	}
	if !in || !sheltered {
		t.Errorf("a walker on the tube's floor: in a room %v, sheltered %v; want both", in,
			sheltered)
	}
}

// TestStoreys_ATubeLeavesItsFloorToALevelWhoseGroundLaysIt looks into a tube's mouth at its
// floor a few metres in: where the level's ground lays the floors of its tubes the tube alone
// draws nothing there and the world draws the ground's floor, where it lays none the tube draws
// its own.
func TestStoreys_ATubeLeavesItsFloorToALevelWhoseGroundLaysIt(t *testing.T) {
	gputest.Need(t)
	for _, banded := range []bool{false, true} {
		g := deckedLaid(t, nil, banded, 17, 20, 1200)
		_, heads := tubeWays(g)
		if len(heads) == 0 {
			t.Fatalf("banded %v: the tube has no head", banded)
		}
		// the head the furthest south, looked into from the south
		head := heads[0]
		for _, h := range heads {
			if h.Y > head.Y {
				head = h
			}
		}
		in := head.Add(geom.NewVec(1.5, -4))
		floor, ok := storeyHeight(g, in)
		if !ok {
			t.Fatalf("banded %v: no storey 4 m in from the head at %v", banded, head)
		}
		d := newMapped(t, g, geom.NewVec(100, 100))
		const width, height = 320, 200
		cam := cameratest.NewWithPerspective(deckedSide, deckedSide)
		cam.SetViewport(width, height)
		if !cameratest.Inside(cam, [3]float32{head.X, head.Y + 24, floor + 2.65}, -math.Pi/4) {
			t.Fatal("the camera does not look from an eye")
		}
		d.w.Write().Observe(observing{cam})
		d.w.Write().NewView(cam)
		picture := func(sources ...render.Source) []byte {
			screen := render.NewImage(width, height)
			defer screen.Deallocate()
			composer := d.composer(sources...)
			for range 60 {
				d.frame(composer, screen, cam)
				time.Sleep(2 * time.Millisecond)
			}
			pix := make([]byte, 4*width*height)
			screen.ReadPixels(pix)
			return pix
		}
		x, y := cam.Project(in.X, in.Y, floor)
		if x < 0 || y < 0 || x >= width || y >= height {
			t.Fatalf("banded %v: the floor at %v projected off the picture, at [%v %v]", banded,
				in, x, y)
		}
		at := 4 * (int(y)*width + int(x))
		whole, tube := picture(), picture(d.tube)
		if whole[at+3] != 255 {
			t.Errorf("banded %v: the floor at %v [%v %v] drawn %v, want it drawn", banded, in, x,
				y, whole[at:at+4])
		}
		if own := tube[at+3] == 255; own == banded {
			t.Errorf("banded %v: the tube alone draws %v at the floor's %v [%v %v], want its own "+
				"floor drawn %v", banded, tube[at:at+4], in, x, y, !banded)
		}
	}
}

// storeyHeight is the height of the lowest of g's storeys at p
func storeyHeight(g grid.Mapped, p geom.Vec) (float32, bool) {
	h, ok := f32.Inf(1), false
	g.StoreysOn(p, func(_ cell.ID, _ uint8, at, _ float32) bool {
		h, ok = min(h, at), true
		return true
	})
	return h, ok
}

func TestCage_KeepsAShallowTubesRoomUnderTheGroundDrawnOverIt(t *testing.T) {
	g := deckedOver(t, nil, 15, 21, 350)
	d := newMapped(t, g, geom.NewVec(100, 100))
	heights := d.board.Read(0).Heights()
	cage := d.topo.Read(0)
	found := false
	for y := float32(250); y <= 340 && !found; y++ {
		at := geom.NewVec(420, y)
		floor, ok := storeyHeight(g, at)
		top := heights.At(at)
		if !ok || top-floor < 1.5 || top-floor > 4.5 {
			continue
		}
		found = true
		if !cage.Free(at.X, at.Y, top-0.8) {
			t.Errorf("at %v, the ground %v over the floor at %v: not free under the cover", at,
				top, floor)
		}
		if cage.Free(at.X, at.Y, top-0.3) {
			t.Errorf("at %v, the ground %v over the floor at %v: free in its cover, an eye "+
				"passing out of the tube there", at, top, floor)
		}
		if _, thin := cage.Grain(at.X, at.Y); thin <= 0 || thin > 0.6 {
			t.Errorf("at %v a line of sight steps through things %v thin, want its cover", at,
				thin)
		}
	}
	if !found {
		t.Fatal("no place in the tube where the ground lies low over it")
	}
}

// TestStoreys_ATubeLaidAnewGetsAWholeAndOneToldNoMoreGoes lays the board's storeys anew with a
// second tube beside the level's: it gets a whole of its own, the level's stays the entity it
// was, and once the storeys are the level's again the second's whole is gone.
func TestStoreys_ATubeLaidAnewGetsAWholeAndOneToldNoMoreGoes(t *testing.T) {
	g := deckedLaid(t, nil, true, 17, 20, 1200)
	d := newMapped(t, g, geom.NewVec(100, 100))
	m, err := mosaic.Of(g.File())
	if err != nil {
		t.Fatal(err)
	}
	features, err := m.Features()
	if err != nil {
		t.Fatal(err)
	}
	var tube mapfile.Feature
	for _, f := range features {
		if f.Tags["tunnel"] != "" {
			tube = f
		}
	}
	if len(tube.Path) < 2 {
		t.Fatal("the level has no tunnel")
	}
	beside := mapfile.Feature{Tags: tube.Tags, Shape: mapfile.Line}
	for _, p := range tube.Path {
		beside.Path = append(beside.Path, geom.NewVec(p.X+90, p.Y))
	}
	r := mosaic.NewRegrounding(mosaic.Baking{})
	lay := func(features []mapfile.Feature) {
		t.Helper()
		told, err := m.Retold(features)
		if err != nil {
			t.Fatal(err)
		}
		cells, err := r.Cells(told, told.Roads)
		if err != nil {
			t.Fatal(err)
		}
		storeys, err := r.Storeys(told, told.Roads, cells)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.board.Write().Retell(cells, storeys); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			d.ecs.Tick(time.Second / 60)
		}
	}
	wholes := func() []uid.UID64 {
		var ids []uid.UID64
		for d.wholes.All(); d.wholes.Next(); {
			ids = append(ids, d.wholes.Cursor().IDs...)
		}
		slices.Sort(ids)
		return ids
	}
	before := wholes()
	if len(before) == 0 {
		t.Fatal("the level's tube has no whole")
	}
	lay(append(slices.Clone(features), beside))
	with := wholes()
	if len(with) != len(before)+1 {
		t.Fatalf("%d wholes with a tube laid beside the level's, %d before", len(with),
			len(before))
	}
	for _, id := range before {
		if !slices.Contains(with, id) {
			t.Errorf("the whole %v of the level's tube went as another was laid", id)
		}
	}
	lay(features)
	if again := wholes(); !slices.Equal(again, before) {
		t.Errorf("the wholes over the level's own storeys again are %v, want %v", again, before)
	}
}

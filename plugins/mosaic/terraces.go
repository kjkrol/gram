package mosaic

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/mosaic/plane"
)

// Terraces is how the ground round a level's buildings is laid on platforms of one plane each,
// a wall down every step between them, to the ground and to a road (mosaic/site's
// [site.On.Terrace]): of a level whose roads lie as bands alone. The zero value lays none.
type Terraces struct {
	// Slope is the steepest a platform lies, a rise a metre along; Reach how far a building's
	// plot reaches from its walls, metres, where no step to the ground there stands higher than
	// Wall; Fit how far neighbours' planes may lie from one over both to share it. Zero, 5°,
	// 10 m, 3 m and 0.5 m.
	Slope, Reach, Wall, Fit float32
	// Natural is how near the ground a building's plot lies all over it to stay on it, paved
	// as an apron at the ground's heights, no platform; Straight how far a platform's outline
	// strays from its plots' edges to run straight, Stretch its shortest stretch there, metres.
	// Zero, none, 0.1 m and any.
	Natural, Straight, Stretch float32
	// Feet is how far from a platform's edge the ground keeps its every point, metres, so the
	// slope beside a wall keeps its shape; zero, as its heights choose.
	Feet float32
	// Bank is the steepest the open ground lies banked from a platform's edge at its top's height
	// down or up to its own, a rise a metre along, a wall standing for what it cannot take
	// (site.TerraceRule); zero, no bank.
	Bank float32
	// Top, Face and Apron are the surfaces a platform, its walls and a narrow pocket of open
	// ground between roads and platforms (site.Apron) are drawn as, of the game's past the
	// level's own as Structure is; zero, the ground's own, the ground's own (a wall as high as a
	// cliff as Cliff says) and Pavement.
	Top, Face, Apron Kind
}

// terraceSide is the side of the squares terraces are found by, and terraceLow the highest step
// of a terrace drawn as its top, not its wall: metres
const (
	terraceSide float32 = 32
	terraceLow  float32 = 0.3
)

// terraceIndex finds the terrace or the apron a place lies on: their outlines and heights
type terraceIndex struct {
	rings   [][][]geom.Vec
	height  []func(geom.Vec) float32
	box     []geom.AABB
	squares map[[2]int32][]int32
	// how many of them are terraces, the first, and how near a terrace's edge the ground keeps
	// its every point
	tops int
	feet float32
	// how far the open ground is raised over its own to bank it to the terraces and where the
	// banks meet it, nil not at all
	bank   func(geom.Vec) float32
	feetOf func(geom.AABB, float32) []geom.Vec
}

func newTerraceIndex(on *site.On) *terraceIndex {
	t := &terraceIndex{squares: map[[2]int32][]int32{}, tops: len(on.Terraces)}
	for i := range on.Terraces {
		t.rings, t.height = append(t.rings, on.Terraces[i].Rings), append(t.height,
			on.Terraces[i].Height)
	}
	for i := range on.Aprons {
		t.rings, t.height = append(t.rings, on.Aprons[i].Rings), append(t.height,
			on.Aprons[i].Height)
	}
	return t.boxed()
}

// newRingIndex finds which of the rings a place lies in, as a terraceIndex does, no height told
func newRingIndex(rings [][]geom.Vec) *terraceIndex {
	t := &terraceIndex{squares: map[[2]int32][]int32{}}
	for _, r := range rings {
		t.rings = append(t.rings, [][]geom.Vec{r})
	}
	return t.boxed()
}

// boxed is the index with its rings' boxes filed by square
func (t *terraceIndex) boxed() *terraceIndex {
	t.box = make([]geom.AABB, len(t.rings))
	for i, rings := range t.rings {
		var ring []geom.Vec
		for _, r := range rings {
			ring = append(ring, r...)
		}
		lo, hi := bounds(ring)
		t.box[i] = geom.NewAABB(lo, hi)
		for x := int32(lo.X / terraceSide); x <= int32(hi.X/terraceSide); x++ {
			for y := int32(lo.Y / terraceSide); y <= int32(hi.Y/terraceSide); y++ {
				t.squares[[2]int32{x, y}] = append(t.squares[[2]int32{x, y}], int32(i))
			}
		}
	}
	return t
}

// on is the terrace a place lies on, -1 none
func (t *terraceIndex) on(at geom.Vec) int {
	for _, i := range t.squares[[2]int32{int32(at.X / terraceSide), int32(at.Y / terraceSide)}] {
		if !holds(t.box[i], geom.NewAABB(at, at)) {
			continue
		}
		in := false
		for _, r := range t.rings[i] {
			for k, j := 0, len(r)-1; k < len(r); j, k = k, k+1 {
				a, b := r[k], r[j]
				if (a.Y > at.Y) != (b.Y > at.Y) && at.X < (b.X-a.X)*(at.Y-a.Y)/(b.Y-a.Y)+a.X {
					in = !in
				}
			}
		}
		if in {
			return int(i)
		}
	}
	return -1
}

// nearEdge reports whether a place lies within d of a terrace's edge
func (t *terraceIndex) nearEdge(at geom.Vec, d float32) bool {
	x0, y0 := int32(at.X/terraceSide), int32(at.Y/terraceSide)
	for y := y0 - 1; y <= y0+1; y++ {
		for x := x0 - 1; x <= x0+1; x++ {
			for _, i := range t.squares[[2]int32{x, y}] {
				b := t.box[i]
				if int(i) >= t.tops || at.X < b.TopLeft.X-d || at.X > b.BottomRight.X+d ||
					at.Y < b.TopLeft.Y-d || at.Y > b.BottomRight.Y+d {
					continue
				}
				for _, r := range t.rings[i] {
					for k := range r {
						if segmentOff(at, r[k], r[(k+1)%len(r)]) <= d {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// how far out from a terrace's or an apron's edge the ground's row of points stands along it,
// and how far apart its points lie, metres; and how far its piece stands from the ground across
// at the least for the row to be laid
const (
	edgeRowOut   = 0.05
	edgeRowApart = 2
	edgeRowStep  = 0.3
)

// edgeRows are the points of the ground's own within box standing a row along the edges of the
// terraces and the aprons just past them on the open ground, at its heights there as height
// tells, where a piece stands apart from that ground or the ground is banked, and a row along
// the banks' feet: the ground beside a wall or a bank drawn at its own heights, not at
// those of the pieces the triangles reaching it begin in
func (t *terraceIndex) edgeRows(box geom.AABB, height func(geom.Vec) float32,
	keep float32) []plane.Point {
	if t == nil {
		return nil
	}
	var out []plane.Point
	seen := map[int32]bool{}
	x0, y0 := int32(box.TopLeft.X/terraceSide)-1, int32(box.TopLeft.Y/terraceSide)-1
	x1, y1 := int32(box.BottomRight.X/terraceSide)+1, int32(box.BottomRight.Y/terraceSide)+1
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for _, i := range t.squares[[2]int32{x, y}] {
				if seen[i] {
					continue
				}
				seen[i] = true
				for _, r := range t.rings[i] {
					// a terrace lies left of its rings; an apron's outline turns either way
					side := float32(1)
					if int(i) >= t.tops && ringArea(r) < 0 {
						side = -1
					}
					for k := range r {
						a, b := r[k], r[(k+1)%len(r)]
						d := b.Sub(a)
						l := f32.Hypot(d.X, d.Y)
						if l == 0 {
							continue
						}
						out0 := geom.NewVec(d.Y/l*side*edgeRowOut, -d.X/l*side*edgeRowOut)
						n := int(math.Ceil(float64(l / edgeRowApart)))
						for s := range n {
							on := a.Add(geom.NewVec(d.X*float32(s)/float32(n),
								d.Y*float32(s)/float32(n)))
							at := on.Add(out0)
							// at a banked terrace's corner along the corner's middle way out where
							// that is the open ground
							if s == 0 && t.bank != nil && int(i) < t.tops {
								c := on.Add(cornerOut(r[(k+len(r)-1)%len(r)], a, b))
								if t.on(c) < 0 {
									at = c
								}
							}
							// its pair across the edge stands on the piece at the ground's height,
							// so their cells meet on the edge and no corner there reads the piece's
							in := on.Add(on.Sub(at))
							if !inBox(box, at) && !inBox(box, in) {
								continue
							}
							// past it another piece's own, its ground cut where it is drawn
							if t.on(at) >= 0 {
								continue
							}
							z := height(at)
							if f32.Abs(t.height[i](on)-z) < edgeRowStep && t.banked(at) == 0 {
								continue
							}
							if inBox(box, at) {
								out = append(out, plane.Point{At: at, Height: z, Keep: keep,
									Drawn: true})
							}
							if inBox(box, in) && t.on(in) == int(i) {
								out = append(out, plane.Point{At: in, Height: z, Keep: keep,
									Drawn: true})
							}
						}
					}
				}
			}
		}
	}
	if t.feetOf != nil {
		for _, at := range t.feetOf(box, edgeRowApart) {
			if t.on(at) < 0 {
				out = append(out, plane.Point{At: at, Height: height(at), Keep: keep, Drawn: true})
			}
		}
	}
	return out
}

// cornerOut is the way out of a terrace's corner at a between its edges from p and to b, the
// terrace on their left, edgeRowOut long
func cornerOut(p, a, b geom.Vec) geom.Vec {
	way := func(from, to geom.Vec) geom.Vec {
		d := to.Sub(from)
		l := f32.Hypot(d.X, d.Y)
		if l == 0 {
			return geom.Vec{}
		}
		return geom.NewVec(d.Y/l, -d.X/l)
	}
	o := way(p, a).Add(way(a, b))
	l := f32.Hypot(o.X, o.Y)
	if l < 1e-3 {
		return mul(way(a, b), edgeRowOut)
	}
	return mul(o, edgeRowOut/l)
}

// inBox reports whether a place lies in a box, its far edges left out as a part's are
func inBox(b geom.AABB, at geom.Vec) bool {
	return at.X >= b.TopLeft.X && at.Y >= b.TopLeft.Y && at.X < b.BottomRight.X &&
		at.Y < b.BottomRight.Y
}

// ringArea is a ring's area, positive where it turns left
func ringArea(r []geom.Vec) float32 {
	s := float32(0)
	for k := range r {
		a, b := r[k], r[(k+1)%len(r)]
		s += a.X*b.Y - b.X*a.Y
	}
	return s / 2
}

// segmentOff is how far p lies from the segment from a to b
func segmentOff(p, a, b geom.Vec) float32 {
	ab := b.Sub(a)
	t := float32(0)
	if l := ab.X*ab.X + ab.Y*ab.Y; l > 0 {
		t = min(max(((p.X-a.X)*ab.X+(p.Y-a.Y)*ab.Y)/l, 0), 1)
	}
	dx, dy := p.X-(a.X+ab.X*t), p.Y-(a.Y+ab.Y*t)
	return float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

// banked is how far the open ground at a place is raised over its own to bank it to the
// terraces, negative sunk
func (t *terraceIndex) banked(at geom.Vec) float32 {
	if t == nil || t.bank == nil {
		return 0
	}
	return t.bank(at)
}

// at is how high the terrace a place lies on stands there, false where none does
func (t *terraceIndex) at(at geom.Vec) (float32, bool) {
	if t == nil {
		return 0, false
	}
	if i := t.on(at); i >= 0 {
		return t.height[i](at), true
	}
	return 0, false
}

// terraced is the map with the ground round its buildings laid on terraces as t says, the
// heights on a terrace its plane's for everything that asks them, the points of its ground
// chosen by its heights as they were: a terrace moves no cell
func (m Map) terraced(t Terraces) Map {
	if t == (Terraces{}) || m.on == nil || m.terraces != nil {
		return m
	}
	bare, _ := m.unheld()
	r := site.TerraceRule{Slope: t.Slope, Reach: t.Reach, Wall: t.Wall, Fit: t.Fit,
		Natural: t.Natural, Straight: t.Straight, Stretch: t.Stretch, Bank: t.Bank}
	if m.kept != nil {
		m.on.TerraceFrom(m.kept, bare, r)
	} else {
		m.on.Terrace(bare, r)
	}
	idx := newTerraceIndex(m.on)
	idx.feet = t.Feet
	if t.Bank > 0 {
		idx.bank, idx.feetOf = m.on.Bank, m.on.BankFeet
	}
	m.terraces = idx
	on := func(f func(geom.Vec) float32) func(geom.Vec) float32 {
		if f == nil {
			return nil
		}
		return func(at geom.Vec) float32 {
			if z, ok := idx.at(at); ok {
				return z
			}
			return f(at) + idx.banked(at)
		}
	}
	m.Ground, m.Far, m.bare, m.bareFar = on(m.Ground), on(m.Far), on(m.bare), on(m.bareFar)
	return m
}

// terracedFile is the file beside a level's manifest its bake keeps its terraces in, worked
// out whole, for a game to lay them anew from as it changes the roads
const terracedFile = "terraces.gz"

// keepTerraced writes the terraces a bake worked out into dir, nothing where it laid none
func keepTerraced(m Map, dir string) error {
	path := filepath.Join(dir, terracedFile)
	if m.on == nil || m.on.Terraced() == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := m.on.Terraced().Write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readTerraced reads the terraces a level's bake kept, nil where it kept none or they are of
// another form
func readTerraced(l *mapfile.File) *site.Terraced {
	f, err := l.Beside(terracedFile)
	if err != nil {
		return nil
	}
	defer f.Close()
	t, err := site.ReadTerraced(f)
	if err != nil {
		return nil
	}
	return t
}

// pavedAt is whether a place lies on paved ground: a terrace's top, an apron, a square, a car
// park, a road's bed or a junction's ground
func (k *baking) pavedAt() func(geom.Vec) bool {
	k.pavedOnce.Do(func() {
		var rings [][]geom.Vec
		for _, p := range k.m.on.Plazas {
			if p.Kind == site.Square || p.Kind == site.Pedestrian || p.Kind == site.CarPark {
				rings = append(rings, p.Outline)
			}
		}
		// another road's bed and a junction's ground are paved past a verge too
		for i := range k.m.on.Beds {
			b := &k.m.on.Beds[i]
			last := len(b.Bands)
			if last == 0 || len(b.Sections) < 2 {
				continue
			}
			var ring []geom.Vec
			for _, sec := range b.Sections {
				if len(sec.At) > last {
					ring = append(ring, sec.At[0])
				}
			}
			for q := len(b.Sections) - 1; q >= 0; q-- {
				if sec := &b.Sections[q]; len(sec.At) > last {
					ring = append(ring, sec.At[last])
				}
			}
			rings = append(rings, ring)
		}
		for i := range k.m.on.Hubs {
			rings = append(rings, k.m.on.Hubs[i].Outline)
		}
		k.plazaIndex = newRingIndex(rings)
	})
	return func(at geom.Vec) bool {
		if _, ok := k.m.terraces.at(at); ok {
			return true
		}
		return k.plazaIndex.on(at) >= 0 || k.paving != nil && k.paving.at(at)
	}
}

// onTerrace reports whether a building stands on a terrace, its ground the terrace's top
func (k *baking) onTerrace(b mapfile.Footprint) bool {
	at := b.Mid
	if b.Wide > 0 {
		at = b.Door
	}
	_, ok := k.m.terraces.at(at)
	return ok
}

// apron adds an apron's surface and its kerbs, a face higher than a low step in the walls'
// surface, and takes the ground under it
func (m *onMesh) apron(a *site.Apron, k, face Kind) {
	for i, tr := range a.Middle {
		h := a.Highs[i]
		m.flat(k, cornerAt(tr[0], h[0]), cornerAt(tr[1], h[1]), cornerAt(tr[2], h[2]))
		m.take(tr[0], tr[1], tr[2])
	}
	for _, w := range a.Walls {
		kind := k
		if max(w.High[0]-w.Low[0], w.High[1]-w.Low[1]) >= terraceLow {
			kind = face
		}
		m.face(kind, w.A, w.B, w.Low, w.High, w.Out)
	}
}

// terrace adds a terrace's top and its walls, a low one as its top, and takes the ground under
// its top: a wall over ground banked up to it stands on down to the ground's own, so what takes
// the bank's place beside it, a road's bank, leaves no gap under its foot
func (m *onMesh) terrace(t *site.Terrace, top, face Kind, banked func(geom.Vec) float32) {
	for _, tr := range t.Middle {
		m.flat(top, cornerAt(tr[0], t.Height(tr[0])), cornerAt(tr[1], t.Height(tr[1])),
			cornerAt(tr[2], t.Height(tr[2])))
		m.take(tr[0], tr[1], tr[2])
	}
	for _, w := range t.Walls {
		k := face
		if max(w.High[0]-w.Low[0], w.High[1]-w.Low[1]) < terraceLow {
			k = top
		}
		low := w.Low
		if w.Out {
			low[0] -= max(banked(w.A), 0)
			low[1] -= max(banked(w.B), 0)
		}
		m.face(k, w.A, w.B, low, w.High, w.Out)
	}
}

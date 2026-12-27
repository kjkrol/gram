package site

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// A terrace's rule, metres but the slope, a rise a metre along: how far apart a building's walls
// are sampled for the ground nearest it; by default the steepest a plane lies, how far two
// plots' planes may part along their shared edge and from the plane over both to share it, and
// the highest step to the ground a plot's reach stands; how many square metres of the relief a
// metre of a plot's frontage on a band weighs in its plane, how narrow a gap between two bands
// is closed, and how far off the line between its neighbours a corner of an outline is dropped;
// a hole in a plot or a platform smaller than terraceSpeck, square metres, is none.
const (
	terraceApart  = 1.0
	terraceSlope  = 0.0874886635 // tan 5°
	terraceShared = 0.5
	terraceWall   = 3.0
	terraceFront  = 2000.0
	terraceGap    = 0.5
	terraceFlat   = 0.1
	terraceSpeck  = 0.5
	// how far off either side of a stretch of edge what lies there is asked, and how far apart
	// two edges' ends may lie for one to run on into the other, metres
	terraceProbe = 5e-4
	terraceJoin  = 0.01
)

// terraceReach is how far a plot reaches from its building's walls where the ground lets it,
// metres, and terraceNarrower how far each narrower reach it is narrowed to is, of that: each
// next where a step to the ground at the one before is higher than the wall
const terraceReach = 10.0

var terraceNarrower = [...]float64{1, 0.6, 0.4, 0.2}

// terraceRule is the rule platforms are laid by: the steepest a plane lies, the highest step to
// the ground a plot's reach stands, how far two plots' planes may part to share one, and the
// reaches a plot is narrowed through
type terraceRule struct {
	slope, wall, fit float64
	reaches          []float64
	// how near the ground a plot's plane lies all over it to stay on the ground, no platform,
	// zero none does; how far a platform's outline strays from its plots' edges, straightened,
	// and how short a stretch of it is at the least, zero any
	natural, straight, stretch float64
	// how steeply the open ground is banked to a platform's edge at the most, zero not at all
	bank float64
}

// TerraceRule is how the ground round buildings is laid on platforms: the steepest a plane
// lies, how far a plot reaches, the highest step a reach stands, how far two plots' planes part
// to share one, how near the ground a plot's plane lies to stay on it, how far an outline strays
// to run straight and its shortest stretch there, metres but the slope; zero the defaults.
type TerraceRule struct {
	Slope, Reach, Wall, Fit, Natural, Straight, Stretch float32
	// Bank is the steepest the open ground lies banked from a platform's edge at its top's height
	// to its own, a rise a metre along, a wall standing for what it cannot take; zero, no bank.
	Bank float32
}

// terraceRuleOf is the rule a TerraceRule tells
func terraceRuleOf(t TerraceRule) terraceRule {
	slope, reach, wall, fit := t.Slope, t.Reach, t.Wall, t.Fit
	r := terraceRule{slope: terraceSlope, wall: terraceWall, fit: terraceShared,
		natural: float64(t.Natural), straight: max(float64(t.Straight), terraceFlat),
		stretch: float64(t.Stretch), bank: float64(t.Bank)}
	if slope > 0 {
		r.slope = float64(slope)
	}
	if wall > 0 {
		r.wall = float64(wall)
	}
	if fit > 0 {
		r.fit = float64(fit)
	}
	most := terraceReach
	if reach > 0 {
		most = float64(reach)
	}
	for _, k := range terraceNarrower {
		r.reaches = append(r.reaches, most*k)
	}
	return r
}

// what lies across a stretch of a platform's edge: another platform, a road's band, the open
// ground
type terraceSide int8

const (
	acrossPlatform terraceSide = iota
	acrossBand
	acrossOpen
)

// what a place belongs to: a building's plot by its number, else these
const (
	labelOpen int32 = -1
	labelBand int32 = -2
)

// terracePlane is a plane: its height at a place and its rise a metre along x and along y
type terracePlane struct {
	at     geom.Vec
	z      float32
	dx, dy float32
}

func (p terracePlane) height(q xy) float64 {
	return float64(p.z) + float64(p.dx)*(q.x-float64(p.at.X)) + float64(p.dy)*(q.y-float64(p.at.Y))
}

// terraced is the platforms of a stretch of ground: a plot a building, by its number, and the
// platforms the plots lie on
type terraced struct {
	plots     []terracePlot
	platforms []terrace
}

// terracePlot is the ground of one building: its outline and holes, how far it reaches from the
// walls, its own plane and the platform it lies on
type terracePlot struct {
	rings    [][]geom.Vec
	reach    float32
	own      terracePlane
	platform int
	// natural says it stays on the ground, its plane near it all over it: no platform's
	natural bool
}

// terrace is a platform: the plots on it, its plane, its outline and holes, and each of them
// as the stretches it runs in, told apart by what lies across them
type terrace struct {
	plots []int
	plane terracePlane
	rings [][]geom.Vec
	runs  [][]terraceRun
	// open counts its edge's loops that do not close, a corner of the edges between what lies
	// either side met by more of them leaving than coming: the platform is left out, no ring
	open int
}

// terraceRun is a stretch of a platform's edge with the platform on its left: what lies across
// it, the platform's number where that is one, and at each of its corners how far the ground
// across stands over the platform
type terraceRun struct {
	path  []geom.Vec
	side  terraceSide
	other int
	steps []float32
}

// terraceTri is a triangle of a road's band, its heights at its corners and how high a kerb
// stands over each of them where it is a carriageway's edge
type terraceTri struct {
	at   [3]xy
	z    [3]float64
	kerb [3]float64
}

// terraceKerb is how high a kerb stands over a carriageway with no pavement band of its own,
// metres
const terraceKerb = 0.12

// kerbOf is how high a kerb stands at a bed's edge whose outermost band is j: none past a band
// of its own that is no carriageway's, else as high as its pavement stands
func kerbOf(b *Bed, j int) float64 {
	if !within(b.Bands[j].Kind) {
		return 0
	}
	k := terraceKerb
	for _, band := range b.Bands {
		if band.Kind == Pavement && band.Lift > 0 {
			k = float64(band.Lift)
		}
	}
	return k
}

// kerbAt is how high a kerb stands at a bed's edge at a section, 0 its right, 1 its left: as
// its outermost band there that is not narrowed to nothing says
func kerbAt(b *Bed, i, side int) float64 {
	at := b.Sections[i].At
	last := len(b.Bands)
	for k := range last {
		j := k
		if side == 1 {
			j = last - 1 - k
		}
		if xyOf(at[j+1]).sub(xyOf(at[j])).len() > 1e-3 {
			return kerbOf(b, j)
		}
	}
	return 0
}

// terraceBands are the triangles of what of the roads lies on the ground as bands: beds, hubs,
// squares and car parks, a bed's edges as high as the bands there stand
func terraceBands(o *On) []terraceTri {
	var tris []terraceTri
	for bi := range o.Beds {
		b := &o.Beds[bi]
		last := len(b.Bands)
		if last == 0 {
			continue
		}
		z := func(i, j int) float64 {
			s := &b.Sections[i]
			return float64(s.Height + s.Tilt(j) + lifted(b, i, min(j, last-1)))
		}
		for i := 1; i < len(b.Sections); i++ {
			s, t := &b.Sections[i-1], &b.Sections[i]
			if len(s.At) <= last || len(t.At) <= last {
				continue
			}
			a, bb := xyOf(s.At[0]), xyOf(s.At[last])
			c, d := xyOf(t.At[last]), xyOf(t.At[0])
			za, zb, zc, zd := z(i-1, 0), z(i-1, last), z(i, last), z(i, 0)
			ka, kb := kerbAt(b, i-1, 0), kerbAt(b, i-1, 1)
			kc, kd := kerbAt(b, i, 1), kerbAt(b, i, 0)
			tris = append(tris,
				terraceTri{[3]xy{a, bb, c}, [3]float64{za, zb, zc}, [3]float64{ka, kb, kc}},
				terraceTri{[3]xy{a, c, d}, [3]float64{za, zc, zd}, [3]float64{ka, kc, kd}})
		}
	}
	for i := range o.Hubs {
		h := &o.Hubs[i]
		for q, t := range slices.Concat(h.Middle, h.Isles) {
			tri := terraceTri{}
			for k, v := range t {
				tri.at[k], tri.z[k] = xyOf(v), float64(h.Height(v))
				if q < len(h.Middle) {
					tri.kerb[k] = terraceKerb
				}
			}
			tris = append(tris, tri)
		}
	}
	for _, p := range o.Plazas {
		if p.Kind == Building {
			continue
		}
		for i, t := range p.Middle {
			tri := terraceTri{}
			for k, v := range t {
				tri.at[k], tri.z[k] = xyOf(v), float64(p.Highs[i][k])
			}
			tris = append(tris, tri)
		}
	}
	for i := range tris {
		t := &tris[i]
		if t.at[1].sub(t.at[0]).cross(t.at[2].sub(t.at[0])) < 0 {
			t.at[1], t.at[2] = t.at[2], t.at[1]
			t.z[1], t.z[2] = t.z[2], t.z[1]
		}
	}
	return tris
}

// terracesOf lays the platforms of the buildings standing among the roads' bands over the
// ground g: each building's plot the ground nearer it than any other as far as its reach, off
// the bands, on a plane of its own, neighbours sharing one where it fits both
func terracesOf(buildings []mapfile.Footprint, bands []terraceTri,
	g func(geom.Vec) float32, rule terraceRule) terraced {
	t, moments, segs, tris := plotsLaid(buildings, bands, g, rule)
	if len(buildings) == 0 {
		return t
	}
	of, planes := platformsOf(naturalOf(t.plots, g, rule), moments, segs, rule)
	t.platforms = outlinesOf(t.plots, of, planes, segs, bands, tris, g, rule)
	return t
}

// plotsLaid are the buildings' plots, each's plane's moments, the edges between them and the
// bands' triangles found by place
func plotsLaid(buildings []mapfile.Footprint, bands []terraceTri, g func(geom.Vec) float32,
	rule terraceRule) (terraced, []tMoments, []tSeg, *tGrid) {
	var t terraced
	if len(buildings) == 0 {
		return t, nil, nil, nil
	}
	rects := make([][]xy, len(buildings))
	far := rule.reaches[0] + 2*terraceApart
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	boxes := make([][2]xy, len(buildings))
	for i, b := range buildings {
		c := b.Outline()
		r := xys(c[:])
		if area(r) < 0 {
			reverse(r)
		}
		rects[i] = r
		a, bb := boxOf(r)
		boxes[i] = [2]xy{a.sub(xy{far, far}), bb.add(xy{far, far})}
		lo = xy{min(lo.x, boxes[i][0].x), min(lo.y, boxes[i][0].y)}
		hi = xy{max(hi.x, boxes[i][1].x), max(hi.y, boxes[i][1].y)}
	}
	near := newTGrid(lo, hi, 16, len(boxes), func(i int) (xy, xy) {
		return boxes[i][0], boxes[i][1]
	})
	var banded []tPiece
	for _, b := range bands {
		p := tPiece{ring: b.at[:], label: labelBand, kind: 1}
		p.lo, p.hi = boxOf(p.ring)
		box := [2]xy{p.lo, p.hi}
		if !boxesMeet(box, [2]xy{lo, hi}) || thin(p.ring) {
			continue
		}
		touches := false
		near.each(p.lo, p.hi, func(j int32) {
			touches = touches || boxesMeet(box, boxes[j])
		})
		if touches {
			banded = append(banded, p)
		}
	}
	banded = append(banded, gapsOf(banded, lo, hi)...)
	tris := trisOf(bands)
	s := samplesOf(rects)
	reach := make([]int, len(rects))
	for i, r := range rects {
		reach[i] = reachOf(r, g, rule)
	}
	cells := make([][]xy, len(s.at))
	redo := make([]int, len(rects))
	for i := range redo {
		redo[i] = i
	}
	var segs []tSeg
	var moments []tMoments
	for {
		s.regions(rects, rule.reaches, reach, redo, cells)
		pieces := make([]tPiece, 0, len(rects)+len(banded)+len(cells))
		for i, r := range rects {
			p := tPiece{ring: r, label: int32(i), kind: 0}
			p.lo, p.hi = boxOf(r)
			pieces = append(pieces, p)
		}
		pieces = append(pieces, banded...)
		for i, r := range rects {
			// a slit between two buildings narrower than a gap is the nearer one's of the two
			p := tPiece{ring: roundedOf(r, terraceGap/2), label: int32(i), kind: 2}
			p.lo, p.hi = boxOf(p.ring)
			pieces = append(pieces, p)
		}
		for si, cell := range cells {
			if cell != nil {
				p := tPiece{ring: cell, label: int32(s.building[si]), kind: 3}
				p.lo, p.hi = boxOf(cell)
				pieces = append(pieces, p)
			}
		}
		segs = boundaryOf(pieces, lo, hi)
		var open []float64
		t.plots, moments, open = plotsOf(segs, rects, bands, tris, rule.slope, g)
		redo = redo[:0]
		for i := range t.plots {
			t.plots[i].reach = float32(rule.reaches[reach[i]])
			if open[i] > rule.wall && reach[i] < len(rule.reaches)-1 {
				reach[i]++
				redo = append(redo, i)
			}
		}
		if len(redo) == 0 {
			break
		}
	}
	return t, moments, segs, tris
}

// naturalOf marks the plots whose planes lie within the rule's natural of the ground at every
// corner of them, and is the plots with those left out of every platform
func naturalOf(plots []terracePlot, g func(geom.Vec) float32, rule terraceRule) []terracePlot {
	if rule.natural <= 0 {
		return plots
	}
	out := slices.Clone(plots)
	for i := range plots {
		p := &plots[i]
		if len(p.rings) == 0 {
			continue
		}
		near := true
		for _, r := range p.rings {
			for _, v := range r {
				if math.Abs(p.own.height(xyOf(v))-float64(g(v))) > rule.natural {
					near = false
					break
				}
			}
		}
		if near {
			p.natural, out[i].rings = true, nil
		}
	}
	return out
}

// naturalAprons are the plots staying on the ground paved as aprons at the ground's heights
func naturalAprons(plots []terracePlot, g func(geom.Vec) float32) []Apron {
	var out []Apron
	for _, p := range plots {
		if !p.natural || len(p.rings) == 0 {
			continue
		}
		tr := topOf(terrace{rings: p.rings, plane: p.own})
		if len(tr.Middle) == 0 {
			continue
		}
		a := Apron{Rings: p.rings, Middle: tr.Middle}
		for _, t := range tr.Middle {
			a.Highs = append(a.Highs, [3]float32{g(t[0]), g(t[1]), g(t[2])})
		}
		out = append(out, a)
	}
	return out
}

// bankedAprons are the plots staying on the ground paved as aprons at the ground's heights
// banked as b says, their edges cut a bankApart apart where the bank reaches them, so their
// paving lies on the slope as the ground beside them does
func bankedAprons(plots []terracePlot, g func(geom.Vec) float32, b *terraceBanks) []Apron {
	var out []Apron
	for _, p := range plots {
		if !p.natural || len(p.rings) == 0 {
			continue
		}
		rings := p.rings
		if b != nil {
			rings = make([][]geom.Vec, len(p.rings))
			for i, r := range p.rings {
				rings[i] = b.cut(r)
			}
		}
		tr := topOf(terrace{rings: rings, plane: p.own})
		if len(tr.Middle) == 0 {
			continue
		}
		a := Apron{Rings: rings, Middle: tr.Middle}
		at := func(v geom.Vec) float32 { return g(v) + float32(b.at(xyOf(v))) }
		for _, t := range tr.Middle {
			a.Highs = append(a.Highs, [3]float32{at(t[0]), at(t[1]), at(t[2])})
		}
		out = append(out, a)
	}
	return out
}

// cut is a ring with its edges cut bankApart apart or nearer wherever the bank reaches them
func (b *terraceBanks) cut(r []geom.Vec) []geom.Vec {
	var out []geom.Vec
	for k, v := range r {
		out = append(out, v)
		a, c := xyOf(v), xyOf(r[(k+1)%len(r)])
		n := int(math.Ceil(c.sub(a).len() / bankApart))
		banked := false
		for s := 0; s <= n && !banked; s++ {
			banked = b.at(a.add(c.sub(a).mul(float64(s)/float64(n)))) != 0
		}
		if !banked {
			continue
		}
		for s := 1; s < n; s++ {
			out = append(out, a.add(c.sub(a).mul(float64(s)/float64(n))).vec())
		}
	}
	return out
}

// naturalTops are the plots staying on the ground as the tops an apron's pocket is bounded by
func naturalTops(plots []terracePlot) []Terrace {
	var out []Terrace
	for _, p := range plots {
		if p.natural && len(p.rings) > 0 {
			out = append(out, Terrace{Rings: p.rings, plane: p.own})
		}
	}
	return out
}

// reachOf is the first of the rule's reaches a plot round a building may reach as the ground's
// slope there says: a plane at the cap through its middle steps no higher than the wall at that
// reach from its walls
func reachOf(r []xy, g func(geom.Vec) float32, rule terraceRule) int {
	mid := xy{}
	for _, p := range r {
		mid = mid.add(p.mul(1 / float64(len(r))))
	}
	at := func(dx, dy float64) float64 { return float64(g(mid.add(xy{dx, dy}).vec())) }
	const d = 8.0
	way := xy{at(d, 0) - at(-d, 0), at(0, d) - at(0, -d)}.mul(1 / (2 * d))
	over := way.len() - rule.slope
	if over <= 0 {
		return 0
	}
	u := way.unit()
	half := 0.0
	for _, p := range r {
		half = max(half, math.Abs(p.sub(mid).dot(u)))
	}
	for k, reach := range rule.reaches {
		if over*(half+reach) <= rule.wall {
			return k
		}
	}
	return len(rule.reaches) - 1
}

// Terrace is a platform of one plane the ground round buildings lies on: its outline and
// holes, its top in triangles and its edges standing as walls down its steps.
type Terrace struct {
	Rings  [][]geom.Vec
	Middle [][3]geom.Vec
	Walls  []TerraceWall
	plane  terracePlane
}

// Height is how high the terrace stands at a place.
func (t *Terrace) Height(at geom.Vec) float32 { return float32(t.plane.height(xyOf(at))) }

// TerraceWall is a stretch of a terrace's edge standing as a wall from A to B: how high its
// foot and its top stand at either end, and whether it faces out of the terrace.
type TerraceWall struct {
	A, B      geom.Vec
	Low, High [2]float32
	Out       bool
}

// terraceLeast is how far a terrace's neighbour stands over it to stand its own wall down,
// metres, and terraceSkirt how far a wall reaches under the lower of its sides
const (
	terraceLeast = 0.005
	terraceSkirt = 0.1
)

// Terrace lays the terraces the ground round the buildings lies on, and the aprons in the narrow
// pockets of open ground between them, the roads and the buildings: each building's plot the
// ground nearer it than any other's, as far as reach from its walls and narrower where a step
// to the ground would stand higher than wall, off the roads, on a plane no steeper than slope
// (a rise a metre along) fitted to the ground and to the roads it fronts, neighbours whose planes
// lie within fit of one over both sharing that one; each zero, its default. The ground under a
// building is laid level at its terrace's height at its door, FloorOver under its floor.
func (o *On) Terrace(ground func(geom.Vec) float32, r TerraceRule) {
	rule := terraceRuleOf(r)
	bands := terraceBands(o)
	t := terracesOf(o.Buildings, bands, ground, rule)
	st := &terraceState{plots: t.plots, platforms: t.platforms, tops: topsOf(t.platforms)}
	tris := trisOf(bands)
	pockets, _ := apronsOf(bands, tris, append(st.laid(), naturalTops(st.plots)...),
		rectsOf(o.Buildings), ground)
	held := apronIndex(append(naturalAprons(st.plots, ground), pockets...))
	st.aprons = append(pockets, gapAprons(bands, tris, held, ground)...)
	o.kept = &Terraced{rule: r, built: builtOf(o.Buildings), bands: bandGrid(bands), state: st}
	o.lay(st, bands, ground, rule.bank)
}

// lay has the On carry a state of its terraces over the ground g: their tops with their walls,
// a terrace's walls down to the aprons past it and to the open ground banked as steeply as bank
// and no nearer the roads' bands than it allows, the plots left on it paved on its banked
// heights, the aprons, and each building's pad at its terrace's height
func (o *On) lay(st *terraceState, bands []terraceTri, g func(geom.Vec) float32, bank float64) {
	o.banks = banksOf(st, apronIndex(st.aprons), bands, g, bank)
	all := append(bankedAprons(st.plots, g, o.banks), st.aprons...)
	aprons := apronIndex(all)
	o.Terraces, o.Aprons = nil, all
	for k := range st.platforms {
		p := &st.platforms[k]
		if len(p.rings) == 0 {
			continue
		}
		tr := st.tops[k]
		tr.Walls = nil
		for _, rs := range p.runs {
			for _, r := range rs {
				if r.side == acrossOpen {
					// what lies past it is an apron where one does, else the ground banked, told
					// along a bank as often as the ground's points stand
					r.steps = slices.Clone(r.steps)
					if o.banks != nil {
						r.path = pieces(r.path, bankApart)
						r.steps = make([]float32, len(r.path))
					}
					for q, at := range r.path {
						z, ok := aprons.at(at)
						if !ok {
							z = g(at) + float32(o.banks.at(xyOf(at)))
						}
						r.steps[q] = z - float32(tr.plane.height(xyOf(at)))
					}
				}
				tr.Walls = append(tr.Walls, wallsOf(r, tr.plane)...)
			}
		}
		o.Terraces = append(o.Terraces, tr)
	}
	for i := range o.Plazas {
		p := &o.Plazas[i]
		if p.Kind != Building || p.Building >= len(st.plots) {
			continue
		}
		plot := st.plots[p.Building]
		if plot.platform < 0 || len(st.platforms[plot.platform].rings) == 0 {
			continue
		}
		b := o.Buildings[p.Building]
		at := b.Mid
		if b.Wide > 0 {
			at = b.Door
		}
		pad := float32(st.platforms[plot.platform].plane.height(xyOf(at))) - mapfile.FloorOver
		for k := range p.Heights {
			p.Heights[k] = pad
		}
		for k := range p.Highs {
			p.Highs[k] = [3]float32{pad, pad, pad}
		}
	}
}

// topsOf are the platforms' tops, one a platform, none of one with no outline
func topsOf(platforms []terrace) []Terrace {
	out := make([]Terrace, len(platforms))
	for k, p := range platforms {
		out[k] = topOf(p)
	}
	return out
}

// topOf is a platform's top: its outline, its plane and its surface in triangles
func topOf(p terrace) Terrace {
	if len(p.rings) == 0 {
		return Terrace{}
	}
	tr := Terrace{Rings: p.rings, plane: p.plane}
	var outer, holes [][]geom.Vec
	for _, r := range p.rings {
		if area(xys(r)) > 0 {
			outer = append(outer, r)
		} else {
			holes = append(holes, r)
		}
	}
	for _, r := range outer {
		var in [][]geom.Vec
		for _, h := range holes {
			if inside(xys(r), xyOf(h[0])) {
				in = append(in, h)
			}
		}
		tr.Middle = append(tr.Middle, cutOf(r, in)...)
	}
	return tr
}

// rectsOf are the buildings' outlines
func rectsOf(buildings []mapfile.Footprint) [][]xy {
	out := make([][]xy, len(buildings))
	for i, b := range buildings {
		c := b.Outline()
		out[i] = xys(c[:])
	}
	return out
}

// wallsOf are the walls a run of a terrace's edge stands, the terrace on its left: along every
// stretch past which the ground, a road or an apron lies, and down to every lower terrace
func wallsOf(r terraceRun, plane terracePlane) []TerraceWall {
	var out []TerraceWall
	for k := 1; k < len(r.path); k++ {
		a, b := r.path[k-1], r.path[k]
		step := (r.steps[k-1] + r.steps[k]) / 2
		if r.side == acrossPlatform && step > terraceLeast {
			// the higher one's wall
			continue
		}
		za, zb := plane.height(xyOf(a)), plane.height(xyOf(b))
		top := [2]float32{float32(za), float32(zb)}
		other := [2]float32{top[0] + r.steps[k-1], top[1] + r.steps[k]}
		w := TerraceWall{A: a, B: b, Out: step <= 0}
		for e := range 2 {
			// down past the lower side, no crack left between the top and what lies past it
			w.Low[e] = min(top[e], other[e]) - terraceSkirt
			w.High[e] = max(top[e], other[e])
		}
		out = append(out, w)
	}
	return out
}

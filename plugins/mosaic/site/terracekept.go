package site

import (
	"compress/gzip"
	"encoding/gob"
	"errors"
	"hash/fnv"
	"io"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// bandSquare is the side of the squares the roads' bands are told apart by, metres, and
// terraceMargin how far past a plot's reach a change of the roads is looked for
const (
	bandSquare    = 8.0
	terraceMargin = 2.0
)

// terraceState is the terraces worked out: each building's plot, the platforms, their tops by
// platform (none of one with no outline) and the aprons
type terraceState struct {
	plots     []terracePlot
	platforms []terrace
	tops      []Terrace
	aprons    []Apron
	// the boxes round what differs from the state worked out whole
	changed []geom.AABB
}

// laid are the tops of the platforms with an outline
func (st *terraceState) laid() []Terrace {
	var out []Terrace
	for _, t := range st.tops {
		if len(t.Rings) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// Terraced is the terraces of a level worked out whole by Terrace, kept to lay them anew
// where its roads change (TerraceFrom) and written beside the level its bake makes.
type Terraced struct {
	rule  TerraceRule
	built uint64
	// each square's bands told by a sum of their triangles' hashes
	bands map[[2]int32]uint64
	state *terraceState
	// the state laid last, by the bands it was laid over
	lastBands uint64
	last      *terraceState
}

// Changed are the boxes round the tops and the aprons the last TerraceFrom laid otherwise than
// t has them, as they were and as they are.
func (t *Terraced) Changed() []geom.AABB {
	if t == nil || t.last == nil {
		return nil
	}
	return t.last.changed
}

// Terraced is what the On's last Terrace worked out, nil where none did.
func (o *On) Terraced() *Terraced { return o.kept }

// TerraceFrom lays the terraces as Terrace does, laying anew only what the roads changed since
// t was worked out reach: the plots of the buildings near a change and the platforms they and
// their neighbours lie on, every other platform's plane kept, so it may differ from what
// Terrace would lay. A t of other buildings or another rule, or nil, lays them whole.
func (o *On) TerraceFrom(t *Terraced, ground func(geom.Vec) float32, r TerraceRule) {
	if t == nil || t.rule != r || t.built != builtOf(o.Buildings) {
		o.Terrace(ground, r)
		return
	}
	bands := terraceBands(o)
	grid := bandGrid(bands)
	key := gridKey(grid)
	if t.last == nil || t.lastBands != key {
		st := t.state
		if changed := changedOf(t.bands, grid); len(changed) > 0 {
			st = t.near(changed, o.Buildings, bands, ground, terraceRuleOf(r))
		}
		t.last, t.lastBands = st, key
	}
	o.lay(t.last, bands, ground, terraceRuleOf(r).bank)
}

// near is the state laid anew where the bands changed in the squares changed
func (t *Terraced) near(changed map[[2]int32]bool, buildings []mapfile.Footprint,
	bands []terraceTri, g func(geom.Vec) float32, rule terraceRule) *terraceState {
	base := t.state
	far := rule.reaches[0] + 2*terraceApart + terraceMargin
	n := len(buildings)
	boxes := make([][2]xy, n)
	for i, b := range buildings {
		c := b.Outline()
		boxes[i][0], boxes[i][1] = boxOf(xys(c[:]))
	}
	reaches := func(lo, hi xy) bool {
		found := false
		squaresOf(lo, hi, func(sq [2]int32) { found = found || changed[sq] })
		return found
	}
	grow := func(b [2]xy, d float64) [2]xy { return [2]xy{b[0].sub(xy{d, d}), b[1].add(xy{d, d})} }
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	for _, b := range boxes {
		lo, hi = xy{min(lo.x, b[0].x), min(lo.y, b[0].y)}, xy{max(hi.x, b[1].x), max(hi.y, b[1].y)}
	}
	byBox := newTGrid(lo.sub(xy{1, 1}), hi.add(xy{1, 1}), 16, n,
		func(i int) (xy, xy) { return boxes[i][0], boxes[i][1] })
	// the buildings a change reaches, the platforms of those within reach of them and of the
	// platforms' neighbours laid anew, their planes kept
	changedNear := make([]bool, n)
	for i, b := range boxes {
		w := grow(b, far)
		changedNear[i] = reaches(w[0], w[1])
	}
	again := map[int]bool{}
	for i := range n {
		if !changedNear[i] {
			continue
		}
		w := grow(boxes[i], 2*far)
		byBox.each(w[0], w[1], func(j int32) {
			if p := base.plots[j].platform; p >= 0 {
				again[p] = true
			}
		})
	}
	for _, p := range keysOf(again) {
		for _, rs := range base.platforms[p].runs {
			for _, r := range rs {
				if r.side == acrossPlatform && r.other >= 0 {
					again[r.other] = true
				}
			}
		}
	}
	redo := slices.Clone(changedNear)
	for p := range again {
		for _, k := range base.platforms[p].plots {
			redo[k] = true
		}
	}
	// and those near them, which bound their plots as they stand
	in := slices.Clone(redo)
	for i := range n {
		if !redo[i] {
			continue
		}
		w := grow(boxes[i], 2*far)
		byBox.each(w[0], w[1], func(j int32) { in[j] = true })
	}
	var sub []int
	for i := range n {
		if in[i] {
			sub = append(sub, i)
		}
	}
	st := &terraceState{plots: slices.Clone(base.plots), platforms: slices.Clone(base.platforms),
		tops: slices.Clone(base.tops)}
	if len(sub) > 0 {
		t.relay(st, sub, redo, changedNear, again, buildings, boxes, bands, g, rule, far)
	}
	ringed := func(rings [][]geom.Vec) {
		if len(rings) > 0 {
			lo, hi := boxOf(xys(rings[0]))
			st.changed = append(st.changed, geom.NewAABB(lo.vec(), hi.vec()))
		}
	}
	// a platform laid anew changes where a plot laid anew lies, as it was and as it is, and its
	// walls round it: what of it lies elsewhere stands as it stood
	for i, near := range changedNear {
		if near {
			for _, r := range [][][]geom.Vec{base.plots[i].rings, st.plots[i].rings} {
				if len(r) > 0 {
					lo, hi := boxOf(xys(slices.Concat(r...)))
					st.changed = append(st.changed, geom.NewAABB(lo.sub(xy{1, 1}).vec(),
						hi.add(xy{1, 1}).vec()))
				}
			}
		}
	}
	st.aprons = t.apronsNear(st, changed, buildings, bands, g, far)
	kept := map[*geom.Vec]bool{}
	for _, a := range st.aprons {
		kept[&a.Rings[0][0]] = true
	}
	for _, a := range base.aprons {
		if !kept[&a.Rings[0][0]] {
			ringed(a.Rings)
		}
	}
	was := map[*geom.Vec]bool{}
	for _, a := range base.aprons {
		was[&a.Rings[0][0]] = true
	}
	for _, a := range st.aprons {
		if !was[&a.Rings[0][0]] {
			ringed(a.Rings)
		}
	}
	return st
}

// relay lays anew the plots of sub's buildings to redo and the platforms again, into st
func (t *Terraced) relay(st *terraceState, sub []int, redo, changedNear []bool,
	again map[int]bool, buildings []mapfile.Footprint, boxes [][2]xy, bands []terraceTri,
	g func(geom.Vec) float32, rule terraceRule, far float64) {
	base := t.state
	subB := make([]mapfile.Footprint, len(sub))
	lo, hi := xy{math.Inf(1), math.Inf(1)}, xy{math.Inf(-1), math.Inf(-1)}
	for s, i := range sub {
		subB[s] = buildings[i]
		lo, hi = xy{min(lo.x, boxes[i][0].x), min(lo.y, boxes[i][0].y)},
			xy{max(hi.x, boxes[i][1].x), max(hi.y, boxes[i][1].y)}
	}
	lo, hi = lo.sub(xy{far, far}), hi.add(xy{far, far})
	var subBands []terraceTri
	for _, b := range bands {
		blo, bhi := boxOf(b.at[:])
		if boxesMeet([2]xy{blo, bhi}, [2]xy{lo, hi}) {
			subBands = append(subBands, b)
		}
	}
	laid, moments, segs, tris := plotsLaid(subB, subBands, g, rule)
	naturalOf(laid.plots, g, rule)
	// a platform kept by its number, a new one past them
	whole := len(base.platforms)
	of := make([]int, len(sub))
	planes := map[int]terracePlane{}
	for s, i := range sub {
		switch p := base.plots[i].platform; {
		case changedNear[i]:
			of[s] = -2
		default:
			of[s] = p
			if p >= 0 {
				planes[p] = base.platforms[p].plane
			}
		}
		if changedNear[i] && (len(laid.plots[s].rings) == 0 || laid.plots[s].natural) {
			of[s] = -1
		}
	}
	shared := map[[2]int][]xy{}
	for _, sg := range segs {
		if sg.l >= 0 && sg.r >= 0 && sg.l != sg.r {
			a, b := int(sg.l), int(sg.r)
			shared[[2]int{a, b}] = append(shared[[2]int{a, b}], sg.a, sg.b)
			shared[[2]int{b, a}] = append(shared[[2]int{b, a}], sg.a, sg.b)
		}
	}
	// a plot laid anew joins a platform laid anew beside it whose plane fits it as it stands
	for s := range sub {
		if of[s] != -2 {
			continue
		}
		own := laid.plots[s].own
		best, cost := -1, math.Inf(1)
		for q := range sub {
			p := of[q]
			pts := shared[[2]int{s, q}]
			if p < 0 || !again[p] || len(pts) == 0 {
				continue
			}
			worst := 0.0
			for _, at := range pts {
				worst = max(worst, math.Abs(planes[p].height(at)-own.height(at)))
			}
			for _, r := range laid.plots[s].rings {
				for _, at := range xys(r) {
					worst = max(worst, math.Abs(planes[p].height(at)-own.height(at)))
				}
			}
			if worst <= rule.fit && worst < cost {
				best, cost = p, worst
			}
		}
		if best >= 0 {
			of[s] = best
		}
	}
	// the rest share planes among themselves as a whole bake has them
	rest := slices.Clone(laid.plots)
	for s := range rest {
		if of[s] != -2 {
			rest[s].rings = nil
		}
	}
	joined, restPlanes := platformsOf(rest, moments, segs, rule)
	for s := range sub {
		if of[s] == -2 {
			of[s] = whole + joined[s]
			planes[of[s]] = restPlanes[joined[s]]
		}
	}
	// the platforms' outlines laid over the plots as they now lie, numbered compactly
	compact := map[int]int{}
	var ids []int
	ofc := make([]int, len(sub))
	var planesc []terracePlane
	for s, p := range of {
		if p < 0 {
			ofc[s] = -1
			continue
		}
		c, ok := compact[p]
		if !ok {
			c = len(ids)
			compact[p] = c
			ids = append(ids, p)
			planesc = append(planesc, planes[p])
		}
		ofc[s] = c
	}
	outs := outlinesOf(laid.plots, ofc, planesc, segs, subBands, tris, g, rule)
	idOf := make([]int, len(outs))
	for k, pl := range outs {
		idOf[k] = ids[ofc[pl.plots[0]]]
	}
	for p := range again {
		st.platforms[p], st.tops[p] = terrace{}, Terrace{}
	}
	at := map[int]int{}
	for k := range outs {
		switch id := idOf[k]; {
		case id >= whole:
			at[k] = len(st.platforms)
			st.platforms, st.tops = append(st.platforms, terrace{}), append(st.tops, Terrace{})
		case again[id]:
			at[k] = id
		}
	}
	global := func(k int) int {
		if i, ok := at[k]; ok {
			return i
		}
		return idOf[k]
	}
	for k, pl := range outs {
		i, ok := at[k]
		if !ok {
			continue
		}
		for m := range pl.plots {
			pl.plots[m] = sub[pl.plots[m]]
		}
		runs := make([][]terraceRun, len(pl.runs))
		for q, rs := range pl.runs {
			runs[q] = slices.Clone(rs)
			for w := range runs[q] {
				if runs[q][w].side == acrossPlatform && runs[q][w].other >= 0 {
					runs[q][w].other = global(runs[q][w].other)
				}
			}
		}
		pl.runs = runs
		st.platforms[i], st.tops[i] = pl, topOf(pl)
	}
	for s, i := range sub {
		if !redo[i] {
			continue
		}
		p := laid.plots[s]
		if p.platform >= 0 {
			p.platform = global(p.platform)
		}
		st.plots[i] = p
	}
}

// apronsNear are the aprons laid anew within reach of the squares changed, the rest kept
func (t *Terraced) apronsNear(st *terraceState, changed map[[2]int32]bool,
	buildings []mapfile.Footprint, bands []terraceTri, g func(geom.Vec) float32,
	far float64) []Apron {
	var boxes [][2]xy
	for sq := range changed {
		lo := xy{float64(sq[0]) * bandSquare, float64(sq[1]) * bandSquare}
		boxes = append(boxes, [2]xy{lo.sub(xy{far, far}),
			lo.add(xy{bandSquare + far, bandSquare + far})})
	}
	for _, c := range st.changed {
		boxes = append(boxes, [2]xy{xyOf(c.TopLeft).sub(xy{terraceApron, terraceApron}),
			xyOf(c.BottomRight).add(xy{terraceApron, terraceApron})})
	}
	// overlapping boxes joined, so a pocket is laid in one of them
	for merged := true; merged; {
		merged = false
		for a := 0; a < len(boxes) && !merged; a++ {
			for b := a + 1; b < len(boxes); b++ {
				if boxesMeet(boxes[a], boxes[b]) {
					lo, hi := boxes[a][0], boxes[a][1]
					boxes[a] = [2]xy{{min(lo.x, boxes[b][0].x), min(lo.y, boxes[b][0].y)},
						{max(hi.x, boxes[b][1].x), max(hi.y, boxes[b][1].y)}}
					boxes = slices.Delete(boxes, b, b+1)
					merged = true
					break
				}
			}
		}
	}
	slices.SortFunc(boxes, func(a, b [2]xy) int {
		if a[0].y != b[0].y {
			return cmpF(a[0].y, b[0].y)
		}
		return cmpF(a[0].x, b[0].x)
	})
	meets := func(r []geom.Vec, box [2]xy) bool {
		lo, hi := boxOf(xys(r))
		return boxesMeet([2]xy{lo, hi}, box)
	}
	out := slices.DeleteFunc(slices.Clone(t.state.aprons), func(a Apron) bool {
		for _, b := range boxes {
			if meets(a.Rings[0], b) {
				return true
			}
		}
		return false
	})
	rects := rectsOf(buildings)
	tops := st.laid()
	const round = 10.0
	for _, inner := range boxes {
		outer := [2]xy{inner[0].sub(xy{round, round}), inner[1].add(xy{round, round})}
		within := [2]xy{outer[0].add(xy{1, 1}), outer[1].sub(xy{1, 1})}
		var bs []terraceTri
		for _, b := range bands {
			blo, bhi := boxOf(b.at[:])
			if boxesMeet([2]xy{blo, bhi}, outer) {
				bs = append(bs, b)
			}
		}
		var ts []Terrace
		for _, tp := range tops {
			if meets(tp.Rings[0], outer) {
				ts = append(ts, tp)
			}
		}
		var rs [][]xy
		for _, r := range rects {
			lo, hi := boxOf(r)
			if boxesMeet([2]xy{lo, hi}, outer) {
				rs = append(rs, r)
			}
		}
		var nat []terracePlot
		for _, p := range st.plots {
			if p.natural && len(p.rings) > 0 && meets(p.rings[0], outer) {
				nat = append(nat, p)
			}
		}
		tris := trisOf(bs)
		pockets, _ := apronsOf(bs, tris, append(ts, naturalTops(nat)...), rs, g)
		held := apronIndex(append(naturalAprons(nat, g), pockets...))
		laid := append(pockets, gapAprons(bs, tris, held, g)...)
		for _, a := range laid {
			lo, hi := boxOf(xys(a.Rings[0]))
			if meets(a.Rings[0], inner) && lo.x >= within[0].x && lo.y >= within[0].y &&
				hi.x <= within[1].x && hi.y <= within[1].y {
				out = append(out, a)
			}
		}
	}
	return out
}

func cmpF(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// keysOf is a copy of a set's keys, to walk while it grows
func keysOf(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// bandGrid tells each square the bands reach by the sum of the hashes of their triangles there
func bandGrid(bands []terraceTri) map[[2]int32]uint64 {
	out := map[[2]int32]uint64{}
	buf := make([]byte, 0, 4*21)
	for _, b := range bands {
		h := fnv.New64a()
		buf = buf[:0]
		for k := range 3 {
			for _, f := range [...]float64{b.at[k].x, b.at[k].y, b.z[k], b.kerb[k]} {
				bits := math.Float32bits(float32(f))
				buf = append(buf, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
			}
		}
		h.Write(buf)
		sum := h.Sum64()
		lo, hi := boxOf(b.at[:])
		squaresOf(lo, hi, func(sq [2]int32) { out[sq] += sum })
	}
	return out
}

// squaresOf walks the squares a box reaches
func squaresOf(lo, hi xy, fn func([2]int32)) {
	x0, x1 := int32(math.Floor(lo.x/bandSquare)), int32(math.Floor(hi.x/bandSquare))
	for y := int32(math.Floor(lo.y / bandSquare)); y <= int32(math.Floor(hi.y/bandSquare)); y++ {
		for x := x0; x <= x1; x++ {
			fn([2]int32{x, y})
		}
	}
}

// gridKey tells a grid of bands apart from another
func gridKey(grid map[[2]int32]uint64) uint64 {
	var sum uint64
	for sq, h := range grid {
		sum += h*0x9e3779b97f4a7c15 ^ uint64(uint32(sq[0]))<<32 ^ uint64(uint32(sq[1]))
	}
	return sum
}

// changedOf are the squares whose bands differ between two grids
func changedOf(was, now map[[2]int32]uint64) map[[2]int32]bool {
	out := map[[2]int32]bool{}
	for sq, h := range now {
		if was[sq] != h {
			out[sq] = true
		}
	}
	for sq := range was {
		if _, ok := now[sq]; !ok {
			out[sq] = true
		}
	}
	return out
}

// builtOf tells a list of buildings apart from another by their outlines
func builtOf(buildings []mapfile.Footprint) uint64 {
	h := fnv.New64a()
	buf := make([]byte, 0, 64)
	for _, b := range buildings {
		buf = buf[:0]
		c := b.Outline()
		for _, p := range c {
			for _, f := range [...]float32{p.X, p.Y} {
				bits := math.Float32bits(f)
				buf = append(buf, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
			}
		}
		h.Write(buf)
	}
	return h.Sum64()
}

// terracedVersion is the version of the terraces' file's format
const terracedVersion = 6

type keptPlane struct {
	At        geom.Vec
	Z, Dx, Dy float32
}

type keptRun struct {
	Path  []geom.Vec
	Side  int8
	Other int
	Steps []float32
}

type keptPlot struct {
	Rings    [][]geom.Vec
	Reach    float32
	Own      keptPlane
	Platform int
	Natural  bool
}

type keptPlatform struct {
	Plots []int
	Plane keptPlane
	Rings [][]geom.Vec
	Runs  [][]keptRun
	Open  int
}

type keptTop struct {
	Rings  [][]geom.Vec
	Middle [][3]geom.Vec
}

type keptFile struct {
	Version   int
	Rule      TerraceRule
	Built     uint64
	Bands     map[[2]int32]uint64
	Plots     []keptPlot
	Platforms []keptPlatform
	Tops      []keptTop
	Aprons    []Apron
}

func keptOf(p terracePlane) keptPlane { return keptPlane{p.at, p.z, p.dx, p.dy} }

func planeOf(p keptPlane) terracePlane { return terracePlane{p.At, p.Z, p.Dx, p.Dy} }

// Write writes the terraces worked out in a form ReadTerraced reads.
func (t *Terraced) Write(w io.Writer) error {
	st := t.state
	f := keptFile{Version: terracedVersion, Rule: t.rule, Built: t.built, Bands: t.bands,
		Aprons: st.aprons}
	for _, p := range st.plots {
		f.Plots = append(f.Plots, keptPlot{p.rings, p.reach, keptOf(p.own), p.platform,
			p.natural})
	}
	for k, p := range st.platforms {
		kp := keptPlatform{Plots: p.plots, Plane: keptOf(p.plane), Rings: p.rings, Open: p.open}
		for _, rs := range p.runs {
			var out []keptRun
			for _, r := range rs {
				out = append(out, keptRun{r.path, int8(r.side), r.other, r.steps})
			}
			kp.Runs = append(kp.Runs, out)
		}
		f.Platforms = append(f.Platforms, kp)
		f.Tops = append(f.Tops, keptTop{st.tops[k].Rings, st.tops[k].Middle})
	}
	z := gzip.NewWriter(w)
	if err := gob.NewEncoder(z).Encode(&f); err != nil {
		return err
	}
	return z.Close()
}

// ReadTerraced reads the terraces Write wrote.
func ReadTerraced(r io.Reader) (*Terraced, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	var f keptFile
	if err := gob.NewDecoder(z).Decode(&f); err != nil {
		return nil, err
	}
	if f.Version != terracedVersion || len(f.Tops) != len(f.Platforms) {
		return nil, errors.New("site: the terraces were written in another form")
	}
	st := &terraceState{aprons: f.Aprons}
	for _, p := range f.Plots {
		st.plots = append(st.plots, terracePlot{p.Rings, p.Reach, planeOf(p.Own), p.Platform,
			p.Natural})
	}
	for k, p := range f.Platforms {
		tp := terrace{plots: p.Plots, plane: planeOf(p.Plane), rings: p.Rings, open: p.Open}
		for _, rs := range p.Runs {
			var out []terraceRun
			for _, r := range rs {
				out = append(out, terraceRun{r.Path, terraceSide(r.Side), r.Other, r.Steps})
			}
			tp.runs = append(tp.runs, out)
		}
		st.platforms = append(st.platforms, tp)
		top := Terrace{Rings: f.Tops[k].Rings, Middle: f.Tops[k].Middle}
		if len(top.Rings) > 0 {
			top.plane = tp.plane
		}
		st.tops = append(st.tops, top)
	}
	return &Terraced{rule: f.Rule, built: f.Built, bands: f.Bands, state: st}, nil
}

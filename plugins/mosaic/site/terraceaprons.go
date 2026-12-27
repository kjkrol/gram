package site

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
)

// terraceApron is how wide a pocket of open ground the roads, the terraces and the buildings
// enclose is at the most to be laid as an apron, metres: its area over half its outline; and
// apronProbe how far past its edge the height of the band there is asked; apronKerbed how
// far apart two bands' heights at a corner still stand it at the higher, a kerb over the other;
// apronRamp how steeply it rises or falls at the most from a road to what else it meets
const (
	terraceApron = 4.0
	apronProbe   = 0.05
	apronKerbed  = 1.5 * terraceKerb
	apronRamp    = 1.0 / 6
)

// Apron is a narrow pocket of open ground between roads and terraces laid as a surface joining
// the roads' edges: its outline and holes, its surface in triangles and their heights at their
// corners, and its edges standing as faces down to a road lower than it, a kerb.
type Apron struct {
	Rings  [][]geom.Vec
	Middle [][3]geom.Vec
	Highs  [][3]float32
	Walls  []TerraceWall
}

// Height is how high the apron stands at a place: as its triangle nearest the place does.
func (a *Apron) Height(at geom.Vec) float32 {
	p := xyOf(at)
	best, z := math.Inf(1), float32(0)
	for i, t := range a.Middle {
		ta, tb, tc := xyOf(t[0]), xyOf(t[1]), xyOf(t[2])
		d := tb.sub(ta).cross(tc.sub(ta))
		if d == 0 {
			continue
		}
		u, v := p.sub(ta).cross(tc.sub(ta))/d, tb.sub(ta).cross(p.sub(ta))/d
		far := 0.0
		if u < 0 || v < 0 || u+v > 1 {
			far = edgeDist([]xy{ta, tb, tc}, p)
		}
		if far < best {
			u, v = max(u, 0), max(v, 0)
			if u+v > 1 {
				u, v = u/(u+v), v/(u+v)
			}
			h := a.Highs[i]
			best = far
			z = h[0] + float32(u)*(h[1]-h[0]) + float32(v)*(h[2]-h[0])
		}
	}
	return z
}

// labelBuilding is what a building standing on no terrace is told by
const labelBuilding int32 = -3

// apronsOf are the pockets of open ground the bands, the terraces' tops and the buildings
// enclose, no wider than terraceApron, laid as aprons: each corner as high as the band beside
// it with its kerb, else as the terrace's top, a face down to a band lower than its edge; and
// how many pockets were too wide
func apronsOf(bands []terraceTri, tris *tGrid, tops []Terrace, rects [][]xy,
	g func(geom.Vec) float32) (aprons []Apron, wide int) {
	var pieces []tPiece
	add := func(ring []xy, label int32, kind int8) {
		if area(ring) < 0 {
			ring = append([]xy(nil), ring...)
			reverse(ring)
		}
		if len(ring) < 3 || thin(ring) {
			return
		}
		p := tPiece{ring: ring, label: label, kind: kind}
		p.lo, p.hi = boxOf(ring)
		pieces = append(pieces, p)
	}
	for _, r := range rects {
		add(r, labelBuilding, 0)
	}
	for _, b := range bands {
		add(b.at[:], labelBand, 1)
	}
	for k := range tops {
		for _, t := range tops[k].Middle {
			add(xys(t[:]), int32(k), 2)
		}
	}
	if len(pieces) == 0 {
		return nil, 0
	}
	lo, hi := pieces[0].lo, pieces[0].hi
	for _, p := range pieces {
		lo, hi = xy{min(lo.x, p.lo.x), min(lo.y, p.lo.y)}, xy{max(hi.x, p.hi.x), max(hi.y, p.hi.y)}
	}
	segs := boundaryOf(pieces, lo, hi)
	var dir [][2]xy
	var across []int32
	for _, s := range segs {
		switch labelOpen {
		case s.l:
			dir, across = append(dir, [2]xy{s.a, s.b}), append(across, s.r)
		case s.r:
			dir, across = append(dir, [2]xy{s.b, s.a}), append(across, s.l)
		}
	}
	links := linksOf(dir)
	type loop struct {
		ring   []xy
		across []int32
		area   float64
	}
	var outer, holes []loop
	for _, l := range joinedLoops(links, loopsOf(links)) {
		if !closes(links, l) {
			continue
		}
		var lp loop
		for _, i := range l {
			lp.ring, lp.across = append(lp.ring, dir[i][0]), append(lp.across, across[i])
		}
		if lp.area = area(lp.ring); lp.area > 0 {
			outer = append(outer, lp)
		} else {
			holes = append(holes, lp)
		}
	}
	for _, o := range outer {
		rings, perimeter, net := []loop{o}, 0.0, o.area
		for _, h := range holes {
			if -h.area < o.area && inside(o.ring, h.ring[0]) {
				rings, net = append(rings, h), net+h.area
			}
		}
		for _, r := range rings {
			for k, p := range r.ring {
				perimeter += r.ring[(k+1)%len(r.ring)].sub(p).len()
			}
		}
		if net <= 0 || net/(perimeter/2) > terraceApron {
			wide++
			continue
		}
		var a Apron
		high := map[geom.Vec]float32{}
		var street []xy
		var vecRings [][]geom.Vec
		for _, r := range rings {
			n := len(r.ring)
			for k, p := range r.ring {
				// a corner beside a band as high as it, its kerb over it; else the terrace's
				in, on := r.across[(k+n-1)%n], r.across[k]
				z := float64(g(p.vec()))
				switch {
				case in == labelBand || on == labelBand:
					// as high as the band past each of its two edges, the higher of two
					// within a kerb of each other, else halfway: the apron ramps across
					var sum, lo, hi float64
					var count int
					prev, next := r.ring[(k+n-1)%n], r.ring[(k+1)%n]
					for _, e := range [2]struct {
						from, to xy
						band     bool
					}{{prev, p, in == labelBand}, {p, next, on == labelBand}} {
						if !e.band || e.to.sub(e.from).len() == 0 {
							continue
						}
						// the band lies on the edge's right, the apron on its left
						off := e.to.sub(e.from).unit().left().mul(-apronProbe)
						mid := e.from.add(e.to).mul(0.5)
						near := p.add(off).add(mid.sub(p).mul(0.1))
						zb, kerb := bandNear(bands, tris, p, near, g)
						if count == 0 || zb+kerb < lo {
							lo = zb + kerb
						}
						if count == 0 || zb+kerb > hi {
							hi = zb + kerb
						}
						sum, count = sum+zb+kerb, count+1
					}
					switch {
					case count == 0:
						zb, kerb := bandAt(bands, tris, p, g)
						z = zb + kerb
					case hi-lo <= apronKerbed:
						z = hi
					default:
						z = sum / float64(count)
					}
					street = append(street, p)
				case on >= 0:
					z = tops[on].plane.height(p)
				case in >= 0:
					z = tops[in].plane.height(p)
				}
				high[p.vec()] = float32(z)
			}
			v := vecsOf(r.ring)
			a.Rings, vecRings = append(a.Rings, v), append(vecRings, v)
		}
		streetwards(high, street)
		a.Middle = cutOf(vecRings[0], vecRings[1:])
		if len(a.Middle) == 0 {
			continue
		}
		for _, t := range a.Middle {
			a.Highs = append(a.Highs, [3]float32{high[t[0]], high[t[1]], high[t[2]]})
		}
		for _, r := range rings {
			n := len(r.ring)
			for k, p := range r.ring {
				if r.across[k] != labelBand {
					continue
				}
				q := r.ring[(k+1)%n]
				zp, _ := bandAt(bands, tris, p, g)
				zq, _ := bandAt(bands, tris, q, g)
				hp, hq := high[p.vec()], high[q.vec()]
				if float64(hp)-zp < terraceLeast && float64(hq)-zq < terraceLeast {
					continue
				}
				a.Walls = append(a.Walls, TerraceWall{A: p.vec(), B: q.vec(),
					Low: [2]float32{float32(zp), float32(zq)}, High: [2]float32{hp, hq}, Out: true})
			}
		}
		aprons = append(aprons, a)
	}
	return aprons, wide
}

// streetwards keeps the corners of an apron off its roads within apronRamp of the nearest corner
// on one: a street stays level, a terrace or a building it does not reach stands over it or
// under it by a wall
func streetwards(high map[geom.Vec]float32, street []xy) {
	if len(street) == 0 {
		return
	}
	on := map[geom.Vec]bool{}
	for _, p := range street {
		on[p.vec()] = true
	}
	for v, z := range high {
		if on[v] {
			continue
		}
		p, best, near := xyOf(v), math.Inf(1), street[0]
		for _, q := range street {
			if d := q.sub(p).len(); d < best {
				best, near = d, q
			}
		}
		zs, reach := float64(high[near.vec()]), best*apronRamp
		high[v] = float32(zs + max(-reach, min(reach, float64(z)-zs)))
	}
}

// apronsAt finds the apron a place lies on or within 5 cm of
type apronsAt struct {
	all  []Apron
	grid *tGrid
}

func apronIndex(all []Apron) apronsAt {
	if len(all) == 0 {
		return apronsAt{}
	}
	boxes := make([][2]xy, len(all))
	for i, a := range all {
		boxes[i][0], boxes[i][1] = boxOf(xys(a.Rings[0]))
	}
	lo, hi := boxes[0][0], boxes[0][1]
	for _, b := range boxes {
		lo, hi = xy{min(lo.x, b[0].x), min(lo.y, b[0].y)}, xy{max(hi.x, b[1].x), max(hi.y, b[1].y)}
	}
	return apronsAt{all, newTGrid(lo.sub(xy{1, 1}), hi.add(xy{1, 1}), 8, len(all),
		func(i int) (xy, xy) { return boxes[i][0].sub(xy{1, 1}), boxes[i][1].add(xy{1, 1}) })}
}

// at is how high the apron a place lies on stands there, false where it lies on none
func (x apronsAt) at(p geom.Vec) (float32, bool) {
	if x.grid == nil {
		return 0, false
	}
	q := xyOf(p)
	c, r := x.grid.cell(q)
	for _, i := range x.grid.bucket(c, r) {
		a := &x.all[i]
		for _, ring := range a.Rings {
			if edgeDist(xys(ring), q) < 0.05 {
				return a.Height(p), true
			}
		}
		if inside(xys(a.Rings[0]), q) {
			return a.Height(p), true
		}
	}
	return 0, false
}

// gapAprons are the gaps narrower than terraceGap between the bands that no apron holds laid
// as aprons, each corner as high as the band it lies on: no ground shows in such a seam
func gapAprons(bands []terraceTri, tris *tGrid, held apronsAt, g func(geom.Vec) float32) []Apron {
	var pieces []tPiece
	for _, b := range bands {
		p := tPiece{ring: b.at[:], label: labelBand, kind: 1}
		if thin(p.ring) {
			continue
		}
		p.lo, p.hi = boxOf(p.ring)
		pieces = append(pieces, p)
	}
	if len(pieces) == 0 {
		return nil
	}
	lo, hi := pieces[0].lo, pieces[0].hi
	for _, p := range pieces {
		lo, hi = xy{min(lo.x, p.lo.x), min(lo.y, p.lo.y)}, xy{max(hi.x, p.hi.x), max(hi.y, p.hi.y)}
	}
	var out []Apron
	for _, f := range gapsOf(pieces, lo, hi) {
		mid := xy{}
		for _, p := range f.ring {
			mid = mid.add(p.mul(1 / float64(len(f.ring))))
		}
		if _, ok := held.at(mid.vec()); ok {
			continue
		}
		a := Apron{Rings: [][]geom.Vec{vecsOf(f.ring)}}
		for q := 2; q < len(f.ring); q++ {
			tri := [3]xy{f.ring[0], f.ring[q-1], f.ring[q]}
			var h [3]float32
			for k, p := range tri {
				z, _ := bandAt(bands, tris, p, g)
				h[k] = float32(z)
			}
			a.Middle = append(a.Middle, [3]geom.Vec{tri[0].vec(), tri[1].vec(), tri[2].vec()})
			a.Highs = append(a.Highs, h)
		}
		out = append(out, a)
	}
	return out
}

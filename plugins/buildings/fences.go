package buildings

import (
	"slices"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

// a fence of a model standing its rooms on the board: the wall it is to a body, how high it
// reaches and the lowest of the buckets it lies in
type fence struct {
	wall        collide.FieldWall
	bottom, top float32
	first       [2]int32
}

// fences are the walls the models whose rooms are laid on the board are to a body beyond their
// rooms' floors: the free sides of the steps before their doors, those between their rooms but
// for the doors there, and the sides of their flights of stairs within, from the floor each
// climbs from up past the one it leads onto, round the hole it leaves there but at its head; by
// the buckets of the plane they lie in, span a side, laid anew as the buildings standing change
// (stale) and a sector's as its rooms are laid or taken down (due)
type fences struct {
	p     *Plugin
	stale bool
	span  float32
	walls []fence
	at    map[[2]int32][]int32
	// the fences of the sectors laid, and the sectors whose are to be laid anew
	bySector map[int][]fence
	due      map[int]bool
}

var _ collision.Walled = (*fences)(nil)

func (f *fences) bucket(v float32) int32 { return int32(f32.Floor(v / f.span)) }

// dirty has the fences of the sector k laid anew as a body next asks
func (f *fences) dirty(k int) { f.due[k] = true }

// lay lays the fences of the sectors due anew, of every sector laid where stale, on the ground
// the board has
func (f *fences) lay() {
	p := f.p
	if f.stale {
		f.stale = false
		clear(f.bySector)
		for k := range p.Res.Laid {
			f.due[k] = true
		}
	}
	if len(f.due) == 0 {
		return
	}
	ground := p.boardGround()
	for k := range f.due {
		delete(f.bySector, k)
		if !p.Res.Laid[k] {
			continue
		}
		var sector []fence
		for n, b := range p.built[k] {
			spec := p.types.specs[b.Kind]
			l, ok := p.laidOut(spec, b.Row)
			if !ok {
				continue
			}
			key := fenceKey(k, n)
			for i, w := range f.of(spec, l, ground) {
				w.wall.Cell = key | uint64(i)
				sector = append(sector, w)
			}
		}
		f.bySector[k] = sector
	}
	clear(f.due)
	f.walls = f.walls[:0]
	clear(f.at)
	for _, k := range sortedKeys(f.bySector) {
		for _, w := range f.bySector[k] {
			f.add(w)
		}
	}
}

// fenceKey is the first key of the fences of the building standing n-th in the sector, apart
// from the cells' and the doors' keys
func fenceKey(sector, n int) uint64 { return 3<<62 | uint64(sector)<<32 | uint64(n)<<8 }

// of are the fences of the building of spec, a model laid out as l, on the ground ground gives
func (f *fences) of(spec Spec, l layout, ground func(geom.Vec) float32) []fence {
	var out []fence
	rooms := f.p.houses(spec, l, ground)
	d := spec.hung
	foot := f.p.footOf(spec, l.b, ground)
	floor := foot + d.floor
	steps := f.p.steps(spec, l.b, foot, ground, &l)
	th := railThick * d.wide
	if steps.treads > 0 {
		side := geom.NewVec(-l.out.Y, l.out.X)
		sill, half := l.b.placed(d.at), stairWide*d.wide/2
		low := ground(steps.foot)
		for _, s := range steps.steps {
			low = min(low, s.foot)
		}
		rail := func(a, b geom.Vec, open collide.Ends) fence {
			return fence{
				wall:   collide.FieldWall{A: a, B: b, Half: railThick * d.wide / 2, Open: open},
				bottom: low,
				top:    floor + railHigh*d.wide,
			}
		}
		switch steps.shape {
		case rightWinding, leftWinding:
			// along either side of the line a walk climbs them by, on to the house's face
			climb := laidFlight{line: []geom.Vec{steps.foot, steps.turn, steps.head, sill},
				wide: 2 * half}
			for _, sign := range [2]float32{-1, 1} {
				line := climb.side(sign * (half + railThick*d.wide/2))
				for j := range len(line) - 1 {
					open := collide.Ends(0)
					if j == 0 {
						open = collide.EndA
					}
					out = append(out, rail(line[j], line[j+1], open))
				}
			}
		case rightStairs, leftStairs:
			// round the landing's far end from the house's face and along the steps' outer side
			// to their foot
			sign := float32(1)
			if steps.shape == leftStairs {
				sign = -1
			}
			at := func(along, across float32) geom.Vec {
				return off(sill, l.out, side, along, across)
			}
			corner := at(2*half, -sign*half)
			out = append(out, rail(at(0, -sign*half), corner, 0),
				rail(corner, at(2*half, sign*(half+float32(steps.treads)*stairTread*d.wide)),
					collide.EndB))
		default:
			// along either side of the landing and the steps, from the house's face to their foot
			for _, sign := range [2]float32{-1, 1} {
				o := scaled(side, sign*half)
				out = append(out, rail(sill.Add(o), steps.foot.Add(o), collide.EndB))
			}
		}
	}
	for k, pass := range append(slices.Clone(l.between), l.shut...) {
		// along the edge the two rooms share, between their faces, but for their door; whole
		// where none leads through
		shut := k >= len(l.between)
		a, b := l.rooms[pass.a], l.rooms[pass.b]
		n := pass.across
		near := func(r planRoom, far bool) float32 {
			out := f32.Inf(1)
			if far {
				out = f32.Inf(-1)
			}
			for _, c := range [4][2]float32{{r.span.Min[0], r.span.Min[1]},
				{r.span.Max[0], r.span.Min[1]}, {r.span.Min[0], r.span.Max[1]},
				{r.span.Max[0], r.span.Max[1]}} {
				q := l.b.placed(c).Sub(pass.edge)
				if t := q.X*n.X + q.Y*n.Y; far {
					out = max(out, t)
				} else {
					out = min(out, t)
				}
			}
			return out
		}
		faceA, faceB := near(a, true), near(b, false)
		floor := foot + a.floor
		on := scaled(n, (faceA+faceB)/2)
		along := geom.NewVec(-n.Y, n.X)
		ends := [2]geom.Vec{pass.edge.Sub(scaled(along, pass.reach)).Add(on),
			pass.edge.Add(scaled(along, pass.reach)).Add(on)}
		spans := [][2]geom.Vec{{ends[0], pass.from.Add(on)}, {pass.to.Add(on), ends[1]}}
		opens := []collide.Ends{collide.EndB, collide.EndA}
		if shut {
			spans, opens = [][2]geom.Vec{{ends[0], ends[1]}}, []collide.Ends{0}
		}
		for j, span := range spans {
			out = append(out, fence{
				wall: collide.FieldWall{
					A:    span[0],
					B:    span[1],
					Half: max((faceB-faceA)/2, 0),
					Open: opens[j],
				},
				bottom: floor,
				top:    floor + max(rooms[pass.a].clear, rooms[pass.b].clear),
			})
		}
	}
	for _, fl := range l.flights {
		low, up := foot+l.rooms[fl.from].floor, foot+l.rooms[fl.room].floor
		rail := func(a, b geom.Vec, bottom float32, open collide.Ends) fence {
			return fence{
				wall:   collide.FieldWall{A: a, B: b, Half: th / 2, Open: open},
				bottom: bottom,
				top:    up + railHigh*d.wide,
			}
		}
		for _, side := range [2]float32{-1, 1} {
			line := fl.side(side * (fl.wide + th) / 2)
			for j := range len(line) - 1 {
				var open collide.Ends
				if j == 0 {
					open |= collide.EndA
				}
				if j == len(line)-2 {
					open |= collide.EndB
				}
				out = append(out, rail(line[j], line[j+1], low, open))
			}
		}
		// across its foot, on the floor it leads onto alone, but where the next flight up climbs
		// from that floor over its foot, a stair hall's, whose first steps roof this one
		if fl.climbedOver(l.flights) {
			continue
		}
		u := lengthOf(fl.line[1].Sub(fl.line[0]))
		n := geom.NewVec(-u.Y, u.X)
		end := fl.line[0].Sub(scaled(u, th/2))
		reach := (fl.wide + th) / 2
		out = append(out, rail(end.Sub(scaled(n, reach)), end.Add(scaled(n, reach)),
			up-stairRiser*d.wide, 0))
	}
	return out
}

// climbedOver reports whether a flight of flights climbs from the room f leads onto over f's foot
func (f laidFlight) climbedOver(flights []laidFlight) bool {
	m := f.line[0].Sub(f.stair.Line[0])
	for _, o := range flights {
		if o.cell == f.cell && o.from == f.room {
			if _, on := o.stair.Along(f.line[0].Sub(m)); on {
				return true
			}
		}
	}
	return false
}

// side is f's line off as far as by to its left, where it turns where the lines either side of
// the turn meet
func (f laidFlight) side(by float32) []geom.Vec {
	n := len(f.line)
	out := make([]geom.Vec, n)
	var last geom.Vec
	for k := range n {
		var normal geom.Vec
		if k < n-1 {
			u := lengthOf(f.line[k+1].Sub(f.line[k]))
			normal = geom.NewVec(-u.Y, u.X)
		}
		switch {
		case k == 0:
			out[k] = f.line[k].Add(scaled(normal, by))
		case k == n-1:
			out[k] = f.line[k].Add(scaled(last, by))
		default:
			mitre := last.Add(normal)
			out[k] = f.line[k].Add(scaled(mitre, by/(1+last.X*normal.X+last.Y*normal.Y)))
		}
		last = normal
	}
	return out
}

// add notes w under every bucket it lies over
func (f *fences) add(w fence) {
	i := int32(len(f.walls))
	lo := geom.NewVec(min(w.wall.A.X, w.wall.B.X)-w.wall.Half,
		min(w.wall.A.Y, w.wall.B.Y)-w.wall.Half)
	hi := geom.NewVec(max(w.wall.A.X, w.wall.B.X)+w.wall.Half,
		max(w.wall.A.Y, w.wall.B.Y)+w.wall.Half)
	w.first = [2]int32{f.bucket(lo.X), f.bucket(lo.Y)}
	f.walls = append(f.walls, w)
	for x := f.bucket(lo.X); x <= f.bucket(hi.X); x++ {
		for y := f.bucket(lo.Y); y <= f.bucket(hi.Y); y++ {
			f.at[[2]int32{x, y}] = append(f.at[[2]int32{x, y}], i)
		}
	}
}

// Walls visits the fences a body spanning band may overlap within box, each once.
func (f *fences) Walls(_ world.Layers, band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	if f.stale || len(f.due) > 0 {
		f.lay()
	}
	if len(f.walls) == 0 {
		return
	}
	x0, y0 := f.bucket(box.TopLeft.X), f.bucket(box.TopLeft.Y)
	x1, y1 := f.bucket(box.BottomRight.X), f.bucket(box.BottomRight.Y)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, i := range f.at[[2]int32{x, y}] {
				w := &f.walls[i]
				// in the first bucket the two share alone
				if x != max(x0, w.first[0]) || y != max(y0, w.first[1]) {
					continue
				}
				if !band.Meets(collision.Band{Bottom: w.bottom, Top: w.top}) {
					continue
				}
				if !visit(w.wall) {
					return
				}
			}
		}
	}
}

package roads

import (
	"fmt"
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/plugins/roads/site"
)

// The rules what is walked is laid by, metres: the least a footway or a flight of steps runs,
// the least a square or a car park covers, m², how far either side of its outline one in hand
// is drawn, and how far past a road's walked edge a crossing's line runs.
const (
	walkLeast   = 4
	areaLeast   = 36
	outlineHalf = 0.5
	crossPast   = 1
)

const pedestrian = "pedestrian"

// outlined reports whether what a highway lays is laid by its outline: a square or a car park
func outlined(highway string) bool { return site.Edit{Highway: highway}.Outlined() }

// walked reports whether a highway lays what is walked, no road
func walked(highway string) bool { return site.Edit{Highway: highway}.Walked() }

// sectionOf is the table's section what a highway lays is laid by
func sectionOf(highway string) string {
	if highway == site.AsSquare {
		return pedestrian
	}
	return highway
}

// walkOf is a feature as what is walked, its Highway the Edit's that lays it; false for a
// road's and for one the table lays none of
func (d *network) walkOf(f mapfile.Feature) (mapfile.Road, bool) {
	var highway string
	switch k := f.Kind(); {
	case k == mapfile.Pavement && f.Shape == mapfile.Line:
		highway = site.AsFootway
	case k == mapfile.Steps:
		highway = site.AsSteps
	case k == mapfile.Crossing && f.Shape == mapfile.Line:
		highway = site.AsCrossing
	case k == mapfile.Square:
		highway = site.AsSquare
	case k == mapfile.Parking:
		highway = site.AsParking
	default:
		return mapfile.Road{}, false
	}
	least := 2
	if outlined(highway) {
		least = 3
	}
	if _, ok := d.table.Sections[sectionOf(highway)]; !ok || len(f.Path) < least {
		return mapfile.Road{}, false
	}
	return mapfile.Road{Highway: highway, Tags: f.Tags, Path: f.Path}, true
}

// shown is the line what a highway lays along a line is drawn by: an outline closed
func shown(line []geom.Vec, highway string) []geom.Vec {
	if !outlined(highway) || len(line) < 3 {
		return line
	}
	return append(slices.Clone(line), line[0])
}

// lyingAt is what lies at a point: the crossing it lies on, else the road, the footway or the
// steps whose line runs nearest it within its edge, else the square or the car park round it
func (d *network) lyingAt(at geom.Vec) (mapfile.Road, bool) {
	for _, w := range d.walks {
		if w.Highway == site.AsCrossing &&
			dist(at, closest(at, w.Path[0], w.Path[len(w.Path)-1])) < d.wide(w.Highway, w.Tags) {
			return w, true
		}
	}
	best, nearest := mapfile.Road{}, float32(math.MaxFloat32)
	along := func(r mapfile.Road) {
		reach := d.wide(r.Highway, r.Tags) + snapEdge
		for k := 0; k+1 < len(r.Path); k++ {
			if l := dist(at, closest(at, r.Path[k], r.Path[k+1])); l < reach && l < nearest {
				best, nearest = r, l
			}
		}
	}
	for _, r := range d.roads {
		along(r)
	}
	for _, w := range d.walks {
		if !outlined(w.Highway) && w.Highway != site.AsCrossing {
			along(w)
		}
	}
	if nearest < math.MaxFloat32 {
		return best, true
	}
	for _, w := range d.walks {
		if outlined(w.Highway) && holds(w.Path, at) {
			return w, true
		}
	}
	return mapfile.Road{}, false
}

// snappedWalk is where a point marked of a footway, of steps or of an outline lies among what
// is walked: at a footway's end near it, else at the nearest of a footway's line, a square's
// or a car park's outline and the walked edge of a road of the ground, within its reach; else
// at itself
func (d *network) snappedWalk(at geom.Vec) geom.Vec {
	best, nearest := at, float32(snapEnd)
	for _, w := range d.walks {
		if outlined(w.Highway) || w.Highway == site.AsCrossing {
			continue
		}
		for _, e := range [2]geom.Vec{w.Path[0], w.Path[len(w.Path)-1]} {
			if l := dist(at, e); l < nearest {
				best, nearest = e, l
			}
		}
	}
	if nearest < snapEnd {
		return best
	}
	nearest = math.MaxFloat32
	take := func(p geom.Vec) {
		if l := dist(at, p); l < nearest {
			best, nearest = p, l
		}
	}
	for _, w := range d.walks {
		switch {
		case w.Highway == site.AsCrossing:
		case outlined(w.Highway):
			if p := onRing(w.Path, at); dist(at, p) < snapEdge {
				take(p)
			}
		default:
			reach := d.wide(w.Highway, w.Tags) + snapEdge
			for k := 0; k+1 < len(w.Path); k++ {
				if p := closest(at, w.Path[k], w.Path[k+1]); dist(at, p) < reach {
					take(p)
				}
			}
		}
	}
	for _, r := range d.roads {
		a, err := d.table.Across(r.Highway, r.Tags)
		if err != nil || !onGround(r.Tags) {
			continue
		}
		reach := d.wide(r.Highway, r.Tags) + snapEdge
		for k := 0; k+1 < len(r.Path); k++ {
			p := closest(at, r.Path[k], r.Path[k+1])
			if l := dist(at, p); l > 0.01 && l < reach {
				edge := a.Edge(sideOf(r.Path[k], r.Path[k+1], at))
				take(geom.NewVec(p.X+(at.X-p.X)/l*edge, p.Y+(at.Y-p.Y)/l*edge))
			}
		}
	}
	return best
}

// sideOf is the side of the line from a to b a point lies on: over 0 its left as the world
// lies, the side a road's strips of an offset over 0 lie on
func sideOf(a, b, at geom.Vec) float32 {
	return -(b.Y-a.Y)*(at.X-a.X) + (b.X-a.X)*(at.Y-a.Y)
}

// snappedStreet is where a point marked of a pedestrian street lies: as a road's, else on a
// square's outline within its reach
func (d *network) snappedStreet(at geom.Vec) geom.Vec {
	pt, met := d.snapped(at)
	if met {
		return pt
	}
	for _, w := range d.walks {
		if w.Highway == site.AsSquare {
			if p := onRing(w.Path, at); dist(at, p) < snapEdge {
				return p
			}
		}
	}
	return pt
}

// onRing is the place of a ring's edges nearest a point
func onRing(ring []geom.Vec, at geom.Vec) geom.Vec {
	best, nearest := at, float32(math.MaxFloat32)
	for i, a := range ring {
		if p := closest(at, a, ring[(i+1)%len(ring)]); dist(at, p) < nearest {
			best, nearest = p, dist(at, p)
		}
	}
	return best
}

// areaOf is the ground a ring covers
func areaOf(ring []geom.Vec) float32 {
	var twice float32
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		twice += a.X*b.Y - b.X*a.Y
	}
	return float32(math.Abs(float64(twice))) / 2
}

// within says why a line may not lie: it runs off the level; nil where it does not
func (d *network) within(line []geom.Vec) error {
	for _, p := range line {
		if p.X < 0 || p.Y < 0 || p.X > d.size.X || p.Y > d.size.Y {
			return fmt.Errorf("runs off the level")
		}
	}
	return nil
}

// estimateWalk is a footway or a flight of steps laid along a line: its length; or why it may
// not lie there
func (d *network) estimateWalk(line []geom.Vec, highway string) (site.Estimate, error) {
	e := site.Estimate{Line: slices.Clone(line), Highway: highway, Length: lengthOf(line)}
	if err := d.within(line); err != nil {
		return e, err
	}
	if _, ok := d.table.Walk(site.Edit{Highway: highway}.Tags(),
		highway == site.AsSteps); !ok {
		return e, fmt.Errorf("is of no kind the level lays")
	}
	if e.Length < walkLeast {
		return e, fmt.Errorf("is shorter than %d m", walkLeast)
	}
	return e, nil
}

// estimateArea is a square or a car park laid by its outline: how far round it is, the ground
// it covers and the earth levelling it moves; or why it may not lie there
func (d *network) estimateArea(ring []geom.Vec, highway string) (site.Estimate, error) {
	e := site.Estimate{Line: slices.Clone(ring), Highway: highway,
		Length: lengthOf(shown(ring, highway))}
	e.Area = areaOf(ring)
	if err := d.within(ring); err != nil {
		return e, err
	}
	if _, ok := d.table.Sections[sectionOf(highway)]; !ok {
		return e, fmt.Errorf("is of no kind the level lays")
	}
	n := len(ring)
	for i := range n {
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if _, ok := crossAt(ring[i], ring[(i+1)%n], ring[j], ring[(j+1)%n]); ok {
				return e, fmt.Errorf("crosses its own outline")
			}
		}
	}
	if e.Area < areaLeast {
		return e, fmt.Errorf("covers less than %d m²", areaLeast)
	}
	for _, r := range d.roads {
		a, err := d.table.Across(r.Highway, r.Tags)
		if err != nil || !onGround(r.Tags) {
			continue
		}
		for s, total := float32(0), lengthOf(r.Path); s <= total; s += 2 {
			at, on := pointAlong(r.Path, s), pointAlong(r.Path, min(s+1, total))
			edge := onRing(ring, at)
			if holds(ring, at) || dist(at, edge) < a.Edge(sideOf(at, on, edge))-0.25 {
				return e, fmt.Errorf("lies over the %s", r.Highway)
			}
		}
	}
	d.levelled(&e)
	return e, nil
}

// levelled counts the earth a square or a car park's ground moves, laid alone on the ground
func (d *network) levelled(e *site.Estimate) {
	alone := mapfile.Feature{Shape: mapfile.Area, Path: e.Line,
		Tags: site.Edit{Highway: e.Highway}.Tags()}
	n, err := site.NewNetwork([]mapfile.Feature{alone}, d.table)
	if err != nil {
		return
	}
	for _, p := range msite.OnGround(n, d.ground, nil).Plazas {
		for i, tr := range p.Middle {
			ab, ac := tr[1].Sub(tr[0]), tr[2].Sub(tr[0])
			area := float32(math.Abs(float64(ab.X*ac.Y-ab.Y*ac.X))) / 2
			middle := geom.NewVec((tr[0].X+tr[1].X+tr[2].X)/3, (tr[0].Y+tr[1].Y+tr[2].Y)/3)
			up := (p.Highs[i][0]+p.Highs[i][1]+p.Highs[i][2])/3 - d.ground(middle)
			e.Fill += max(up, 0) * area
			e.Cut += max(-up, 0) * area
			e.Lift, e.Drop = max(e.Lift, up), max(e.Drop, -up)
		}
	}
}

// crossingAt is the line of a crossing laid by a point marked on a road of the ground: across
// the road there, a little past its walked edges; false with no road under the point
func (d *network) crossingAt(at geom.Vec) ([]geom.Vec, bool) {
	var line []geom.Vec
	nearest := float32(math.MaxFloat32)
	for _, r := range d.roads {
		a, err := d.table.Across(r.Highway, r.Tags)
		if err != nil || !onGround(r.Tags) {
			continue
		}
		for k := 0; k+1 < len(r.Path); k++ {
			from, to := r.Path[k], r.Path[k+1]
			p := closest(at, from, to)
			l, long := dist(at, p), dist(from, to)
			if l >= a.Half()+snapEdge || l >= nearest || long == 0 {
				continue
			}
			nearest = l
			half := a.Half() + crossPast
			side := geom.NewVec(-(to.Y-from.Y)/long*half, (to.X-from.X)/long*half)
			line = []geom.Vec{p.Sub(side), p.Add(side)}
		}
	}
	return line, line != nil
}

// estimateCrossing is a crossing laid along a line across a road: its length; or why the
// network lays none there
func (d *network) estimateCrossing(line []geom.Vec) (site.Estimate, error) {
	e := site.Estimate{Line: slices.Clone(line), Highway: site.AsCrossing,
		Length: lengthOf(line)}
	if _, ok := d.table.CrossingWidth(nil); !ok {
		return e, fmt.Errorf("is of no kind the level lays")
	}
	before, err := site.NewNetwork(d.features, d.table)
	if err != nil {
		return e, err
	}
	with := site.Edited(d.features, []site.Edit{{Line: line, Highway: site.AsCrossing}})
	after, err := site.NewNetwork(with, d.table)
	switch {
	case err != nil:
		return e, err
	case len(after.Crossings) > len(before.Crossings):
		return e, nil
	case after.Crossed.Merged > before.Crossed.Merged:
		return e, fmt.Errorf("lies too near another")
	case after.Crossed.Idle != before.Crossed.Idle:
		return e, fmt.Errorf("meets nothing to walk on past the road's kerbs")
	}
	for why, n := range after.Crossed.Refused {
		if n > before.Crossed.Refused[why] {
			return e, fmt.Errorf("lies %s", why)
		}
	}
	return e, fmt.Errorf("may not lie there")
}

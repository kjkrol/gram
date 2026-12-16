package entity

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// MaxRests is how many points an entity rests on the ground by at the most.
const MaxRests = 4

// the steepest ground an entity leans with, its rise a unit
const steepest = 1

// Rest is how an entity stands on uneven ground: the Count Points of it that touch the ground,
// in its own frame headed along x, and its part Hung on the Hinge, which comes down on its Tip
// within Reach radians either way. Lean, the rise a unit along x and y of what it rests on, and
// Bend, how far the hung part is raised, are worked out as it is stood (Stand).
type Rest struct {
	Points [MaxRests][3]float32
	Count  uint8
	Hung   bool
	Hinge  [3]float32
	Tip    [3]float32
	Reach  float32
	Lean   geom.Vec
	Bend   float32
}

// Stand stands the entity, its middle at mid and turned by turn radians, on the ground: its
// Lean and its Bend are set and the height its foot stands at returned, no point of it under
// the ground.
func (r *Rest) Stand(mid geom.Vec, turn float32, ground func(geom.Vec) float32) float32 {
	sin, cos := f32.Sincos(turn)
	n := int(r.Count)
	var off [MaxRests]geom.Vec
	var high [MaxRests]float32
	var mean geom.Vec
	var level float32
	for i := range n {
		p := r.Points[i]
		off[i] = geom.NewVec(p[0]*cos-p[1]*sin, p[0]*sin+p[1]*cos)
		high[i] = ground(geom.NewVec(mid.X+off[i].X, mid.Y+off[i].Y)) - p[2]
		mean.X, mean.Y, level = mean.X+off[i].X/float32(n), mean.Y+off[i].Y/float32(n),
			level+high[i]/float32(n)
	}
	if n == 0 {
		level = ground(mid)
	}
	r.Lean = slope(off[:n], high[:n], mean, level)
	foot := level - r.Lean.X*mean.X - r.Lean.Y*mean.Y
	var under float32
	for i := range n {
		under = max(under, high[i]-(foot+r.Lean.X*off[i].X+r.Lean.Y*off[i].Y))
	}
	foot += under
	r.Bend = 0
	if r.Hung {
		r.bend(mid, foot, sin, cos, ground)
	}
	return foot
}

// slope is the rise a unit along x and y of the plane lying nearest the heights high at the
// places off, their means mean and level: level by one point, along their line by two
func slope(off []geom.Vec, high []float32, mean geom.Vec, level float32) geom.Vec {
	var xx, xy, yy, xh, yh float32
	for i, o := range off {
		x, y, h := o.X-mean.X, o.Y-mean.Y, high[i]-level
		xx, xy, yy, xh, yh = xx+x*x, xy+x*y, yy+y*y, xh+x*h, yh+y*h
	}
	var out geom.Vec
	if det := xx*yy - xy*xy; det > 1e-4*(xx+yy)*(xx+yy) {
		out = geom.NewVec((xh*yy-yh*xy)/det, (yh*xx-xh*xy)/det)
	} else if long := xx + yy; long > 0 {
		// in a line: the rise along it alone, the line the way to the point farthest off
		var way geom.Vec
		var far float32
		for _, o := range off {
			x, y := o.X-mean.X, o.Y-mean.Y
			if d := x*x + y*y; d > far {
				way, far = geom.NewVec(x, y), d
			}
		}
		far = f32.Sqrt(far)
		way = geom.NewVec(way.X/far, way.Y/far)
		var tt, th float32
		for i, o := range off {
			t := (o.X-mean.X)*way.X + (o.Y-mean.Y)*way.Y
			tt, th = tt+t*t, th+t*(high[i]-level)
		}
		out = geom.NewVec(way.X*th/tt, way.Y*th/tt)
	}
	if steep := f32.Hypot(out.X, out.Y); steep > steepest {
		out = geom.NewVec(out.X*steepest/steep, out.Y*steepest/steep)
	}
	return out
}

// Up is the way up out of what the entity rests on, a unit.
func (r *Rest) Up() [3]float32 {
	long := f32.Sqrt(r.Lean.X*r.Lean.X + r.Lean.Y*r.Lean.Y + 1)
	return [3]float32{-r.Lean.X / long, -r.Lean.Y / long, 1 / long}
}

// leant is v, of an entity standing level, as the entity leans with up its way up
func leant(v, up [3]float32) [3]float32 {
	k := 1 / (1 + up[2])
	return [3]float32{
		v[0]*(1-up[0]*up[0]*k) - v[1]*up[0]*up[1]*k + v[2]*up[0],
		-v[0]*up[0]*up[1]*k + v[1]*(1-up[1]*up[1]*k) + v[2]*up[1],
		-v[0]*up[0] - v[1]*up[1] + v[2]*up[2],
	}
}

// bend turns the hung part about its hinge till its tip meets the ground, as far as it reaches
func (r *Rest) bend(mid geom.Vec, foot, sin, cos float32, ground func(geom.Vec) float32) {
	dx, dy, dz := r.Tip[0]-r.Hinge[0], r.Tip[1]-r.Hinge[1], r.Tip[2]-r.Hinge[2]
	flat := f32.Hypot(dx, dy)
	long := f32.Hypot(flat, dz)
	if flat == 0 {
		return
	}
	made := f32.Atan2(dz, flat)
	up := r.Up()
	for range 3 {
		s, c := f32.Sincos(made + r.Bend)
		tip := [3]float32{r.Hinge[0] + dx/flat*long*c, r.Hinge[1] + dy/flat*long*c,
			r.Hinge[2] + long*s}
		at := leant([3]float32{tip[0]*cos - tip[1]*sin, tip[0]*sin + tip[1]*cos, tip[2]}, up)
		over := foot + at[2] - ground(geom.NewVec(mid.X+at[0], mid.Y+at[1]))
		rise := min(max((tip[2]-over*up[2]-r.Hinge[2])/long, -1), 1)
		r.Bend = min(max(asin(rise)-made, -r.Reach), r.Reach)
	}
}

func asin(x float32) float32 { return f32.Atan2(x, f32.Sqrt(max(1-x*x, 0))) }

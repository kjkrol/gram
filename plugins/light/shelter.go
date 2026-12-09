package light

import (
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

// Shelter is a roof over part of the world, a knob of the entity standing for it, its floor as
// high as the entity's world.Z: what of the sky's light gets under it, Sky of the sky's and Bounce
// of the distant light's thrown round from where it falls in, its own Lamp's light, burning as
// the sky's goes or ByDay too, hung at LampAt, LampOver above the floor (0: nowhere, its light
// even), and its first Open Openings, by which the distant light gets in.
type Shelter struct {
	Openings    [MaxOpenings]Opening
	Open        int
	Sky, Bounce float32
	Lamp        [3]float32
	ByDay       bool
	LampAt      geom.Vec
	LampOver    float32
}

// MaxOpenings is how many openings a shelter keeps: its windows and its doors.
const MaxOpenings = render.MaxOpenings

// Opens has s open by o as well, where it keeps fewer than MaxOpenings.
func (s *Shelter) Opens(o Opening) {
	if s.Open < MaxOpenings {
		s.Openings[s.Open] = o
		s.Open++
	}
}

// Knob: an effect may turn it (effect.Knob).
func (Shelter) Knob() {}

var _ effect.Knob = Shelter{}

// Opening is where a shelter's wall lets the distant light in, a window or a door: the stretch of
// its line from A to B, from Bottom to Top over the shelter's floor. The way out of the shelter
// lies on the right of the way from A to B ([Opening.Facing]).
type Opening struct {
	A, B        geom.Vec
	Bottom, Top float32
}

// Facing is the opening with out the way out of its shelter: its ends in the order that says so.
func (o Opening) Facing(out geom.Vec) Opening {
	if (o.B.Y-o.A.Y)*out.X-(o.B.X-o.A.X)*out.Y < 0 {
		o.A, o.B = o.B, o.A
	}
	return o
}

// Sheltered is the entity whose Shelter an entity stands under, as whoever keeps who stands where
// writes it: it is drawn in the light that gets in there, pixel by pixel, casting no shadow.
type Sheltered struct{ In uid.UID64 }

// shelters keeps the shelters' places in render.Lights, an entity's for as long as it stands, and
// the rows as last published, raising their version as they change
type shelters struct {
	at      map[uid.UID64]uint16
	free    []uint16
	seen    map[uid.UID64]bool
	rows    []render.Shelter
	version uint64
}

// place is the place of the shelter the entity id stands for, given it the first time it is asked
func (s *shelters) place(id uid.UID64) uint16 {
	if k, ok := s.at[id]; ok {
		return k
	}
	if s.at == nil {
		s.at = map[uid.UID64]uint16{}
	}
	var k uint16
	if n := len(s.free); n > 0 {
		k, s.free = s.free[n-1], s.free[:n-1]
	} else {
		k = uint16(len(s.at))
	}
	s.at[id] = k
	return k
}

// shelter lays into b the shelters standing, each at its place, the places of those gone freed,
// raising the version where any row changed
func (p *Plugin) shelter(b *render.Lights) {
	s := &p.sheltering
	if p.shelters == nil {
		b.Shelters, b.SheltersVersion = b.Shelters[:0], s.version
		return
	}
	if s.seen == nil {
		s.seen = map[uid.UID64]bool{}
	}
	clear(s.seen)
	changed := false
	for p.shelters.All(); p.shelters.Next(); {
		cur := p.shelters.Cursor()
		zs := p.shelterZ.Slice(cur)
		for i, sh := range p.shelterOf.Slice(cur) {
			id := cur.IDs[i]
			s.seen[id] = true
			k := int(s.place(id))
			for len(s.rows) <= k {
				s.rows = append(s.rows, render.Shelter{})
				changed = true
			}
			if s.lay(&s.rows[k], sh, zs[i].Altitude) {
				changed = true
			}
		}
	}
	for id, k := range s.at {
		if !s.seen[id] {
			delete(s.at, id)
			s.free = append(s.free, k)
			s.rows[k] = render.Shelter{Openings: s.rows[k].Openings[:0]}
			changed = true
		}
	}
	if changed {
		s.version++
	}
	if b.SheltersVersion == s.version && len(b.Shelters) == len(s.rows) {
		return
	}
	for len(b.Shelters) < len(s.rows) {
		b.Shelters = append(b.Shelters, render.Shelter{})
	}
	b.Shelters = b.Shelters[:len(s.rows)]
	for k, r := range s.rows {
		openings := append(b.Shelters[k].Openings[:0], r.Openings...)
		b.Shelters[k] = r
		b.Shelters[k].Openings = openings
	}
	b.SheltersVersion = s.version
}

// How a shelter's lamp shines out by an opening, a lamp of the open air in it: how far, in the
// heights of the opening's top over the floor, within what angle of the way out, radians, how
// far that way leans down, and how strong, by the opening's size against a square of that
// height, up to spillMost of the lamp's own.
const (
	spillReach  = 2.4
	spillSpread = 1.15
	spillDown   = 0.45
	spillShare  = 3
	spillMost   = 0.8
)

// spill adds to the lamps what every shelter with a lamp shines out by its openings: a lamp in
// each that lets anything through, shining out and down as the sky's light goes
func (p *Plugin) spill() {
	if p.shelters == nil {
		return
	}
	for p.shelters.All(); p.shelters.Next(); {
		cur := p.shelters.Cursor()
		zs := p.shelterZ.Slice(cur)
		for i := range p.shelterOf.Slice(cur) {
			sh := &p.shelterOf.Slice(cur)[i]
			if sh.Lamp == ([3]float32{}) {
				continue
			}
			for _, o := range sh.Openings[:min(sh.Open, MaxOpenings)] {
				if lamp, ok := sh.spilt(o, zs[i].Altitude); ok {
					p.lamps = append(p.lamps, lamp)
				}
			}
		}
	}
}

// spilt is the lamp the shelter s, its floor at floor, shines out with by its opening o; false
// for one letting nothing through
func (s *Shelter) spilt(o Opening, floor float32) (Lamp, bool) {
	run := o.B.Sub(o.A)
	wide, tall := f32.Hypot(run.X, run.Y), o.Top-o.Bottom
	if wide <= 0 || tall <= 0 {
		return Lamp{}, false
	}
	out := geom.NewVec(run.Y/wide, -run.X/wide)
	high := max(o.Top, tall)
	share := min(spillShare*wide*tall/(high*high), spillMost)
	n := f32.Hypot(1, spillDown)
	return Lamp{
		X:      (o.A.X + o.B.X) / 2,
		Y:      (o.A.Y + o.B.Y) / 2,
		Z:      floor + (o.Bottom+o.Top)/2,
		Reach:  spillReach * high,
		Color:  render.Light{s.Lamp[0] * share, s.Lamp[1] * share, s.Lamp[2] * share},
		Way:    [3]float32{out.X / n, out.Y / n, -spillDown / n},
		Spread: f32.Cos(spillSpread),
		AtDusk: true,
	}, true
}

// lay has row stand for sh, its floor at floor, reporting whether it changed
func (s *shelters) lay(row *render.Shelter, sh Shelter, floor float32) bool {
	n := min(sh.Open, MaxOpenings)
	same := row.Floor == floor && row.Sky == sh.Sky && row.Bounce == sh.Bounce &&
		row.Lamp == render.Light(sh.Lamp) && row.ByDay == sh.ByDay && len(row.Openings) == n &&
		row.LampAt == [2]float32{sh.LampAt.X, sh.LampAt.Y} && row.LampOver == sh.LampOver
	row.Floor, row.Sky, row.Bounce = floor, sh.Sky, sh.Bounce
	row.LampAt, row.LampOver = [2]float32{sh.LampAt.X, sh.LampAt.Y}, sh.LampOver
	row.Lamp, row.ByDay = render.Light(sh.Lamp), sh.ByDay
	if len(row.Openings) != n {
		row.Openings = append(row.Openings[:0], make([]render.Opening, n)...)
	}
	for k, o := range sh.Openings[:n] {
		ro := render.Opening{A: [2]float32{o.A.X, o.A.Y}, B: [2]float32{o.B.X, o.B.Y},
			Bottom: o.Bottom, Top: o.Top}
		same = same && row.Openings[k] == ro
		row.Openings[k] = ro
	}
	return !same
}

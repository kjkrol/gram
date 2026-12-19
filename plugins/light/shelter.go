package light

import (
	"cmp"
	"log"
	"slices"
	"unsafe"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/effect"
	"github.com/kjkrol/goke/v3"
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
// the rows as last published, raising their version as they change; taken anew as shelters come
// and go (their query's blocks), as one is told changed in place (Write.Reshelter), and for
// those under an effect each time; and the lamps they spill by their openings, as they stood then
type shelters struct {
	at      map[uid.UID64]uint16
	free    []uint16
	seen    map[uid.UID64]bool
	rows    []render.Shelter
	version uint64

	blocks      []block
	told, taken uint64
	// the lamps spilt, by the buckets of the plane they stand in, spillBucket a side: each
	// bucket's from its start to the next's, and the farthest any reaches
	spilt   []Lamp
	buckets map[[2]int32][2]int32
	reach   float32
	// the buckets handed a frame, and the frame they were last handed
	handed map[[2]int32]uint64
	frame  uint64
	// how many times every shelter was walked; whether more stood than a frame holds
	walks uint64
	full  bool
}

// how wide a bucket of the lamps spilt is, world units
const spillBucket = 128

func bucketOf(x, y float32) [2]int32 {
	return [2]int32{int32(f32.Floor(x / spillBucket)), int32(f32.Floor(y / spillBucket))}
}

// a block of entities as a walk found it: where its ids lay and how many, its archetype and its
// table's version
type block struct {
	ids  *uid.UID64
	n    int
	arch uint32
	ver  uint32
}

func blockOf(q *goke.Query) block {
	cur, snap := q.Cursor(), q.ChunkSnapshot()
	return block{ids: unsafe.SliceData(cur.IDs), n: len(cur.IDs), arch: uint32(snap.ArchID),
		ver: snap.TableVer}
}

// place is the place of the shelter the entity id stands for, given it the first time it is
// asked; false past the render.MaxShelters places a frame holds, those under it lit as in the
// open
func (s *shelters) place(id uid.UID64) (uint16, bool) {
	if k, ok := s.at[id]; ok {
		return k, true
	}
	if s.at == nil {
		s.at = map[uid.UID64]uint16{}
	}
	var k uint16
	switch n := len(s.free); {
	case n > 0:
		k, s.free = s.free[n-1], s.free[:n-1]
	case len(s.at) < render.MaxShelters:
		k = uint16(len(s.at))
	default:
		if !s.full {
			s.full = true
			log.Printf("light: more than %d shelters stand: those past them are lit as the open",
				render.MaxShelters)
		}
		return 0, false
	}
	s.at[id] = k
	return k, true
}

// held is the shelter of id as a thing under it carries it: its place and one more, 0 for none
func (s *shelters) held(id uid.UID64) uint16 {
	if k, ok := s.place(id); ok {
		return k + 1
	}
	return 0
}

// shelter lays into b the shelters standing as last taken (restock), each at its place
func (p *Plugin) shelter(b *render.Lights) {
	s := &p.sheltering
	if p.shelters == nil {
		b.Shelters, b.SheltersVersion = b.Shelters[:0], s.version
		return
	}
	p.restock()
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

// spill hands b the lamps the shelters spill by their openings, as last taken (restock), those
// within reach of what a camera sees
func (p *Plugin) spill(b *render.Lights) {
	s := &p.sheltering
	if p.shelters == nil || len(s.spilt) == 0 {
		return
	}
	if s.handed == nil {
		s.handed = map[[2]int32]uint64{}
	}
	s.frame++
	views := p.w.Read(0).Views()
	if len(views) == 0 {
		// a world of no views is drawn by cameras lit by every lamp
		b.Lamps = append(b.Lamps, s.spilt...)
		return
	}
	for _, v := range views {
		lo := bucketOf(v.Bounds.TopLeft.X-s.reach, v.Bounds.TopLeft.Y-s.reach)
		hi := bucketOf(v.Bounds.BottomRight.X+s.reach, v.Bounds.BottomRight.Y+s.reach)
		if !v.Culled || int64(hi[0]-lo[0]+1)*int64(hi[1]-lo[1]+1) > int64(len(s.buckets)) {
			// sees more buckets than there are: all of them, once
			for at, r := range s.buckets {
				if s.handed[at] != s.frame {
					s.handed[at] = s.frame
					b.Lamps = append(b.Lamps, s.spilt[r[0]:r[1]]...)
				}
			}
			continue
		}
		for y := lo[1]; y <= hi[1]; y++ {
			for x := lo[0]; x <= hi[0]; x++ {
				at := [2]int32{x, y}
				if r, ok := s.buckets[at]; ok && s.handed[at] != s.frame {
					s.handed[at] = s.frame
					b.Lamps = append(b.Lamps, s.spilt[r[0]:r[1]]...)
				}
			}
		}
	}
}

// restock takes the shelters anew where they may have changed: every one as one came, went or
// was told changed in place, else those under an effect; the places of those gone freed, the
// version raised where any row changed, and the lamps spilt by them laid anew then
func (p *Plugin) restock() {
	s := &p.sheltering
	all := s.told != s.taken
	n := 0
	for p.shelters.All(); p.shelters.Next(); {
		all = all || n >= len(s.blocks) || s.blocks[n] != blockOf(p.shelters)
		n++
	}
	all = all || n != len(s.blocks)
	changed := false
	for p.altered.All(); p.altered.Next() && !all; {
		cur := p.altered.Cursor()
		zs := p.alteredZ.Slice(cur)
		for i, sh := range p.alteredOf.Slice(cur) {
			k, ok := s.place(cur.IDs[i])
			if all = ok && int(k) >= len(s.rows); ok && !all {
				changed = s.lay(&s.rows[k], sh, zs[i].Altitude) || changed
			}
		}
	}
	if all {
		changed = p.rows()
	}
	if changed {
		s.version++
		p.spillAll()
	}
}

// restocked takes the shelters anew where they may have changed (restock), before the frame is
// published
func (p *Plugin) restocked() {
	if p.shelters != nil {
		p.restock()
	}
}

// rows lays every shelter's row at its place, freeing those of the shelters gone, reporting
// whether any changed
func (p *Plugin) rows() bool {
	s := &p.sheltering
	s.walks++
	s.taken = s.told
	if s.seen == nil {
		s.seen = map[uid.UID64]bool{}
	}
	clear(s.seen)
	s.blocks = s.blocks[:0]
	changed := false
	for p.shelters.All(); p.shelters.Next(); {
		cur := p.shelters.Cursor()
		s.blocks = append(s.blocks, blockOf(p.shelters))
		zs := p.shelterZ.Slice(cur)
		for i, sh := range p.shelterOf.Slice(cur) {
			id := cur.IDs[i]
			s.seen[id] = true
			at, ok := s.place(id)
			if !ok {
				continue
			}
			k := int(at)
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
	return changed
}

// spillAll lays anew what every shelter with a lamp shines out by its openings: a lamp in each
// that lets anything through, shining out and down as the sky's light goes
func (p *Plugin) spillAll() {
	s := &p.sheltering
	s.spilt, s.reach = s.spilt[:0], 0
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
					s.spilt = append(s.spilt, lamp)
					s.reach = max(s.reach, lamp.Reach)
				}
			}
		}
	}
	slices.SortStableFunc(s.spilt, func(a, b Lamp) int {
		ka, kb := bucketOf(a.X, a.Y), bucketOf(b.X, b.Y)
		if ka[1] != kb[1] {
			return cmp.Compare(ka[1], kb[1])
		}
		return cmp.Compare(ka[0], kb[0])
	})
	if s.buckets == nil {
		s.buckets = map[[2]int32][2]int32{}
	}
	clear(s.buckets)
	for i := 0; i < len(s.spilt); {
		at, j := bucketOf(s.spilt[i].X, s.spilt[i].Y), i+1
		for j < len(s.spilt) && bucketOf(s.spilt[j].X, s.spilt[j].Y) == at {
			j++
		}
		s.buckets[at] = [2]int32{int32(i), int32(j)}
		i = j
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

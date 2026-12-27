package site

import (
	"math"

	"github.com/kjkrol/gram/internal/f32"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// A crossing on a bed, metres: how far over its carriageway what stands past a kerb is lowered
// to along it, how far along the bed either side of it that comes down from its own height,
// how wide a stripe of it is, from one stripe's edge to the next's at the least, and how far in
// from a kerb the outer stripes lie.
const (
	zebraKerb   = 0.02
	zebraRamp   = 1.0
	stripeWide  = 0.5
	stripeEvery = 1.0
	stripeInset = 0.15
)

// Zebra is a pedestrian crossing on a bed: the network's crossing it is, and the first and the
// last of the bed's sections it lies between.
type Zebra struct {
	Crossing int
	From, To int
}

// zebraMarks are where along a stretch's bed its crossings begin and end, and where what stands
// past its kerbs starts down to them and is up again
func zebraMarks(n *roads.Network, si int) []float64 {
	var out []float64
	for ci := range n.Crossings {
		if c := &n.Crossings[ci]; c.Stretch == si {
			from, to := float64(c.From), float64(c.To)
			out = append(out, from-zebraRamp, from, to, to+zebraRamp)
		}
	}
	return out
}

// zebras notes a stretch's crossings on its bed, the sections standing along it as along
// tells: between a crossing's lines everything raised stands zebraKerb over the carriageway,
// the kerb no step to walk down
func (b *Bed) zebras(n *roads.Network, si int, along []float64) {
	at := func(s float64) int {
		best := 0
		for i, a := range along {
			if math.Abs(a-s) < math.Abs(along[best]-s) {
				best = i
			}
		}
		return best
	}
	for ci := range n.Crossings {
		c := &n.Crossings[ci]
		if c.Stretch != si {
			continue
		}
		z := Zebra{Crossing: ci, From: at(float64(c.From)), To: at(float64(c.To))}
		if z.To <= z.From {
			continue
		}
		for i := z.From; i <= z.To; i++ {
			// the bed's ends stand as what they are joined to
			if i == 0 || i == len(b.Sections)-1 {
				continue
			}
			sec := &b.Sections[i]
			if sec.Lifts == nil {
				sec.Lifts = make([]float32, len(b.Bands))
				for j := range b.Bands {
					sec.Lifts[j] = b.Bands[j].Lift
				}
			}
			for j := range sec.Lifts {
				sec.Lifts[j] = min(sec.Lifts[j], zebraKerb)
			}
		}
		b.Zebras = append(b.Zebras, z)
	}
}

// Zebra reports the crossing a piece of the bed between two sections one after the other
// lies on, the later the section given; false where on none.
func (b *Bed) Zebra(i int) (Zebra, bool) {
	for _, z := range b.Zebras {
		if i > z.From && i <= z.To {
			return z, true
		}
	}
	return Zebra{}, false
}

// Walked reports whether a band is walked across on the piece of the bed before a section: on
// a crossing, what stands between the carriageway and its side's pavement, or the side whole
// where it has none, and what stands amid the carriageway.
func (b *Bed) Walked(i, j int) bool {
	if _, ok := b.Zebra(i); !ok || within(b.Bands[j].Kind) || b.Bands[j].Kind == Pavement {
		return false
	}
	c0, c1 := -1, -1
	for k, band := range b.Bands {
		if within(band.Kind) {
			if c0 < 0 {
				c0 = k
			}
			c1 = k
		}
	}
	switch {
	case c0 < 0:
		return false
	case j > c0 && j < c1:
		return true
	}
	// how many bands out from the kerb it stands, and its side's pavement
	out, step, end := c0-1-j, -1, -1
	if j > c1 {
		out, step, end = j-c1-1, 1, len(b.Bands)
	}
	for k, n := j-out*step, 0; k != end; k, n = k+step, n+1 {
		if b.Bands[k].Kind == Pavement {
			return out < n
		}
	}
	return true
}

// Carriageway is the bed's first lane and its last, counted across; -1 where it has none.
func (b *Bed) Carriageway() (first, last int) {
	first, last = -1, -1
	for j, band := range b.Bands {
		if band.Kind == Lane {
			if first < 0 {
				first = j
			}
			last = j
		}
	}
	return first, last
}

// Stripes are a zebra's stripes: how far across the carriageway from its first lane's edge
// each begins and ends where the zebra begins, spread from kerb to kerb.
func (b *Bed) Stripes(z Zebra) [][2]float32 {
	c0, c1 := b.Carriageway()
	if c0 < 0 {
		return nil
	}
	at := b.Sections[z.From].At
	d := at[c1+1].Sub(at[c0])
	w := f32.Hypot(d.X, d.Y)
	if w < stripeWide {
		return nil
	}
	room := w - 2*stripeInset - stripeWide
	if room < 0 {
		lo := (w - stripeWide) / 2
		return [][2]float32{{lo, lo + stripeWide}}
	}
	count := int(room/stripeEvery) + 1
	every := float32(0)
	if count > 1 {
		every = room / float32(count-1)
	}
	out := make([][2]float32, count)
	for k := range out {
		lo := stripeInset + float32(k)*every
		out[k] = [2]float32{lo, lo + stripeWide}
	}
	return out
}

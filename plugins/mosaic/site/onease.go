package site

import (
	"math"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// How wide a band is at the least to be seen, and how far along a footway a height it is
// seated at fades, metres.
const (
	easeWide  = 0.05
	easeAlong = 8.0
)

// outer is the outermost band of a bed's section on a side wide enough to be seen, and its
// outer edge; false where the section has none
func (b *Bed) outer(i, e int) (band, edge int, ok bool) {
	s := &b.Sections[i]
	last := len(b.Bands)
	if last == 0 || len(s.At) <= last {
		return 0, 0, false
	}
	for q := range last {
		band, edge = q, q
		inner := q + 1
		if e == 1 {
			band, edge, inner = last-1-q, last-q, last-1-q
		}
		if xyOf(s.At[edge]).sub(xyOf(s.At[inner])).len() >= easeWide {
			return band, edge, true
		}
	}
	return 0, 0, false
}

// eased tilts the outer edge of every bed's verge to the height of another road's ground
// lying just past it where no rule of the network joins the two: halfway to another verge's,
// all the way to a paved ground's. A verge is the strip that takes up what two roads laid
// each by its own line stand apart by.
func (o *On) eased(n *roads.Network) {
	// a footway seated on one seated after it is seated again
	for range 2 {
		o.seatedOn(o.groundsOf(n))
	}
	gs := o.groundsOf(n)
	type ease struct {
		bed, section, edge int
		by                 float32
	}
	var eases []ease
	for bi := range o.Beds {
		b := &o.Beds[bi]
		last := len(b.Bands)
		for i := range b.Sections {
			s := &b.Sections[i]
			for e := range 2 {
				band, j, ok := b.outer(i, e)
				if !ok || b.Bands[band].Kind != Verge && b.Bands[band].Kind != Green {
					continue
				}
				p := xyOf(s.At[j]).add(xyOf(s.Out[e]).mul(meetOut))
				z := float64(s.Height+s.Tilt(j)) + float64(lifted(b, i, band))
				to, firm := 0.0, -1
				for _, gi := range gs.by[meetAt(p)] {
					g := &gs.of[gi]
					if g.owner == bi || gs.joined(bi, g.owner) || !g.holds(p) {
						continue
					}
					h := g.height(p)
					if hold := holdOf(g.kind); math.Abs(h-z) <= meetLevels && hold > firm {
						to, firm = h, hold
					}
				}
				switch {
				case firm < 1:
					continue
				case firm == 1:
					to = (to + z) / 2
				}
				// the edges of the bands too narrow to be seen past it go with it
				for q := min(j, e*last); q <= max(j, e*last); q++ {
					eases = append(eases, ease{bi, i, q, float32(to - z)})
				}
			}
		}
	}
	for _, e := range eases {
		s := &o.Beds[e.bed].Sections[e.section]
		if len(s.Tilts) < len(s.At) {
			tilts := make([]float32, len(s.At))
			copy(tilts, s.Tilts)
			s.Tilts = tilts
		}
		s.Tilts[e.edge] += e.by
	}
}

// How near what it lies on a footway stands to be left as it is, metres.
const seatedWithin = 0.05

// seatedOn stands a footway as high as what it lies on where no rule of the network says:
// where it crosses a square or a car park, and where its way lies on another road's ground it
// is cut to the edge of, a carriageway or a way laid before it. Past such a place it comes
// back to its own height within easeAlong; an end that meets something stays as high as it.
func (o *On) seatedOn(gs *grounds) {
	for bi := range o.Beds {
		b := &o.Beds[bi]
		w := walkOf(b.Bands)
		last := len(b.Sections) - 1
		if b.Footway < 0 || w < 0 || last < 1 {
			continue
		}
		own := ground{kind: b.Bands[w].Kind, owner: bi, rank: 1}
		mids, by := make([]xy, last+1), make([]float64, last+1)
		seated, any := make([]bool, last+1), false
		for i := range b.Sections {
			s := &b.Sections[i]
			if len(s.At) <= w+1 {
				continue
			}
			mids[i] = xyOf(s.At[w]).add(xyOf(s.At[w+1])).mul(0.5)
			if i == 0 && !b.Capped[0] || i == last && !b.Capped[1] {
				continue
			}
			z := float64(s.Height) + float64(s.Tilt(w)+s.Tilt(w+1))/2 + float64(lifted(b, i, w))
			firm := 0
			for _, gi := range gs.by[meetAt(mids[i])] {
				g := &gs.of[gi]
				hold := holdOf(g.kind)
				square := (g.kind == Square || g.kind == CarPark) && !b.Flight()
				if g.owner == bi || hold <= firm || !square && !cedes(&own, g) ||
					!g.holds(mids[i]) {
					continue
				}
				if h := g.height(mids[i]); math.Abs(h-z) <= meetLevels {
					by[i], seated[i], firm = h-z, true, hold
					any = any || math.Abs(h-z) > seatedWithin
				}
			}
		}
		if !any {
			continue
		}
		// along the footway, how far each section lies from its start
		along := make([]float64, last+1)
		for i := 1; i <= last; i++ {
			along[i] = along[i-1] + mids[i].sub(mids[i-1]).len()
		}
		for i := range b.Sections {
			if seated[i] || i == 0 && !b.Capped[0] || i == last && !b.Capped[1] {
				continue
			}
			share := 0.0
			for k := range b.Sections {
				if !seated[k] {
					continue
				}
				if near := 1 - math.Abs(along[i]-along[k])/easeAlong; near > share {
					share, by[i] = near, by[k]*near
				}
			}
		}
		for i := range b.Sections {
			b.Sections[i].Height += float32(by[i])
		}
	}
}

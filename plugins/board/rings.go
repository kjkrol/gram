package board

import (
	"image/color"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/lod"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// hungRings draws, while the grid is shown, the outline of every room and porch hung on a
// lattice in the grid's line at the height of its ground floor: the cells the lattice's own
// lines do not tell; in the sectors the cameras see them shown in (the feature "Rooms"), each
// sector's taken as it is first seen and kept till the rooms hung or the board change
type hungRings struct {
	p     *Plugin
	shown *world.Feature
	drawn render.Buffered[ringLines]

	roomed grid.Roomed
	// the rings of each sector taken, its rooms' whose middles lie in it, as the rooms hung and
	// the board stood when they were taken
	sectors      map[int]*ringLines
	hangs, board uint64
	// the sectors seen as a frame is published, in the order seen, and their boxes
	seen   []int
	boxes  []geom.AABB
	take   func(cell.ID) // ringsOf, bound once
	taking *ringLines
	sector int
}

// what a frame's rings were published of: the sectors seen, and the rooms hung and the board
type ringsAt struct {
	sectors      []int
	hangs, board uint64
}

// ringLines are what hungRings draws: every ring, its points ringLines.points[from:from+n]
// round it in the world, in what line and how wide; and what they were published of
type ringLines struct {
	all    []ringLine
	points [][3]float32
	line   color.RGBA
	width  float32
	of     ringsAt
}

type ringLine struct {
	mid     [3]float32
	from, n int32
}

var _ render.Source = (*hungRings)(nil)

// how far over its floor a ring lies among what lies there: with the grid, under a cell held
const ringLift = 0.1

// the form the rooms' outlines are drawn in, as far as a room is seen as more than a speck
const ringsForm = 1

func (p *Plugin) newHungRings() *hungRings {
	h := &hungRings{p: p, sectors: map[int]*ringLines{}}
	// a house's rooms are its insides: the tactical view, at the standard scale, sees none
	h.shown = p.worldPlugin.Feature(lod.Feature{
		Name:  "Rooms",
		Shows: lod.Shown(lod.UpTo(lod.L1, ringsForm)),
	})
	h.take = h.ringsOf
	return h
}

// Publish takes the rings of the rooms and porches hung in the sectors the cameras see them
// shown in, for the frame drawn next: anew only where those sectors, the rooms hung or the board
// changed.
func (h *hungRings) Publish() {
	b := h.drawn.Back()
	r, ok := grid.RoomedOf(h.p.board.Grid)
	st := h.p.Res.Render
	if !ok || r.Hangs() == 0 || st == nil || !st.ShowGridLines || st.GridWidth <= 0 ||
		st.GridLine.A == 0 {
		b.all, b.points, b.of = b.all[:0], b.points[:0], ringsAt{sectors: b.of.sectors[:0]}
		return
	}
	h.roomed = r
	if hangs, board := r.Hangs(), h.p.board.read.Version(); hangs != h.hangs ||
		board != h.board {
		h.hangs, h.board = hangs, board
		clear(h.sectors)
	}
	h.seen, h.boxes = h.seen[:0], h.boxes[:0]
	if h.p.worldPlugin.Read(0).SectorsLen() == 0 {
		// a world of no sectors shows them all, its one sector the whole of it
		h.seen, h.boxes = append(h.seen, everySector), append(h.boxes, geom.AABB{})
	}
	for _, v := range h.p.worldPlugin.Read(0).Views() {
		h.shown.Seen(v, func(s world.Showing) {
			if !slices.Contains(h.seen, s.Sector) {
				h.seen, h.boxes = append(h.seen, s.Sector), append(h.boxes, s.Box)
			}
		})
	}
	b.line, b.width = st.GridLine, st.GridWidth
	if slices.Equal(b.of.sectors, h.seen) && b.of.hangs == h.hangs && b.of.board == h.board &&
		len(b.of.sectors) > 0 {
		return
	}
	b.of = ringsAt{sectors: append(b.of.sectors[:0], h.seen...), hangs: h.hangs,
		board: h.board}
	b.all, b.points = b.all[:0], b.points[:0]
	for i, k := range h.seen {
		s := h.sectorRings(k, h.boxes[i])
		from := int32(len(b.points))
		b.points = append(b.points, s.points...)
		for _, l := range s.all {
			l.from += from
			b.all = append(b.all, l)
		}
	}
}

// sectorRings are the rings of the rooms hung whose middles lie in the sector k over box, taken
// where they are not kept
func (h *hungRings) sectorRings(k int, box geom.AABB) *ringLines {
	if s, ok := h.sectors[k]; ok {
		return s
	}
	s := &ringLines{}
	h.sectors[k] = s
	h.taking, h.sector = s, k
	if k == everySector {
		h.roomed.EachCell(h.take)
		return s
	}
	h.roomed.CellsUnder(box, h.take)
	return s
}

// the sector of the rooms of a world of no sectors: all of them
const everySector = -1

// Swap has what was published last drawn.
func (h *hungRings) Swap() { h.drawn.Swap() }

func (h *hungRings) Compose(f *render.Frame, cam camera.Camera) {
	d := h.drawn.Front()
	for _, l := range d.all {
		at := f.Lifted(l.mid[0], l.mid[1], l.mid[2], ringLift)
		pts := d.points[l.from : l.from+l.n]
		var x0, y0, xp, yp float32
		for i, p := range pts {
			x, y := cam.Project(p[0], p[1], p[2])
			if i == 0 {
				x0, y0 = x, y
			} else {
				f.Line(at, xp, yp, x, y, d.width, d.line)
			}
			xp, yp = x, y
		}
		if len(pts) > 1 {
			f.Line(at, xp, yp, x0, y0, d.width, d.line)
		}
	}
}

// ringsOf takes into the sector taken the ring of the room or porch hung at c, its middle in
// that sector, at its ground floor's height
func (h *hungRings) ringsOf(c cell.ID) {
	if !h.roomed.Hung(c) {
		return
	}
	at := h.roomed.CellCenter(c)
	if h.sector != everySector && h.p.worldPlugin.Read(0).SectorOf(at.X, at.Y) != h.sector {
		return
	}
	b, level := h.p.board.read.Built(c), cell.OnGround
	for k := range uint8(cell.Storeys) {
		if f := b.Storey(k); f.Allows != 0 {
			level = f.Level()
			break
		}
	}
	h.roomed.Rings(c, func(ring []geom.Vec) {
		var mid geom.Vec
		for _, q := range ring {
			mid = mid.Add(q)
		}
		n := float32(len(ring))
		mid = geom.NewVec(mid.X/n, mid.Y/n)
		d := h.taking
		d.all = append(d.all, ringLine{
			mid:  [3]float32{mid.X, mid.Y, h.p.holdAt(c, mid, level)},
			from: int32(len(d.points)),
			n:    int32(len(ring)),
		})
		for _, q := range ring {
			d.points = append(d.points, [3]float32{q.X, q.Y, h.p.holdAt(c, q, level)})
		}
	})
}

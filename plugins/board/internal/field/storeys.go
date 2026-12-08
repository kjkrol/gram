package field

import (
	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/terrain"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/world"
)

// Walled is the field collision stands on over a map's own cells: none of their cells solid,
// its storeys' railings and tubes' walls alone.
func (f *Field) Walled() collision.Field { return walled{f} }

type walled struct{ f *Field }

func (walled) Solid(world.Layers, collision.Band, geom.AABB, func(collide.FieldBox) bool) {}

func (w walled) Walls(layers world.Layers, band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	w.f.Walls(layers, band, box, visit)
}

func (walled) Overhang(world.Layers, geom.AABB) float32 { return 0 }

// storeyWalls visits the walls along the ways of a map's storeys box may meet, half a railing
// out past each side: a tube's for a body in its room, a deck's where its cell's railing keeps
// layers in its band. A stretch of wall lying on another way or a hub about as high, a
// junction's, is left out.
func (f *Field) storeyWalls(layers world.Layers, band collision.Band, box geom.AABB,
	visit func(collide.FieldWall) bool) {
	if f.nearing == nil {
		f.nearing, f.meets = f.nearBy, f.meetsAt
	}
	half := terrain.RailHalf(f.grid.CellSpan())
	grown := geom.NewAABB(geom.NewVec(box.TopLeft.X-2*half, box.TopLeft.Y-2*half),
		geom.NewVec(box.BottomRight.X+2*half, box.BottomRight.Y+2*half))
	f.near = f.near[:0]
	f.mapped.StoreysIn(grown, f.nearing)
	for _, n := range f.near {
		b := f.cells.BuiltOf(n.cell)
		if b == nil {
			continue
		}
		fl, rail := *b.Storey(n.k - 1), b.Rail
		walled := fl.Room()
		kept := rail.Keeps != 0 && world.Layers(rail.Keeps).Meets(layers)
		if fl.Allows == 0 || !walled && !kept {
			continue
		}
		for _, s := range f.mapped.Storeys(n.cell) {
			if s.Level != n.k {
				continue
			}
			head, headed := f32.Inf(1), false
			for _, nd := range s.Nodes {
				if nd.Kind == mapfile.NodeCrossing && nd.Level == 0 {
					head, headed = nd.Height, true
				}
			}
			for _, w := range s.Ways {
				for i := 1; i < len(w.Stations); i++ {
					a, z := w.Stations[i-1], w.Stations[i]
					if !walled && headed {
						// a deck rises out of its head's ground, railed once it stands clear
						var ok bool
						if a, z, ok = clearOf(a, z, head); !ok {
							continue
						}
					}
					lo, hi := min(a.Height, z.Height), max(a.Height, z.Height)
					var reach collision.Band
					switch {
					case walled:
						reach = collision.Band{Bottom: lo, Top: hi + fl.Clear}
					case rail.Height > 0:
						reach = collision.Band{Bottom: lo, Top: hi + rail.Height}
					default:
						reach = collision.Band{Bottom: lo, Top: f32.Inf(1)}
					}
					if !reach.Meets(band) {
						continue
					}
					if !f.sides(a.At, z.At, (a.Height+z.Height)/2, w.Half+half, half, grown,
						n.cell, visit) {
						return
					}
				}
			}
		}
	}
}

// sides visits the walls either side of the stretch from a to b, off away from it, half thick,
// those within box and on no way or hub about as high as it is
func (f *Field) sides(a, b geom.Vec, high, off, half float32, box geom.AABB, c cell.ID,
	visit func(collide.FieldWall) bool) bool {
	l := f32.Hypot(b.X-a.X, b.Y-a.Y)
	if l == 0 {
		return true
	}
	nx, ny := (a.Y-b.Y)/l*off, (b.X-a.X)/l*off
	for _, side := range [2]float32{-1, 1} {
		w := collide.FieldWall{
			A:    geom.NewVec(a.X+side*nx, a.Y+side*ny),
			B:    geom.NewVec(b.X+side*nx, b.Y+side*ny),
			Half: half,
			Cell: uint64(c),
			Open: collide.EndA | collide.EndB,
		}
		if max(w.A.X, w.B.X) < box.TopLeft.X || min(w.A.X, w.B.X) > box.BottomRight.X ||
			max(w.A.Y, w.B.Y) < box.TopLeft.Y || min(w.A.Y, w.B.Y) > box.BottomRight.Y {
			continue
		}
		mid := geom.NewVec((w.A.X+w.B.X)/2, (w.A.Y+w.B.Y)/2)
		f.high, f.met = high, false
		if f.mapped.StoreysOn(mid, f.meets); f.met {
			continue
		}
		if !visit(w) {
			return false
		}
	}
	return true
}

func (f *Field) nearBy(c cell.ID, level uint8) bool {
	f.near = append(f.near, storey{cell: c, k: level})
	return true
}

// a junction's walls lie on its other ways: a way within this of their height
func (f *Field) meetsAt(_ cell.ID, _ uint8, height, _ float32) bool {
	f.met = f32.Abs(height-f.high) < junctionRise
	return !f.met
}

// junctionRise is how far over or under a wall's own way another way may lie and still be
// one of the junction it meets, metres
const junctionRise = 2

// clearOf is the part of the stretch from a to z standing headClear or more over or under
// head, its ends' heights straight between them; false where none does
func clearOf(a, z mapfile.Station, head float32) (mapfile.Station, mapfile.Station, bool) {
	clearA, clearZ := f32.Abs(a.Height-head) >= headClear, f32.Abs(z.Height-head) >= headClear
	switch {
	case clearA && clearZ:
		return a, z, true
	case !clearA && !clearZ || a.Height == z.Height:
		return a, z, false
	}
	at := head + headClear
	if a.Height+z.Height < 2*head {
		at = head - headClear
	}
	t := (at - a.Height) / (z.Height - a.Height)
	mid := mapfile.Station{
		At:     geom.NewVec(a.At.X+(z.At.X-a.At.X)*t, a.At.Y+(z.At.Y-a.At.Y)*t),
		Height: at,
	}
	if clearA {
		return a, mid, true
	}
	return mid, z, true
}

// headClear is how far over its head's ground a deck stands before it is railed, metres: its
// head is walked across as ground
const headClear = 1

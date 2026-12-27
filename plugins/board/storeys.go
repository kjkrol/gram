package board

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// StoreyPiece is a storey a map's grid keeps as the piece standing for it on its cell: the
// floor's storey, the map's level less one, the complex it is of and whether more of its ways
// run under the ground than over it.
type StoreyPiece struct {
	Cell    cell.ID
	Storey  uint8
	Complex uint32
	Under   bool
	// Links are its crossings' neighbours; Top its middle's height and Height that over its
	// cell's level, at least a centimetre up for a deck and down for a tube; Width twice its
	// widest way's half.
	Links  cell.Links
	Top    float32
	Height float32
	Width  float32
	// Box bounds its ways and hubs; Dir is the way its first way runs.
	Box geom.AABB
	Dir geom.Vec
}

// StoreyPieces are the pieces of the storeys a map's grid keeps, cell by cell, but those
// crossing into no neighbour, which nobody walks onto; none on a lattice.
func StoreyPieces(g grid.Grid) []StoreyPiece {
	m, ok := grid.MappedOf(g)
	if !ok {
		return nil
	}
	var out []StoreyPiece
	m.EachCell(func(c cell.ID) {
		for _, s := range m.Storeys(c) {
			p := StoreyPiece{Cell: c, Storey: s.Level - 1, Complex: s.Complex}
			var over, under float32
			lo := geom.NewVec(f32.Inf(1), f32.Inf(1))
			hi := geom.NewVec(f32.Inf(-1), f32.Inf(-1))
			grow := func(q geom.Vec, r float32) {
				lo = geom.NewVec(min(lo.X, q.X-r), min(lo.Y, q.Y-r))
				hi = geom.NewVec(max(hi.X, q.X+r), max(hi.Y, q.Y+r))
			}
			for _, w := range s.Ways {
				p.Width = max(p.Width, 2*w.Half)
				l := float32(0)
				for i, st := range w.Stations {
					grow(st.At, w.Half)
					if i > 0 {
						a := w.Stations[i-1].At
						l += f32.Hypot(st.At.X-a.X, st.At.Y-a.Y)
					}
				}
				if w.Under {
					under += l
				} else {
					over += l
				}
			}
			for _, h := range s.Hubs {
				for _, q := range h.Outline {
					grow(q, 0)
				}
			}
			for _, n := range s.Nodes {
				grow(n.At, 0)
				if n.Kind == mapfile.NodeCrossing && n.Neighbour >= 0 {
					p.Links |= 1 << n.Neighbour
				}
			}
			// a storey whose ways all end in its own cell, landing or dead (a deck shorter than
			// the ground's cell under it, its heads over another road), is a band running
			// nowhere: the map maker's report tells it
			if p.Links == 0 {
				continue
			}
			p.Box = geom.NewAABB(lo, hi)
			p.Under = under > over
			if len(s.Ways) > 0 {
				st := s.Ways[0].Stations
				d := st[len(st)-1].At.Sub(st[0].At)
				if l := f32.Hypot(d.X, d.Y); l > 0 {
					p.Dir = geom.NewVec(d.X/l, d.Y/l)
				}
			}
			p.Top, _ = m.StoreyTop(c, s.Level)
			p.Height = p.Top - m.HeightOf(c)
			if p.Under {
				p.Height = min(p.Height, -storeyLift)
			} else {
				p.Height = max(p.Height, storeyLift)
			}
			out = append(out, p)
		}
	})
	return out
}

// StoreyKey tells a storey's piece from any other: its cell and storey, where it leads, how
// high it stands over its cell's level and how wide.
type StoreyKey struct {
	Cell   cell.ID
	Storey uint8
	Links  cell.Links
	Height float32
	Width  float32
}

// Key is the piece's key.
func (p StoreyPiece) Key() StoreyKey {
	return StoreyKey{Cell: p.Cell, Storey: p.Storey, Links: p.Links, Height: p.Height,
		Width: p.Width}
}

// Complexes are pieces by the complex each is of, the complexes in their numbers' order.
func Complexes(pieces []StoreyPiece) [][]StoreyPiece {
	pieces = slices.Clone(pieces)
	slices.SortStableFunc(pieces, func(a, b StoreyPiece) int {
		return cmp.Compare(a.Complex, b.Complex)
	})
	var out [][]StoreyPiece
	for k := 0; k < len(pieces); {
		n := k + 1
		for n < len(pieces) && pieces[n].Complex == pieces[k].Complex {
			n++
		}
		out = append(out, pieces[k:n:n])
		k = n
	}
	return out
}

// Relaid tells, once a map's storeys are laid anew, which of the wholes standing for them
// stand for none now and which complexes have no whole yet: a whole stands for the complex
// whose pieces' keys are its own pieces'.
func Relaid[W comparable](standing map[W][]StoreyKey, wanted [][]StoreyPiece) (gone []W,
	fresh [][]StoreyPiece) {
	told := func(keys []StoreyKey) string {
		keys = slices.Clone(keys)
		slices.SortFunc(keys, func(a, b StoreyKey) int {
			return cmp.Or(cmp.Compare(a.Cell, b.Cell), cmp.Compare(a.Storey, b.Storey))
		})
		return fmt.Sprint(keys)
	}
	stands := map[string]bool{}
	for _, complex := range wanted {
		keys := make([]StoreyKey, len(complex))
		for i, piece := range complex {
			keys[i] = piece.Key()
		}
		stands[told(keys)] = false
	}
	for whole, keys := range standing {
		k := told(keys)
		if stood, ok := stands[k]; ok && !stood {
			stands[k] = true
			continue
		}
		gone = append(gone, whole)
	}
	for _, complex := range wanted {
		keys := make([]StoreyKey, len(complex))
		for i, piece := range complex {
			keys[i] = piece.Key()
		}
		if !stands[told(keys)] {
			fresh = append(fresh, complex)
		}
	}
	return gone, fresh
}

// storeyLift is the least a piece's Height lies off its cell's level, metres: one of none
// would lie on the ground
const storeyLift = 0.01

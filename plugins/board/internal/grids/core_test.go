package grids_test

import (
	"fmt"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/plugins/board/internal/grids"
)

type lattice interface {
	Degree(c cell.ID) int
	Directions() int
	Toward(c cell.ID, i int) (cell.ID, bool)
	Back(c cell.ID, i int) int
	StepOf(c cell.ID, i int) geom.Vec
	Portal(c cell.ID, i int) (geom.Vec, geom.Vec)
	Opposite(i int) int
	Step(i int) geom.Vec
	Corner(i int) bool
	CellCenter(c cell.ID) geom.Vec
	CellOutline(c cell.ID, dst []geom.Vec) []geom.Vec
	EachCell(fn func(c cell.ID))
}

// TestALatticeAnswersTheCoreByItsDirections holds the square and the hex grid, wrapping and not,
// to their own directions: every cell's degree theirs, its way back the opposite, its step the
// direction's, a neighbour across a seam too, and each portal on both cells' outlines, an edge's
// middle where the step crosses it, a corner direction's one corner.
func TestALatticeAnswersTheCoreByItsDirections(t *testing.T) {
	wrapped := grids.NewSquare(5, 4, 10)
	wrapped.SetWrap(true, true)
	hexWrapped := grids.NewHex(5, 4, 8)
	hexWrapped.SetWrap(true, true)
	for name, g := range map[string]lattice{
		"square":          grids.NewSquare(5, 4, 10),
		"square wrapping": wrapped,
		"hex":             grids.NewHex(5, 4, 8),
		"hex wrapping":    hexWrapped,
	} {
		g.EachCell(func(c cell.ID) {
			at := fmt.Sprintf("%s, cell %d", name, c)
			if d := g.Degree(c); d != g.Directions() {
				t.Errorf("%s: degree %d, directions %d", at, d, g.Directions())
			}
			if b := g.Back(c, g.Degree(c)); b != -1 {
				t.Errorf("%s: the way back past the degree is %d", at, b)
			}
			mid := g.CellCenter(c)
			for i := range g.Degree(c) {
				if b := g.Back(c, i); b != g.Opposite(i) {
					t.Errorf("%s: the way back from %d is %d, the opposite %d", at, i, b,
						g.Opposite(i))
				}
				s := g.StepOf(c, i)
				if s != g.Step(i) {
					t.Errorf("%s: the step to %d is %v, the direction's %v", at, i, s, g.Step(i))
				}
				a, b := g.Portal(c, i)
				if !onOutline(g.CellOutline(c, nil), a) || !onOutline(g.CellOutline(c, nil), b) {
					t.Errorf("%s: the portal %d (%v, %v) off its outline", at, i, a, b)
				}
				exit := geom.NewVec(mid.X+s.X/2, mid.Y+s.Y/2)
				if half := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2); !near(half, exit) {
					t.Errorf("%s: the portal %d's middle %v, the step crosses at %v", at, i,
						half, exit)
				}
				if g.Corner(i) != (a == b) {
					t.Errorf("%s: the portal %d is %v, %v, through a corner %v", at, i, a, b,
						g.Corner(i))
				}
				n, ok := g.Toward(c, i)
				if !ok {
					continue
				}
				if back, ok := g.Toward(n, g.Back(c, i)); !ok || back != c {
					t.Errorf("%s: the neighbour %d leads back to %d (%v)", at, i, back, ok)
				}
				// the neighbour as c sees it, across a seam where the grid wraps
				m := g.CellCenter(n)
				shift := geom.NewVec(mid.X+s.X-m.X, mid.Y+s.Y-m.Y)
				var seen []geom.Vec
				for _, p := range g.CellOutline(n, nil) {
					seen = append(seen, geom.NewVec(p.X+shift.X, p.Y+shift.Y))
				}
				if !onOutline(seen, a) || !onOutline(seen, b) {
					t.Errorf("%s: the portal %d (%v, %v) off the neighbour's outline", at, i, a, b)
				}
			}
		})
	}
}

// onOutline reports whether p lies on the polygon's edges, within float32's reach of them
func onOutline(poly []geom.Vec, p geom.Vec) bool {
	for k := range poly {
		a, b := poly[k], poly[(k+1)%len(poly)]
		if distanceToSegment(p, a, b) <= 1e-3 {
			return true
		}
	}
	return false
}

func near(a, b geom.Vec) bool { return f32.Hypot(a.X-b.X, a.Y-b.Y) <= 1e-3 }

func distanceToSegment(p, a, b geom.Vec) float32 {
	ab, ap := b.Sub(a), p.Sub(a)
	l := ab.X*ab.X + ab.Y*ab.Y
	if l == 0 {
		return f32.Hypot(ap.X, ap.Y)
	}
	t := min(max((ap.X*ab.X+ap.Y*ab.Y)/l, 0), 1)
	return f32.Hypot(ap.X-ab.X*t, ap.Y-ab.Y*t)
}

package site

import (
	"math"
	"slices"

	roads "github.com/kjkrol/gram/plugins/roads/site"
)

const (
	// how near a strip's far edge its row may stand before the strip takes a pair of rows
	// mirrored in each of its edges, metres
	rowLeast = 0.25
	// how far past the verge's row the bank closing it in the picture stands at the least
	bankLeast = 1.0
)

// across is a road's rows: each strip's offsets from its line, every edge between two strips
// held by the rows nearest it either side standing as far from it, the bank's on each side
// beyond the verge, the right's first, and how far the kerb lies from the line
type across struct {
	strips [][]float32
	banks  [2]float32
	half   float32
}

// rowsOf works a road's rows out from the carriageway's middle outward: a strip's row is
// the mirror across its inner edge of the row inside it, and where that would stand past
// its far edge, the row inside gets another as near the edge as the strip lets
func rowsOf(a roads.Across) across {
	n := len(a.Strips)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		switch oi, oj := a.Strips[i].Offset, a.Strips[j].Offset; {
		case oi < oj:
			return -1
		case oi > oj:
			return 1
		}
		return 0
	})
	out := across{strips: make([][]float32, n), half: a.Half()}
	first, last := -1, -1
	for k, i := range order {
		if a.Strips[i].Kind == roads.Lane {
			out.strips[i] = []float32{a.Strips[i].Offset}
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	if first < 0 {
		return out
	}
	for side, from := range [2]int{first, last} {
		sign := float32(-1)
		step := -1
		if side == 1 {
			sign, step = 1, 1
		}
		prev := order[from]
		for k := from + step; k >= 0 && k < n; k += step {
			i := order[k]
			s := a.Strips[i]
			edge := a.Strips[prev].Offset + sign*a.Strips[prev].Width/2
			// the row nearest the edge inside it
			var near float32
			for _, r := range out.strips[prev] {
				near = max(near, sign*r)
			}
			d := sign*edge - near
			outer := k+step < 0 || k+step >= n
			if !outer && d > s.Width-rowLeast {
				d2 := min(d/2, s.Width/2)
				out.strips[prev] = append(out.strips[prev], sign*(sign*edge-d2))
				d = d2
			}
			row := sign * (sign*edge + d)
			out.strips[i] = []float32{row}
			if outer {
				bank := sign*row + max(2*(s.Width-d), bankLeast)
				out.banks[side] = sign * bank
			}
			prev = i
		}
	}
	for i := range out.strips {
		slices.Sort(out.strips[i])
	}
	return out
}

// reach is how far the road's rows reach from its line, its banks among them
func (c across) reach() float32 {
	return float32(math.Max(math.Abs(float64(c.banks[0])), math.Abs(float64(c.banks[1]))))
}

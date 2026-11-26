package mesh

import (
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/cell"
	"github.com/kjkrol/gram/render/gputest"
)

// rings are cells by their outlines, each under every box its outline's box meets
type rings [][][]geom.Vec

func (r rings) CellsUnder(box geom.AABB, fn func(c cell.ID)) {
	for c, outline := range r {
		lo, hi := outline[0][0], outline[0][0]
		for _, ring := range outline {
			for _, p := range ring {
				lo = geom.NewVec(min(lo.X, p.X), min(lo.Y, p.Y))
				hi = geom.NewVec(max(hi.X, p.X), max(hi.Y, p.Y))
			}
		}
		if lo.X <= box.BottomRight.X && hi.X >= box.TopLeft.X && lo.Y <= box.BottomRight.Y &&
			hi.Y >= box.TopLeft.Y {
			fn(cell.ID(c))
		}
	}
}

func (r rings) Rings(c cell.ID, fn func(ring []geom.Vec)) {
	for _, ring := range r[c] {
		fn(ring)
	}
}

func outline(x0, y0, x1, y1 float32) []geom.Vec {
	return []geom.Vec{geom.NewVec(x0, y0), geom.NewVec(x1, y0), geom.NewVec(x1, y1),
		geom.NewVec(x0, y1)}
}

func TestACellsEdgesAreLaidOnceCutToTheSectorInPieces(t *testing.T) {
	// the sector 0..16 square: two cells sharing x = 8 inside it, a third past its east side
	// sharing x = 16 with the second, which is the next sector's, and a hole in the first
	cells := rings{
		{outline(0, 0, 8, 16), outline(2, 2, 4, 4)},
		{outline(8, 0, 16, 16)},
		{outline(16, 0, 30, 16)},
		{outline(2, 2, 4, 4)},
	}
	box := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(16, 16))
	height := func(p geom.Vec) float32 { return 100 + p.X + 2*p.Y }
	data := edgesOf(cells, box, height)
	if len(data)%8 != 0 {
		t.Fatalf("%d floats, not instances of eight", len(data))
	}
	type piece struct{ a, b geom.Vec }
	var got []piece
	length := float32(0)
	for i := 0; i < len(data); i += 8 {
		a, b := geom.NewVec(data[i], data[i+1]), geom.NewVec(data[i+2], data[i+3])
		got = append(got, piece{a, b})
		long := f32.Hypot(b.X-a.X, b.Y-a.Y)
		length += long
		if long > pieceLength+1e-4 || long <= 0 {
			t.Errorf("a piece from %v to %v, %v long; want up to %v", a, b, long, pieceLength)
		}
		for _, p := range []geom.Vec{a, b} {
			if p.X < 0 || p.X > 16 || p.Y < 0 || p.Y > 16 {
				t.Errorf("a piece's end %v off the sector", p)
			}
		}
		if data[i+4] != height(a) || data[i+5] != height(b) {
			t.Errorf("a piece from %v to %v told the heights %v, %v; want %v, %v", a, b,
				data[i+4], data[i+5], height(a), height(b))
		}
	}
	// the first square's west side, the two squares' north sides, the shared x = 8 and the
	// hole's four; not x = 16 nor y = 16, along the sector's east and south sides
	if want := float32(16 + 8 + 8 + 16 + 8); f32.Abs(length-want) > 1e-3 {
		t.Errorf("the pieces run %v m, want %v: every edge once, cut to the sector", length,
			want)
	}
	for i := range got {
		for j := range i {
			if got[i] == got[j] || got[i] == (piece{got[j].b, got[j].a}) {
				t.Errorf("the piece from %v to %v twice", got[i].a, got[i].b)
			}
		}
	}
	if slices.ContainsFunc(got, func(p piece) bool { return p.a.X == 16 && p.b.X == 16 }) {
		t.Error("a piece along the sector's east side, the next sector's")
	}
}

func TestAnEdgeIsCutWhereItCrossesTheSector(t *testing.T) {
	box := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(16, 16))
	for _, c := range []struct {
		a, b, from, to geom.Vec
		ok             bool
	}{
		{geom.NewVec(-8, 8), geom.NewVec(24, 8), geom.NewVec(0, 8), geom.NewVec(16, 8), true},
		{geom.NewVec(8, -8), geom.NewVec(8, 4), geom.NewVec(8, 0), geom.NewVec(8, 4), true},
		{geom.NewVec(20, 0), geom.NewVec(30, 10), geom.Vec{}, geom.Vec{}, false},
		{geom.NewVec(0, 16), geom.NewVec(10, 16), geom.Vec{}, geom.Vec{}, false},
		{geom.NewVec(0, 0), geom.NewVec(10, 0), geom.NewVec(0, 0), geom.NewVec(10, 0), true},
	} {
		from, to, ok := cut(c.a, c.b, box)
		if ok != c.ok || ok && (from != c.from || to != c.to) {
			t.Errorf("the edge from %v to %v cut to %v, %v (%v); want %v, %v (%v)", c.a, c.b,
				from, to, ok, c.from, c.to, c.ok)
		}
	}
}

func TestTheLinesShaderCompiles(t *testing.T) {
	gputest.Need(t)
	if err := lineShader.Compile(); err != nil {
		t.Error(err)
	}
}

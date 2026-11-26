package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
)

// the far ground's squares a chunk a side: a chunk is drawn or passed by as a whole
const farChunk = 32

// farGround is the ground told from afar (Map.Far) as triangles of a grid, a chunk after
// another: what is drawn in the parts seen that the plane stands in none of
type farGround struct {
	triangles []float32
	chunks    []farPiece
}

// farPiece is a chunk's triangles, from the first, and what they cover
type farPiece struct {
	box       geom.AABB
	low, high float32
	first     int
	count     int
}

// spacing is how far apart the far ground's corners lie: twice as far as the map's sparsest
// points must stand apart
func (g *ground) spacing() float32 {
	return g.m.Apart * float32(int(1)<<g.m.Rungs)
}

// makeFar lays the far ground over the whole world, a chunk at a time, so a level in tiles is
// read a tile of its overview at a time
func (g *ground) makeFar() farGround {
	s := g.spacing()
	cols, rows := int(math.Ceil(float64(g.width/s))), int(math.Ceil(float64(g.height/s)))
	at := func(i, j int) geom.Vec {
		return geom.NewVec(min(float32(i)*s, g.width), min(float32(j)*s, g.height))
	}
	c := g.look.Colors[Ground]
	rgb := [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	taken := float32(takenOf(g.look.Takes[Ground]))
	var f farGround
	for cj := 0; cj < rows; cj += farChunk {
		for ci := 0; ci < cols; ci += farChunk {
			i1, j1 := min(ci+farChunk, cols), min(cj+farChunk, rows)
			// the chunk's corners and a ring round them, for the ways up at its edges
			w, h := i1-ci+3, j1-cj+3
			heights := make([]float32, w*h)
			for j := range h {
				for i := range w {
					vi, vj := min(max(ci+i-1, 0), cols), min(max(cj+j-1, 0), rows)
					heights[j*w+i] = g.m.Far(at(vi, vj))
				}
			}
			height := func(i, j int) float32 { return heights[(j-cj+1)*w+i-ci+1] }
			up := func(i, j int) [3]float32 {
				dx := at(min(i+1, cols), j).X - at(max(i-1, 0), j).X
				dy := at(i, min(j+1, rows)).Y - at(i, max(j-1, 0)).Y
				n := [3]float32{
					-(height(i+1, j) - height(i-1, j)) / dx,
					-(height(i, j+1) - height(i, j-1)) / dy,
					1,
				}
				l := f32.Sqrt(n[0]*n[0] + n[1]*n[1] + 1)
				return [3]float32{n[0] / l, n[1] / l, 1 / l}
			}
			piece := farPiece{first: len(f.triangles) / triangleFloats,
				low: float32(math.Inf(1)), high: float32(math.Inf(-1))}
			corner := func(i, j, v int) {
				p := at(i, j)
				z := height(i, j)
				piece.low, piece.high = min(piece.low, z), max(piece.high, z)
				f.triangles = append(f.triangles, p.X, p.Y, z, rgb[v])
			}
			way := func(i, j int) {
				n := up(i, j)
				f.triangles = append(f.triangles, n[0], n[1], n[2], taken)
			}
			for j := cj; j < j1; j++ {
				for i := ci; i < i1; i++ {
					for _, t := range [2][3][2]int{
						{{i, j}, {i + 1, j}, {i + 1, j + 1}},
						{{i, j}, {i + 1, j + 1}, {i, j + 1}},
					} {
						for v, k := range t {
							corner(k[0], k[1], v)
						}
						for _, k := range t {
							way(k[0], k[1])
						}
					}
				}
			}
			piece.count = len(f.triangles)/triangleFloats - piece.first
			piece.box = geom.NewAABB(at(ci, cj), at(i1, j1))
			f.chunks = append(f.chunks, piece)
		}
	}
	return f
}

// held is a part's word to the shaders: red whether the plane stands in it as drawn, green
// whether it is seen at all, blue which of the eight round it the plane stands in, a bit each
// (W E N S NW NE SW SE), one past the world's edge as the part itself
func (g *ground) held() []byte {
	out := make([]byte, 4*len(g.parts))
	ways := [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	for i := range g.parts {
		p := &g.parts[i]
		col, row := i%g.pcols, i/g.pcols
		var laid byte
		for b, w := range ways {
			drawn := p.drawn
			if c, r := col+w[0], row+w[1]; c >= 0 && c < g.pcols && r >= 0 && r < g.prows {
				drawn = g.parts[r*g.pcols+c].drawn
			}
			if drawn {
				laid |= 1 << b
			}
		}
		if p.drawn {
			out[4*i] = 255
		}
		if p.seen {
			out[4*i+1] = 255
		}
		out[4*i+2], out[4*i+3] = laid, 255
	}
	return out
}

// afar reports whether some part is seen that the plane is drawn standing in none of
func (g *ground) afar() bool {
	for i := range g.parts {
		if g.parts[i].seen && !g.parts[i].drawn {
			return true
		}
	}
	return false
}

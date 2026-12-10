package light

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/kjkrol/gram/internal/f32"
)

// The lamps of a picture (the top of light.wgsl's Lights image, the shelters' rows under them
// from the row GridHigh): a grid of GridCells by GridCells cells over
// what its camera sees, each naming the lamps that reach it, GridSlots at most, and under it the
// lamps a row of GridRow, LampTexels float32s each.
const (
	GridCells  = 64
	GridSlots  = 6
	GridLamps  = 1024
	GridRow    = 16
	LampTexels = 16
	// GridWide and GridHigh are the image's size in texels.
	GridWide = GridCells * 4
	GridHigh = GridCells + GridLamps/GridRow
)

// Grid is the lamps of a picture by where they shine: every lamp reaching the window it was
// laid over, found by the cell a point lies in.
type Grid struct {
	X0, Y0, Cell float32
	// Low is the height the lamps' are written from in the image: the lowest of theirs.
	Low   float32
	Lamps []Lamp
	cells [GridCells * GridCells]gridCell
	from  []Lamp
}

type gridCell struct {
	n    uint8
	lamp [GridSlots]uint16
	// how strongly each lights the cell's middle, the weakest giving way to one past the slots
	share [GridSlots]float32
}

// Lay lays the grid over the box (x0, y0, x1, y1) with the lamps reaching it, reporting whether
// it stands other than before.
func (g *Grid) Lay(lamps []Lamp, box [4]float32) bool {
	x0, y0, cell := GridOver(box)
	if g.Cell == cell && g.X0 == x0 && g.Y0 == y0 && slices.Equal(g.from, lamps) {
		return false
	}
	g.X0, g.Y0, g.Cell = x0, y0, cell
	g.from = append(g.from[:0], lamps...)
	g.Lamps = g.Lamps[:0]
	clear(g.cells[:])
	side := cell * GridCells
	for _, l := range lamps {
		// one reaching under a quarter of a cell lights less than a pixel from so far
		if l.Reach < cell/4 || l.Reach <= 0 || l.X+l.Reach < x0 || l.Y+l.Reach < y0 || l.X-l.Reach > x0+side ||
			l.Y-l.Reach > y0+side || len(g.Lamps) == GridLamps {
			continue
		}
		g.Lamps = append(g.Lamps, l)
		g.reach(uint16(len(g.Lamps)-1), l)
	}
	g.Low = 0
	for i, l := range g.Lamps {
		if i == 0 || l.Z < g.Low {
			g.Low = l.Z
		}
	}
	return true
}

// GridOver is where a grid laid over the box (x0, y0, x1, y1) starts and how wide its cells are:
// a power of two, the grid starting on a cell's edge, so a camera moving lays it anew a cell at
// a time.
func GridOver(box [4]float32) (x0, y0, cell float32) {
	span := max(box[2]-box[0], box[3]-box[1], 1)
	cell = float32(math.Exp2(math.Ceil(math.Log2(float64(span / (GridCells - 1))))))
	x0 = float32(math.Floor(float64(box[0]/cell))) * cell
	y0 = float32(math.Floor(float64(box[1]/cell))) * cell
	return x0, y0, cell
}

// reach names the lamp l, the k-th of the grid's, in every cell it reaches
func (g *Grid) reach(k uint16, l Lamp) {
	lo := func(v float32) int { return max(int(math.Floor(float64(v/g.Cell))), 0) }
	hi := func(v float32) int { return min(int(math.Floor(float64(v/g.Cell))), GridCells-1) }
	for cy := lo(l.Y - l.Reach - g.Y0); cy <= hi(l.Y+l.Reach-g.Y0); cy++ {
		for cx := lo(l.X - l.Reach - g.X0); cx <= hi(l.X+l.Reach-g.X0); cx++ {
			mx, my := g.X0+(float32(cx)+0.5)*g.Cell, g.Y0+(float32(cy)+0.5)*g.Cell
			// the nearest the lamp a point of the cell lies, on the lamp's level
			dx := max(f32.Abs(mx-l.X)-g.Cell/2, 0)
			dy := max(f32.Abs(my-l.Y)-g.Cell/2, 0)
			d := float32(math.Hypot(float64(dx), float64(dy)))
			if d >= l.Reach {
				continue
			}
			share := (1 - d/l.Reach) * max(l.Color[0], l.Color[1], l.Color[2])
			c := &g.cells[cy*GridCells+cx]
			if c.n < GridSlots {
				c.lamp[c.n], c.share[c.n] = k, share
				c.n++
				continue
			}
			weak := 0
			for j := 1; j < GridSlots; j++ {
				if c.share[j] < c.share[weak] {
					weak = j
				}
			}
			if share > c.share[weak] {
				c.lamp[weak], c.share[weak] = k, share
			}
		}
	}
}

// Light is the light at (x, y, z) of the grid's lamps burning under shelter, or of every one
// where all says.
func (g *Grid) Light(x, y, z float32, shelter uint16, all bool) Light {
	var sum Light
	if g.Cell <= 0 {
		return sum
	}
	cx := int(math.Floor(float64((x - g.X0) / g.Cell)))
	cy := int(math.Floor(float64((y - g.Y0) / g.Cell)))
	if cx < 0 || cy < 0 || cx >= GridCells || cy >= GridCells {
		return sum
	}
	c := &g.cells[cy*GridCells+cx]
	for _, k := range c.lamp[:c.n] {
		l := g.Lamps[k]
		if !all && l.Shelter != shelter {
			continue
		}
		if lit, ok := l.Light(x, y, z); ok {
			sum[0], sum[1], sum[2] = sum[0]+lit[0], sum[1]+lit[1], sum[2]+lit[2]
		}
	}
	return sum
}

// How the image holds a lamp's place and reach: in 16 bits, gridStep steps a cell, the place
// from gridBefore cells before the grid's start and from the height Low. A float32 a texel, taken
// apart for every lamp of every pixel, cost the frame more than the lamps' light itself.
const (
	gridStep   = 256
	gridBefore = 96
)

// Pixels appends to dst the grid as the Lights image holds it, RGBA row by row: a cell four
// texels, how many lamps reach it and their places two a texel, then the lamps, five texels each:
// where it stands, how high and how far it reaches, 16 bits each; its colour, a byte a channel
// of the fourth's sixteenths; its way and its cone's cosine, a byte each; its shelter, 16 bits.
func (g *Grid) Pixels(dst []byte) []byte {
	at := len(dst)
	dst = append(dst, make([]byte, 4*GridWide*GridHigh)...)
	pix := dst[at:]
	for i := range g.cells {
		c := &g.cells[i]
		o := 16 * i
		pix[o] = c.n
		for j, k := range c.lamp[:c.n] {
			binary.LittleEndian.PutUint16(pix[o+4+2*j:], k)
		}
	}
	fixed := func(v float32) uint16 {
		return uint16(min(max(math.Round(float64(v/g.Cell)*gridStep), 0), math.MaxUint16))
	}
	for k, l := range g.Lamps {
		o := 4 * ((GridCells+k/GridRow)*GridWide + (k%GridRow)*LampTexels)
		for j, v := range [4]uint16{
			fixed(l.X - g.X0 + gridBefore*g.Cell),
			fixed(l.Y - g.Y0 + gridBefore*g.Cell),
			fixed(l.Z - g.Low),
			fixed(l.Reach),
		} {
			binary.LittleEndian.PutUint16(pix[o+2*j:], v)
		}
		packColor(pix[o+8:], l.Color)
		for j, v := range [4]float32{l.Way[0], l.Way[1], l.Way[2], l.Spread} {
			pix[o+12+j] = uint8(math.Round(float64(min(max(v, -1), 1))*127) + 128)
		}
		binary.LittleEndian.PutUint16(pix[o+16:], l.Shelter)
	}
	return dst
}

// the strongest light a lamp's colour is written with
const colorMost = 16

// packColor writes c into the four bytes of dst: a byte a channel, of the fourth's share of
// colorMost, so a lamp of any strength keeps eight bits of its brightest.
func packColor(dst []byte, c Light) {
	m := min(max(c[0], c[1], c[2]), colorMost)
	if m <= 0 {
		clear(dst[:4])
		return
	}
	a := math.Ceil(float64(m) / colorMost * 255)
	for j, v := range c {
		dst[j] = uint8(math.Round(min(max(float64(v)*255/(a*colorMost), 0), 1) * 255))
	}
	dst[3] = uint8(a)
}

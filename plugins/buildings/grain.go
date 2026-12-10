package buildings

import (
	"math"

	"github.com/kjkrol/gram/render"
)

// The walls' grain (common.wgsl's grainAt), an image repeating past its edges: in red a noise
// of four octaves, grainBlots cells of its coarsest across, in green a noise of grainFine cells.
// Worked out for every pixel of a wall, the same noise was two fifths of a frame before a house.
const (
	grainSide  = 256
	grainBlots = 16
	grainFine  = 64
)

// wallGrain is the image of the walls' grain, made as it is first asked for.
func (p *Plugin) wallGrain() *render.Image {
	if p.grain != nil {
		return p.grain
	}
	pix := make([]byte, 4*grainSide*grainSide)
	for y := range grainSide {
		for x := range grainSide {
			u, v := (float64(x)+0.5)/grainSide, (float64(y)+0.5)/grainSide
			var sum, all float64
			amp := 0.5
			for o := range 4 {
				cells := grainBlots << o
				sum += amp * tiledNoise(u*float64(cells), v*float64(cells), cells, uint32(o))
				all += amp
				amp /= 2
			}
			at := 4 * (y*grainSide + x)
			pix[at] = uint8(math.Round(sum / all * 255))
			pix[at+1] = uint8(math.Round(tiledNoise(u*grainFine, v*grainFine, grainFine, 9) * 255))
			pix[at+3] = 255
		}
	}
	p.grain = render.NewImage(grainSide, grainSide)
	p.grain.WritePixels(pix)
	return p.grain
}

// tiledNoise is smooth noise in [0, 1) at (x, y), a cell a unit, repeating every cells
func tiledNoise(x, y float64, cells int, seed uint32) float64 {
	ix, iy := math.Floor(x), math.Floor(y)
	fx, fy := x-ix, y-iy
	ux, uy := fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	at := func(dx, dy int) float64 {
		cx, cy := (int(ix)+dx)%cells, (int(iy)+dy)%cells
		h := uint32(cx)*0x9E3779B1 ^ uint32(cy)*0x85EBCA77 ^ seed*0xC2B2AE3D
		h ^= h >> 15
		h *= 0x2C1B3C6D
		h ^= h >> 12
		h *= 0x297A2D39
		h ^= h >> 15
		return float64(h>>8) / (1 << 24)
	}
	a, b, c, d := at(0, 0), at(1, 0), at(0, 1), at(1, 1)
	return a + (b-a)*ux + (c-a)*uy + (a-b-c+d)*ux*uy
}

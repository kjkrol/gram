package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/mosaic/plane"
)

const (
	// how far apart a shore's pair stands across its line, and along it at the most, metres
	shoreApart = 1.0
	shoreMost  = 8.0
	// how far out past a pair by a corner or round an islet a point of the sea's more stands,
	// metres; how sharply the line turns there, radians; how long an islet's outline is at most
	shoreGuard = 3.0
	shoreTurn  = math.Pi / 9
	shoreIslet = 200.0
	// the Step of the ground's own points in the sea, a pair's on the sea's side among them,
	// one no point of the board's stands at (mosaic/site's are 0 and 1): the corners round
	// them are the sea's alone, at zero, whatever the land beside weighs
	seaStep = 2
)

// mostlySea reports whether a cell of the ground's own is the sea's: low, every corner of it at
// zero or under, or most of the ground the plane draws within its rings at zero, its heights
// kept in steps of step; a cell with no corner at zero is the land's
func mostlySea(p *plane.Plane, rings [][]geom.Vec, corners [][]mapfile.Corner, box geom.AABB,
	low bool, step float32) bool {
	if low {
		return true
	}
	wet := false
	for _, r := range corners {
		for _, u := range r {
			wet = wet || mapfile.StepOf(u.Height, step) <= 0
		}
	}
	if !wet {
		return false
	}
	w, h := float64(box.BottomRight.X-box.TopLeft.X), float64(box.BottomRight.Y-box.TopLeft.Y)
	d := max(math.Sqrt(w*h)/24, 1)
	in, sea := 0, 0
	for y := float64(box.TopLeft.Y) + d/2; y < float64(box.BottomRight.Y); y += d {
		for x := float64(box.TopLeft.X) + d/2; x < float64(box.BottomRight.X); x += d {
			at := geom.NewVec(float32(x), float32(y))
			if !inRings(rings, at) {
				continue
			}
			in++
			if z, ok := p.HeightAt(at); ok && mapfile.StepOf(z, step) <= 0 {
				sea++
			}
		}
	}
	return 2*sea > in
}

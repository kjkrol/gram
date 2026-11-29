package mosaic

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/mosaic/plane"
)

const (
	// how far apart a shore's pair stands across its line, and along it at the most, and where
	// a point of the land's not a pair's stands near the line, metres
	shoreApart   = 1.0
	shoreMost    = 8.0
	shoreCrowded = 2.0
	// the surf's reach a shore is laid for, metres, and how far out the row behind its pairs
	// stands, twice that: the sea's cells on the line reach a band out, where the shore's mark
	// has faded, and a scene's reach past the band is cut at it
	shoreBand = 20.0
	shoreRow  = 2 * shoreBand
	// how sharply a coastline turns at a corner either edge holds a pair by, radians
	shoreTurn = math.Pi / 9
	// the bit of the origin the shore's pairs' points of the sea are laid under, one no other
	// origin holds: the ground's own, their fans' points are marked on the shore
	shoreWet plane.Origin = 1 << 62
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

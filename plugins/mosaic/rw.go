package mosaic

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/render"
)

// Read reads the ground.
type Read struct{ p *Plugin }

// HeightAt is the ground's height at (x, y) as it is drawn there: the map's told from afar
// where nothing of it is laid.
func (r *Read) HeightAt(x, y float32) float32 {
	g, at := r.p.ground, geom.NewVec(x, y)
	if !g.parts[g.partAt(at)].drawn {
		return g.m.Far(at)
	}
	h, _ := g.plane.HeightAt(at)
	return h
}

// Hazes reports whether the air hazes the ground.
func (r *Read) Hazes() bool { return r.p.Res.Settings.Haze }

// Free reports whether (x, y, z) lies over the ground: where a camera may be.
func (r *Read) Free(x, y, z float32) bool { return z > r.HeightAt(x, y) }

// Span is the lowest and the highest the ground's points lie.
func (r *Read) Span() (low, high float32) { return r.p.ground.low, r.p.ground.high }

// Counts is how many cells the ground is drawn in now and how many triangles its sectors hold.
func (r *Read) Counts() (cells, triangles int) {
	return r.p.ground.plane.Drawn(), r.p.ground.triangles
}

// Reporter is the ground's line on the telemetry panel: the squares of the map's tile it is
// laid in, in full and in outline, and the cells and triangles it is drawn in.
func (r *Read) Reporter() render.Reporter { return reporter{r} }

type reporter struct{ r *Read }

func (rp reporter) Report(line func(label, value string)) {
	inFull, inOutline, all := rp.r.Parts()
	cells, triangles := rp.r.Counts()
	line("Ground", fmt.Sprintf("full %d\noutlined %d of %d\ncells %d\ntriangles %d", inFull,
		inOutline, all, cells, triangles))
}

// Parts is how many squares of the map's tile the ground is laid in: those standing in full,
// those in outline, and all there are.
func (r *Read) Parts() (inFull, inOutline, all int) {
	g := r.p.ground
	for i := range g.parts {
		if g.parts[i].state == outlined {
			inOutline++
		}
	}
	return g.full, inOutline, len(g.parts)
}

// Write changes the ground's settings, on the game's goroutine.
type Write struct{ p *Plugin }

// SetHaze has the air haze the ground as thick as the weather makes it, through any camera: far
// off from an eye, over the ground from above; off by default, all clear (Settings.Haze).
func (w *Write) SetHaze(on bool) { w.p.Res.Settings.Haze = on }

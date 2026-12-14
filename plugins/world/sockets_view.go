package world

import (
	"image/color"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/command"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/render"
)

// ShowSockets has the ground before every entity's Socket outlined (Settings.Sockets), green
// where it is joined, red where barred: a look for finding out what joins what. The settings
// screen alone.
type ShowSockets struct{ On bool }

func (ShowSockets) Command() {}

var _ command.Command = ShowSockets{}

var (
	joinedColor = color.RGBA{R: 60, G: 220, B: 90, A: 255}
	partedColor = color.RGBA{R: 225, G: 225, B: 215, A: 255}
	barredColor = color.RGBA{R: 235, G: 60, B: 50, A: 255}
)

const (
	socketWidth = 2
	// over the figures standing where it lies
	socketLift = FigureLift + 0.6
	// how far over its own height a socket's ground is drawn: the ground's depth does not hide it
	socketRaise = 0.05
)

// a socket as drawn: the ring of the ground before it, how high each corner of it lies, on the
// ground there and no lower than the socket, and how it stands
type socketMark struct {
	ring    [4]geom.Vec
	heights [4]float32
	joined  bool
	barred  bool
}

// socketsView outlines the ground before every socket while the setting says, as published once
// a frame.
type socketsView struct {
	p     *Plugin
	drawn render.Buffered[[]socketMark]
}

var _ render.Overlying = (*socketsView)(nil)

// Overlies: drawn over the figures' ground (render.Overlying).
func (*socketsView) Overlies() {}

// Publish takes the sockets as the last step left them, for the frame drawn next.
func (v *socketsView) Publish() {
	b := v.drawn.Back()
	*b = (*b)[:0]
	if v.p.Res.Settings.Sockets {
		*b = append(*b, v.p.module.sockets.marks...)
	}
}

// Swap has what was published last drawn.
func (v *socketsView) Swap() { v.drawn.Swap() }

func (v *socketsView) Compose(f *render.Frame, cam camera.Camera) {
	for _, m := range *v.drawn.Front() {
		c := partedColor
		switch {
		case m.barred:
			c = barredColor
		case m.joined:
			c = joinedColor
		}
		mid := m.ring[0].Add(m.ring[2])
		top := max(m.heights[0], m.heights[1], m.heights[2], m.heights[3])
		at := f.Lifted(mid.X/2, mid.Y/2, top, socketLift).OverFigures()
		for k, a := range m.ring {
			n := (k + 1) % len(m.ring)
			b := m.ring[n]
			az, bz := m.heights[k]+socketRaise, m.heights[n]+socketRaise
			ax, ay := cam.Project(a.X, a.Y, az)
			bx, by := cam.Project(b.X, b.Y, bz)
			f.Edge(at, ax, ay, az, bx, by, bz, socketWidth, c)
		}
	}
}

func (v *socketsView) Draw(render.Target, camera.Camera, render.Uniforms) {}

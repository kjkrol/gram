package addresses

import (
	"image/color"
	"slices"

	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugin"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/plugins/world/view"
	"github.com/kjkrol/gram/render"
)

// shown pixels but the metres said: how far apart one street's name is written twice, the
// room left round a name and round a number, how many a metre spans for a house's number to
// be written, how far over the ground before its door a number stands, metres, and the
// mark's level, under a unit's route
const (
	signApart  = 420
	signRoom   = 6
	plateRoom  = 3
	plateLeast = 9
	plateHigh  = 2.4
	signLevel  = 0.25
	// metres: how much nearer than its halo a number's ink is told to stand, a halo's copy
	// a pixel higher standing nearer than it
	inkNearer = 0.3
)

var (
	ink  = color.RGBA{R: 38, G: 42, B: 52, A: 255}
	halo = color.RGBA{R: 255, G: 255, B: 255, A: 235}
	// where the halo's copies lie from the ink, shown pixels
	haloAt = [...][2]float32{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}, {0, -1}, {0, 1}, {-1, 0}, {1, 0}}
)

var (
	_ render.Direct    = (*renderer)(nil)
	_ render.Overlying = (*renderer)(nil)
	_ plugin.Publisher = (*renderer)(nil)
)

// renderer writes the streets' names and the houses' numbers a camera sees, over the world
type renderer struct {
	w        *world.Plugin
	settings *Settings
	signs    []sign
	plates   []plate
	named    *world.Feature
	numbered *world.Feature
	drawn    render.Buffered[Settings]
	grounded bool

	// the signs and the plates by the sectors of a grid as large
	cells           int
	signsIn, housed [][]int32

	names, numbers render.Labels
	wanted         []wanted
	taken          []taken
}

// wanted is a name that fits where it shows, taken the room a name or a number written takes
type wanted struct {
	sign   int32
	x, y   float32
	hx, hy float32
}

type taken struct {
	x, y, hx, hy float32
	name         string
}

func (r *renderer) Overlies() {}

// Publish takes what is written for the frame drawn next, the ground under each read once.
func (r *renderer) Publish() {
	b := r.drawn.Back()
	*b = *r.settings
	if r.grounded || !b.Streets && !b.Numbers {
		return
	}
	read := r.w.Read(0)
	for i := range r.signs {
		r.signs[i].z = read.GroundAt(r.signs[i].at)
	}
	for i := range r.plates {
		r.plates[i].z = read.GroundAt(r.plates[i].at) + plateHigh
	}
	r.grounded = true
}

func (r *renderer) Swap() { r.drawn.Swap() }

func (r *renderer) Compose(f *render.Frame, cam camera.Camera) {
	r.names.Reset()
	r.numbers.Reset()
	d := r.drawn.Front()
	if !d.Streets && !d.Numbers {
		return
	}
	v := r.w.Read(0).ViewFor(cam)
	p, ok := projectionOf(cam)
	if v == nil || v.Grid() == nil || !ok {
		return
	}
	r.index(v.Grid())
	r.taken = r.taken[:0]
	// a name along a street is a map's: none before a camera riding a unit
	if d.Streets && camera.HowOf(cam)&(camera.Behind|camera.Inside) == 0 {
		r.name(v, &p)
	}
	if d.Numbers {
		r.number(v, &p)
	}
	if len(r.taken) > 0 {
		f.DrawAt(render.OnTop(signLevel))
	}
}

func (r *renderer) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	r.numbers.Draw(t, cam, u)
	// a name is a mark: nothing standing hides it
	t.Depth = nil
	r.names.Draw(t, cam, u)
}

func (r *renderer) index(grid view.Grid) {
	if r.cells == grid.Len() {
		return
	}
	r.cells = grid.Len()
	r.signsIn, r.housed = make([][]int32, r.cells), make([][]int32, r.cells)
	for i, s := range r.signs {
		if k := grid.Of(s.at.X, s.at.Y); k >= 0 && k < r.cells {
			r.signsIn[k] = append(r.signsIn[k], int32(i))
		}
	}
	for i, p := range r.plates {
		if k := grid.Of(p.at.X, p.at.Y); k >= 0 && k < r.cells {
			r.housed[k] = append(r.housed[k], int32(i))
		}
	}
}

// name writes the names that fit the stretch of their street v shows, the greater streets
// first, none over another and none twice within signApart
func (r *renderer) name(v *view.View, p *projection) {
	r.wanted = r.wanted[:0]
	r.named.Seen(v, func(s world.Showing) {
		for _, i := range r.signsIn[s.Sector] {
			g := &r.signs[i]
			x, y, ok := p.pixel(g.at.X, g.at.Y, g.z)
			if !ok || !p.holds(x, y) {
				continue
			}
			ax, ay, ok := p.pixel(g.at.X+g.way.X*g.run/2, g.at.Y+g.way.Y*g.run/2, g.z)
			if !ok {
				continue
			}
			if g.wide == 0 {
				g.wide, g.tall = fontOf(g.rank).Measure(g.name)
			}
			half := f32.Hypot(ax-x, ay-y)
			wide, tall := g.wide*p.scale, g.tall*p.scale
			if half == 0 || wide > 2*half {
				continue
			}
			wx, wy := f32.Abs(ax-x)/half, f32.Abs(ay-y)/half
			r.wanted = append(r.wanted, wanted{sign: i, x: x, y: y,
				hx: (wx*wide + wy*tall) / 2, hy: (wy*wide + wx*tall) / 2})
		}
	})
	slices.SortFunc(r.wanted, func(a, b wanted) int {
		if ra, rb := r.signs[a.sign].rank, r.signs[b.sign].rank; ra != rb {
			return int(ra) - int(rb)
		}
		return int(a.sign) - int(b.sign)
	})
	for _, w := range r.wanted {
		g := &r.signs[w.sign]
		if !r.free(w.x, w.y, w.hx, w.hy, signRoom*p.scale, g.name, signApart*p.scale) {
			continue
		}
		r.taken = append(r.taken, taken{x: w.x, y: w.y, hx: w.hx, hy: w.hy, name: g.name})
		font := fontOf(g.rank)
		for _, o := range haloAt {
			r.names.TextAlong(font, g.name, g.at.X, g.at.Y, g.z, g.z, g.way.X, g.way.Y,
				o[0]-g.wide/2, o[1]-g.tall/2, halo)
		}
		r.names.TextAlong(font, g.name, g.at.X, g.at.Y, g.z, g.z, g.way.X, g.way.Y,
			-g.wide/2, -g.tall/2, ink)
	}
}

// number writes the numbers of the houses v shows large enough, none over another or a name
func (r *renderer) number(v *view.View, p *projection) {
	font := render.DefaultBoldFont()
	r.numbered.Seen(v, func(s world.Showing) {
		for _, i := range r.housed[s.Sector] {
			h := &r.plates[i]
			x, y, ok := p.pixel(h.at.X, h.at.Y, h.z)
			if !ok || !p.holds(x, y) {
				continue
			}
			_, up, ok := p.pixel(h.at.X, h.at.Y, h.z+1)
			if !ok || y-up < plateLeast*p.scale {
				continue
			}
			if h.wide == 0 {
				h.wide, h.tall = font.Measure(h.number)
			}
			hx, hy := h.wide*p.scale/2, h.tall*p.scale/2
			if !r.free(x, y-hy, hx, hy, plateRoom*p.scale, "", 0) {
				continue
			}
			r.taken = append(r.taken, taken{x: x, y: y - hy, hx: hx, hy: hy})
			for _, o := range haloAt {
				r.numbers.Text(font, h.number, h.at.X, h.at.Y, h.z, h.z, o[0]-h.wide/2,
					o[1]-h.tall, halo)
			}
			r.numbers.Text(font, h.number, h.at.X, h.at.Y, h.z, h.z+inkNearer, -h.wide/2,
				-h.tall, ink)
		}
	})
}

// free reports whether the box round (x, y) lies room clear of everything written, and apart
// from name written before
func (r *renderer) free(x, y, hx, hy, room float32, name string, apart float32) bool {
	for i := range r.taken {
		t := &r.taken[i]
		dx, dy := f32.Abs(x-t.x), f32.Abs(y-t.y)
		if dx < hx+t.hx+room && dy < hy+t.hy+room {
			return false
		}
		if name != "" && t.name == name && dx < apart && dy < apart {
			return false
		}
	}
	return true
}

func fontOf(rank uint8) *render.Font {
	if rank < 3 {
		return render.DefaultBoldFont()
	}
	return render.DefaultFont()
}

// projection is where a camera shows a point of the world, in its pixels, as render.Labels
// lays it
type projection struct {
	m     [16]float32
	eye   [3]float32
	bend  float32
	w, h  float32
	scale float32
}

func projectionOf(cam camera.Camera) (projection, bool) {
	rays, ok := cam.(camera.Rays)
	if !ok {
		return projection{}, false
	}
	f, ok := rays.Rays()
	if !ok {
		return projection{}, false
	}
	w, h := cam.Viewport()
	tr, ok := camera.SceneTransform(f, w, h)
	if !ok {
		return projection{}, false
	}
	return projection{m: tr.M, eye: tr.Eye, bend: tr.Bend, w: w, h: h,
		scale: camera.ResolutionOf(cam)}, true
}

func (p *projection) pixel(x, y, z float32) (px, py float32, ok bool) {
	ox, oy := x-p.eye[0], y-p.eye[1]
	z -= p.bend * (ox*ox + oy*oy)
	m := &p.m
	cw := m[3]*x + m[7]*y + m[11]*z + m[15]
	if cw <= 0 {
		return 0, 0, false
	}
	cx := (m[0]*x + m[4]*y + m[8]*z + m[12]) / cw
	cy := (m[1]*x + m[5]*y + m[9]*z + m[13]) / cw
	return (cx + 1) / 2 * p.w, (1 - cy) / 2 * p.h, true
}

func (p *projection) holds(x, y float32) bool {
	return x >= 0 && y >= 0 && x <= p.w && y <= p.h
}

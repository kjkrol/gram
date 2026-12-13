package roads

import (
	_ "embed"
	"image/color"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/camera"
	"github.com/kjkrol/gram/plugin"
	msite "github.com/kjkrol/gram/plugins/mosaic/site"
	"github.com/kjkrol/gram/render"
)

//go:embed shaders/bands.wgsl
var bandsWGSL []byte

var bandsShader = render.NewMeshShaderWith("roads bands", bandsWGSL,
	[]render.Uniform{{Name: "RoadViewProj", Size: 16}}).Vertexed(3)

// Look is how a network's roads are drawn over a board of squares or hexes: the colour of a
// lane, a pavement, a verge, a strip of green, a track, and of the lines painted on a road.
type Look struct {
	Lane     color.RGBA
	Pavement color.RGBA
	Verge    color.RGBA
	Green    color.RGBA
	Track    color.RGBA
	Paint    color.RGBA
}

// DefaultLook is asphalt, stone, grass, earth and white paint.
func DefaultLook() Look {
	return Look{
		Lane:     color.RGBA{R: 72, G: 74, B: 78, A: 255},
		Pavement: color.RGBA{R: 168, G: 162, B: 150, A: 255},
		Verge:    color.RGBA{R: 112, G: 138, B: 78, A: 255},
		Green:    color.RGBA{R: 96, G: 146, B: 70, A: 255},
		Track:    color.RGBA{R: 150, G: 126, B: 92, A: 255},
		Paint:    color.RGBA{R: 232, G: 232, B: 226, A: 255},
	}
}

// how far over the board the bands lie: over the tiles, under the units' shadows and the grid
const bandsLift = 0.03

// The lines painted on a road, metres: how wide, a dash and the run from one dash to the next.
const (
	paintWide  = 0.15
	paintDash  = 3.0
	paintEvery = 9.0
)

// bands draws a network's roads over a flat board: the triangles of what lies on the ground,
// told as the network changes and kept on the GPU till it changes again
type bands struct {
	look  Look
	on    *msite.On
	drawn render.Buffered[banded]
	// the words told last and their count, bumped as they change; what the GPU holds of them
	told  uint64
	kept  *render.Vertices
	held  uint64
	count int
	opts  render.DrawMeshOptions
}

type banded struct {
	words []uint32
	told  uint64
}

var (
	_ render.Direct    = (*bands)(nil)
	_ plugin.Publisher = (*bands)(nil)
)

func newBands() *bands { return &bands{look: DefaultLook()} }

// tell takes the network's roads as they lie now, drawn from the frame published next
func (b *bands) tell(on *msite.On) {
	b.on = on
	b.told++
}

func (b *bands) Publish() {
	back := b.drawn.Back()
	if back.told == b.told {
		return
	}
	back.told = b.told
	back.words = b.words(back.words[:0])
}

func (b *bands) Swap() { b.drawn.Swap() }

func (b *bands) Compose(f *render.Frame, _ camera.Camera) {
	if len(b.drawn.Front().words) > 0 {
		f.DrawAt(f.OnGround(bandsLift))
	}
}

func (b *bands) Draw(t render.Target, cam camera.Camera, u render.Uniforms) {
	front := b.drawn.Front()
	rays, ok := cam.(camera.Rays)
	if !ok || len(front.words) == 0 {
		return
	}
	f, _ := rays.Rays()
	w, h := cam.Viewport()
	tr, ok := camera.SceneTransform(f, w, h)
	if !ok {
		return
	}
	if b.kept == nil || b.held != front.told {
		if b.kept != nil {
			b.kept.Release()
		}
		b.kept, b.held, b.count = render.NewVertices(front.words), front.told, len(front.words)/3
	}
	if b.opts.Uniforms == nil {
		b.opts.Uniforms = map[string]any{}
	}
	u.Into(b.opts.Uniforms)
	b.opts.Uniforms["RoadViewProj"] = tr.M[:]
	b.opts.Mesh, b.opts.Vertices, b.opts.Untested = b.kept, b.count, true
	t.Screen.DrawMesh(nil, bandsShader, &b.opts)
}

// colourOf is the colour a band of a kind is drawn in
func (b *bands) colourOf(k msite.Kind) color.RGBA {
	switch k {
	case msite.Lane, msite.Middle, msite.Sector, msite.Crossing, msite.CarPark:
		return b.look.Lane
	case msite.Pavement, msite.Pedestrian, msite.Footway, msite.Square, msite.Steps:
		return b.look.Pavement
	case msite.Green, msite.Island, msite.Islet, msite.Separator:
		return b.look.Green
	case msite.Track:
		return b.look.Track
	}
	return b.look.Verge
}

// words are the triangles of the roads as they lie: each square and car park, each bed's
// bands, each junction's middle and its islands, then the lines painted between the lanes, a
// crossing's stripes and the lines between a car park's bays
func (b *bands) words(dst []uint32) []uint32 {
	if b.on == nil {
		return dst
	}
	tri := func(c color.RGBA, v ...geom.Vec) {
		col := uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
		for _, p := range v {
			dst = append(dst, math.Float32bits(p.X), math.Float32bits(p.Y), col)
		}
	}
	quad := func(c color.RGBA, p, q, r, s geom.Vec) {
		tri(c, p, q, r)
		tri(c, p, r, s)
	}
	for i := range b.on.Plazas {
		p := &b.on.Plazas[i]
		for _, t := range p.Middle {
			tri(b.colourOf(p.Kind), t[0], t[1], t[2])
		}
	}
	for i := range b.on.Beds {
		bed := &b.on.Beds[i]
		for k := 1; k < len(bed.Sections); k++ {
			a, c := bed.Sections[k-1].At, bed.Sections[k].At
			for j, band := range bed.Bands {
				if j+1 >= len(a) || j+1 >= len(c) {
					continue
				}
				kind := band.Kind
				if bed.Walked(k, j) {
					kind = msite.Pavement
				}
				quad(b.colourOf(kind), a[j], c[j], c[j+1], a[j+1])
			}
		}
	}
	for i := range b.on.Hubs {
		h := &b.on.Hubs[i]
		for _, t := range h.Middle {
			tri(b.look.Lane, t[0], t[1], t[2])
		}
		for _, t := range h.Isles {
			tri(b.look.Green, t[0], t[1], t[2])
		}
	}
	for i := range b.on.Beds {
		if bed := &b.on.Beds[i]; bed.Stretch >= 0 {
			b.paint(bed, quad)
			b.stripes(bed, quad)
		}
	}
	for i := range b.on.Plazas {
		for _, bay := range b.on.Plazas[i].Bays {
			if side, ok := aside(bay[0], bay[1], paintWide/2); ok {
				quad(b.look.Paint, bay[0].Sub(side), bay[1].Sub(side), bay[1].Add(side),
					bay[0].Add(side))
			}
		}
	}
	return dst
}

// stripes lays a bed's crossings' stripes across its carriageway
func (b *bands) stripes(bed *msite.Bed, quad func(c color.RGBA, p, q, r, s geom.Vec)) {
	c0, c1 := bed.Carriageway()
	across := func(at []geom.Vec) geom.Vec {
		return scaled(at[c1+1].Sub(at[c0]), 1/max(dist(at[c0], at[c1+1]), 0.01))
	}
	for _, z := range bed.Zebras {
		stripes := bed.Stripes(z)
		for k := z.From + 1; k <= z.To; k++ {
			a, c := bed.Sections[k-1].At, bed.Sections[k].At
			ua, uc := across(a), across(c)
			for _, s := range stripes {
				quad(b.look.Paint, a[c0].Add(scaled(ua, s[0])), c[c0].Add(scaled(uc, s[0])),
					c[c0].Add(scaled(uc, s[1])), a[c0].Add(scaled(ua, s[1])))
			}
		}
	}
}

// aside is the way left of the line from p to q, so long; false where the two are one place
func aside(p, q geom.Vec, long float32) (geom.Vec, bool) {
	l := dist(p, q)
	if l == 0 {
		return geom.Vec{}, false
	}
	return geom.NewVec(-(q.Y-p.Y)/l*long, (q.X-p.X)/l*long), true
}

func scaled(a geom.Vec, k float32) geom.Vec { return geom.NewVec(a.X*k, a.Y*k) }

// paint lays the lines between a bed's lanes: one whole down the middle of an even count of
// them, dashes between the others
func (b *bands) paint(bed *msite.Bed, quad func(c color.RGBA, p, q, r, s geom.Vec)) {
	first, last := -1, -1
	for j, band := range bed.Bands {
		if band.Kind != msite.Lane {
			continue
		}
		if first < 0 {
			first = j
		}
		last = j
	}
	lanes := last - first + 1
	if first < 0 || lanes < 2 {
		return
	}
	for j := first + 1; j <= last; j++ {
		whole := lanes%2 == 0 && j == first+lanes/2
		var along float32
		for k := 1; k < len(bed.Sections); k++ {
			a, c := bed.Sections[k-1].At, bed.Sections[k].At
			if j >= len(a) || j >= len(c) {
				continue
			}
			p, q := a[j], c[j]
			l := dist(p, q)
			if l == 0 {
				continue
			}
			if _, on := bed.Zebra(k); on {
				along += l
				continue
			}
			side := geom.NewVec(-(q.Y-p.Y)/l*paintWide/2, (q.X-p.X)/l*paintWide/2)
			piece := func(from, to float32) {
				u := geom.NewVec(p.X+(q.X-p.X)*from/l, p.Y+(q.Y-p.Y)*from/l)
				v := geom.NewVec(p.X+(q.X-p.X)*to/l, p.Y+(q.Y-p.Y)*to/l)
				quad(b.look.Paint, geom.NewVec(u.X-side.X, u.Y-side.Y),
					geom.NewVec(v.X-side.X, v.Y-side.Y), geom.NewVec(v.X+side.X, v.Y+side.Y),
					geom.NewVec(u.X+side.X, u.Y+side.Y))
			}
			if whole {
				piece(0, l)
			} else {
				n := float32(math.Floor(float64(along / paintEvery)))
				for ; n*paintEvery < along+l; n++ {
					from, to := max(n*paintEvery, along), min(n*paintEvery+paintDash, along+l)
					if to > from {
						piece(from-along, to-along)
					}
				}
			}
			along += l
		}
	}
}

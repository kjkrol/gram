package painter

import (
	"image"

	xdraw "golang.org/x/image/draw"

	"github.com/kjkrol/gram/render"
)

// photograph is a picture of the whole board seen from above the albedo takes colour from, as
// far as each kind's Style.Photographed says, until it is on the GPU at the albedo's pixels
type photograph struct {
	src     image.Image
	img     *render.Image
	version uint64 // one more for each set
}

// WithPhotograph has the albedo take colour from img, a picture of the whole board seen from
// above, its top-left corner the first cell's, as far as each kind's Style.Photographed says; nil
// none. It is resampled to the albedo's pixels once, as the albedo is first baked with it, and
// let go.
func (l *Painter) WithPhotograph(img image.Image) *Painter {
	if l.photo.img != nil {
		l.photo.img.Deallocate()
	}
	l.photo = photograph{src: img, version: l.photo.version + 1}
	return l
}

// photoOf is the photograph on the GPU for the albedo s, at its pixels or the photograph's own
// where it has fewer, resampled as it is first asked for; nil without one. The picture is let go
// once its pixels are written: the albedo's size never changes after.
func (l *Painter) photoOf(s *groundSheet) *render.Image {
	ph := &l.photo
	if ph.src == nil {
		return ph.img
	}
	b := ph.src.Bounds()
	w, h := min(b.Dx(), int(l.sq.Cols)*s.px), min(b.Dy(), int(l.sq.Rows)*s.px)
	px := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(px, px.Bounds(), ph.src, b, xdraw.Src, nil)
	ph.img, ph.src = render.NewImage(w, h), nil
	ph.img.WritePixels(px.Pix)
	return ph.img
}

// most pixels a side a photograph is laid at under a level's meshes, as many as a GPU's images
// are sure to hold
const photoMost = 8192

// Photo is the photograph on the GPU at its own pixels, no more than photoMost a side, for a
// level's meshes, which bake no albedo; nil without one. The picture is let go once its pixels
// are written.
func (l *Painter) Photo() *render.Image {
	ph := &l.photo
	if ph.src == nil {
		return ph.img
	}
	b := ph.src.Bounds()
	f := min(1, float64(photoMost)/float64(max(b.Dx(), b.Dy())))
	w, h := max(int(float64(b.Dx())*f), 1), max(int(float64(b.Dy())*f), 1)
	px := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(px, px.Bounds(), ph.src, b, xdraw.Src, nil)
	ph.img, ph.src = render.NewImage(w, h), nil
	ph.img.WritePixels(px.Pix)
	return ph.img
}

package light

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/world"
	"github.com/kjkrol/gram/render"
)

// Shape is which of the plugin's Shapes a Baked shadow is cast by; none, its entity's box.
type Shape uint16

// Shapes are the shapes baked shadows are cast by, by name (Plugin.Shapes): a model's triangles
// in place of the box round it.
type Shapes struct {
	names map[string]Shape
	of    []shape
}

// a shape as the ground bakes its shadow, how far off its middle it reaches and how tall it is
type shape struct {
	cast       *render.Shape
	wide, tall float32
}

// Define registers the shape name of the triangles corners: x, y and how high over its foot a
// corner, three corners a triangle, in world units (model.Mesh.Corners).
func (s *Shapes) Define(name string, corners []float32) {
	if _, ok := s.names[name]; ok {
		panic(fmt.Sprintf("light: the shape %q is defined twice", name))
	}
	if len(corners) == 0 || len(corners)%9 != 0 {
		panic(fmt.Sprintf("light: the shape %q has %d numbers, not nine a triangle", name,
			len(corners)))
	}
	sh := shape{cast: &render.Shape{Corners: corners}}
	for i := 0; i < len(corners); i += 3 {
		sh.wide = max(sh.wide, f32.Hypot(corners[i], corners[i+1]))
		sh.tall = max(sh.tall, corners[i+2])
	}
	if s.names == nil {
		s.names = map[string]Shape{}
	}
	s.of = append(s.of, sh)
	s.names[name] = Shape(len(s.of))
}

// Named is the shape Define registered as name, for a kind's Shadow.
func (s *Shapes) Named(name string) Shape {
	sh, ok := s.names[name]
	if !ok {
		panic(fmt.Sprintf("light: no shape %q is defined (Shapes.Define)", name))
	}
	return sh
}

// block is shape sh stood with its foot at bottom round mid, turned as what is headed dir is
func (s *Shapes) block(sh Shape, mid, dir geom.Vec, bottom float32) (render.Block, bool) {
	if sh == 0 || int(sh) > len(s.of) {
		return render.Block{}, false
	}
	of := &s.of[sh-1]
	sin, cos := f32.Sincos(world.TurnOf(dir, mid))
	return render.Block{
		X:      mid.X,
		Y:      mid.Y,
		UX:     cos,
		UY:     sin,
		Along:  of.wide,
		Wide:   of.wide,
		Bottom: bottom,
		Top:    bottom + of.tall,
		Shape:  of.cast,
	}, true
}

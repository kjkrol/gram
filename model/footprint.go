package model

import "math"

// FootSides is how many sides a Footprint has at the most.
const FootSides = 8

// Footprint is the mesh's outline seen from above: the corners of the shape of FootSides sides
// holding it, round from x towards y, those lying together told once.
func (m Mesh) Footprint() [][2]float32 {
	if len(m.mesh.Vertices) == 0 {
		return nil
	}
	return outline(func(x, y float64) float64 {
		most := math.Inf(-1)
		for _, v := range m.mesh.Vertices {
			most = max(most, float64(v.At[0])*x+float64(v.At[1])*y)
		}
		return most
	})
}

// FootprintUnder is the Footprint of what of the mesh lies no higher than high over its foot:
// what a walker meets of a mill under its sails. Nil where nothing does.
func (m Mesh) FootprintUnder(high float32) [][2]float32 {
	some := false
	for _, v := range m.mesh.Vertices {
		some = some || v.At[2] <= high
	}
	if !some {
		return nil
	}
	return outline(func(x, y float64) float64 {
		most := math.Inf(-1)
		for _, v := range m.mesh.Vertices {
			if v.At[2] <= high {
				most = max(most, float64(v.At[0])*x+float64(v.At[1])*y)
			}
		}
		return most
	})
}

// Footprint is the body's outline seen from above, as a mesh's (Mesh.Footprint).
func (b Body) Footprint() [][2]float32 {
	if len(b.Parts) == 0 {
		return nil
	}
	return outline(func(x, y float64) float64 {
		most := math.Inf(-1)
		for _, p := range b.Parts {
			_, to := p.Reach([3]float64{x, y, 0})
			most = max(most, to)
		}
		return most
	})
}

// outline is the corners of the shape whose sides lie reach off the origin the way they face, a
// side every one of FootSides shares of a turn
func outline(reach func(x, y float64) float64) [][2]float32 {
	var way [FootSides][2]float64
	var off [FootSides]float64
	for k := range way {
		a := 2 * math.Pi * float64(k) / FootSides
		way[k] = [2]float64{math.Cos(a), math.Sin(a)}
		off[k] = reach(way[k][0], way[k][1])
	}
	out := make([][2]float32, 0, FootSides)
	together := func(a, b [2]float32) bool {
		return math.Hypot(float64(a[0]-b[0]), float64(a[1]-b[1])) < 1e-4
	}
	for k := range way {
		// where a side meets the next
		n, m := way[k], way[(k+1)%FootSides]
		det := n[0]*m[1] - n[1]*m[0]
		at := [2]float32{
			float32((off[k]*m[1] - off[(k+1)%FootSides]*n[1]) / det),
			float32((n[0]*off[(k+1)%FootSides] - m[0]*off[k]) / det),
		}
		if len(out) > 0 && together(out[len(out)-1], at) {
			continue
		}
		out = append(out, at)
	}
	if len(out) > 1 && together(out[0], out[len(out)-1]) {
		out = out[:len(out)-1]
	}
	return out
}

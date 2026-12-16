package gltf

import (
	"errors"
	"math"
)

// mat4 is a node's place, its columns one after another as the file keeps them
type mat4 [16]float64

func identity() mat4 { return mat4{0: 1, 5: 1, 10: 1, 15: 1} }

func (m mat4) mul(n mat4) mat4 {
	var out mat4
	for c := range 4 {
		for r := range 4 {
			for k := range 4 {
				out[4*c+r] += m[4*k+r] * n[4*c+k]
			}
		}
	}
	return out
}

func (m mat4) point(p [3]float32) [3]float32 {
	var out [3]float32
	for r := range 3 {
		out[r] = float32(m[r]*float64(p[0]) + m[4+r]*float64(p[1]) + m[8+r]*float64(p[2]) +
			m[12+r])
	}
	return out
}

// mat3 turns the ways out of a surface, rows by columns
type mat3 [3][3]float64

// normal is what turns a way out of a surface as m places the surface: the cofactors of its
// turning and stretching, which keep it square to a surface stretched unevenly, the other way
// round where m mirrors
func (m mat4) normal() mat3 {
	a := func(r, c int) float64 { return m[4*c+r] }
	var out mat3
	for r := range 3 {
		for c := range 3 {
			r1, r2, c1, c2 := (r+1)%3, (r+2)%3, (c+1)%3, (c+2)%3
			out[r][c] = a(r1, c1)*a(r2, c2) - a(r1, c2)*a(r2, c1)
		}
	}
	if det := a(0, 0)*out[0][0] + a(0, 1)*out[0][1] + a(0, 2)*out[0][2]; det < 0 {
		for r := range 3 {
			for c := range 3 {
				out[r][c] = -out[r][c]
			}
		}
	}
	return out
}

func (m mat3) turn(v [3]float32) [3]float32 {
	var out [3]float32
	for r := range 3 {
		out[r] = float32(m[r][0]*float64(v[0]) + m[r][1]*float64(v[1]) + m[r][2]*float64(v[2]))
	}
	return out
}

// matrix is the node's own place: its matrix, or what it is moved by, turned by and
// stretched by
func (n node) matrix() (mat4, error) {
	if len(n.Matrix) == 16 {
		return mat4(n.Matrix), nil
	}
	if len(n.Matrix) != 0 {
		return mat4{}, errors.New("a matrix of other than 16 numbers")
	}
	return placed(n.parts()), nil
}

// parts are what the node is moved by, turned by and stretched by
func (n node) parts() (t [3]float64, q [4]float64, s [3]float64) {
	q, s = [4]float64{0, 0, 0, 1}, [3]float64{1, 1, 1}
	if len(n.Translation) == 3 {
		t = [3]float64(n.Translation)
	}
	if len(n.Rotation) == 4 {
		q = [4]float64(n.Rotation)
	}
	if len(n.Scale) == 3 {
		s = [3]float64(n.Scale)
	}
	return t, q, s
}

// placed is the place of what is stretched by s, turned by q and moved by t
func placed(t [3]float64, q [4]float64, s [3]float64) mat4 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	return mat4{
		(1 - 2*(y*y+z*z)) * s[0], 2 * (x*y + z*w) * s[0], 2 * (x*z - y*w) * s[0], 0,
		2 * (x*y - z*w) * s[1], (1 - 2*(x*x+z*z)) * s[1], 2 * (y*z + x*w) * s[1], 0,
		2 * (x*z + y*w) * s[2], 2 * (y*z - x*w) * s[2], (1 - 2*(x*x+y*y)) * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}

func sub(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b [3]float32) [3]float32 {
	return [3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(v [3]float32) [3]float32 {
	long := math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]))
	if long == 0 {
		return [3]float32{0, 1, 0}
	}
	return [3]float32{float32(float64(v[0]) / long), float32(float64(v[1]) / long),
		float32(float64(v[2]) / long)}
}

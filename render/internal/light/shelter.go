package light

import (
	"encoding/binary"
	"math"
)

// Shelter is a roof over part of the world: its floor's height, what of the sky's light gets
// under it, Sky of the sky's and Bounce of the distant light's thrown round from where it falls
// in, and its own Lamp, burning as the sky's light goes or ByDay too: hung at LampAt, LampOver
// above the floor, or nowhere (LampOver 0), its light even. The distant light gets in by its
// Openings alone, MaxOpenings of them at the most.
type Shelter struct {
	Floor       float32
	Sky, Bounce float32
	Lamp        Light
	ByDay       bool
	LampAt      [2]float32
	LampOver    float32
	Openings    []Opening
}

// Burns is how much the shelter's own lamp burns in an ambient light: as the sky's light goes,
// as a lit window does, or wholly ByDay (light.wgsl's shelterBurns).
func (s Shelter) Burns(ambience Light) float32 {
	if s.ByDay {
		return 1
	}
	luma := 0.3*ambience[0] + 0.59*ambience[1] + 0.11*ambience[2]
	t := min(max((luma-0.08)/(0.2-0.08), 0), 1)
	return 1 - t*t*(3-2*t)
}

// Opening is where a shelter's wall lets the distant light in: the stretch of its line from A to
// B, from Bottom to Top over the shelter's floor.
type Opening struct {
	A, B        [2]float32
	Bottom, Top float32
}

// MaxOpenings is how many of a shelter's openings let the distant light in.
const MaxOpenings = 32

// ShelterTexels is how many texels a shelter's row of the frame's Shelters image holds: its
// floor, its shares, its lamp, by day, how many openings, where its lamp hangs, then six an
// opening.
const ShelterTexels = shelterHead + 6*MaxOpenings

// ShelterColumn is how many shelters' rows a column of the image holds under the lamps, the next
// shelter's row the first of the column beside it: the image no taller than 8192 texels
// (light.wgsl's shelterColumn).
const ShelterColumn = 8192 - GridHigh

// MaxShelters is how many shelters a frame's image holds at the most, as many as the float of a
// thing's Taking names exactly (light.wgsl's shelterOf).
const MaxShelters = 32767

// ShelterColumns is how many columns of rows n shelters take.
func ShelterColumns(n int) int { return (n + ShelterColumn - 1) / ShelterColumn }

// ShelterWide is how many texels wide the image of the lamps and of n shelters' rows is.
func ShelterWide(n int) int { return max(GridWide, ShelterColumns(n)*ShelterTexels) }

// ShelterHigh is how many texels high the image of the lamps and of n shelters' rows is.
func ShelterHigh(n int) int { return GridHigh + min(n, ShelterColumn) }

const shelterHead = 12

// ShelterRows appends to dst the shelters' rows of the frame's Shelters image, a float32 a texel
// in its four bytes (light.wgsl's shelterFloat).
func ShelterRows(dst []byte, shelters []Shelter) []byte {
	for _, s := range shelters {
		row := len(dst)
		dst = append(dst, make([]byte, 4*ShelterTexels)...)
		put := func(texel int, v float32) {
			binary.LittleEndian.PutUint32(dst[row+4*texel:], math.Float32bits(v))
		}
		byDay := float32(0)
		if s.ByDay {
			byDay = 1
		}
		n := min(len(s.Openings), MaxOpenings)
		for k, v := range [shelterHead]float32{s.Floor, s.Sky, s.Bounce, s.Lamp[0], s.Lamp[1],
			s.Lamp[2], byDay, float32(n), s.LampAt[0], s.LampAt[1], s.LampOver} {
			put(k, v)
		}
		for k, o := range s.Openings[:n] {
			for j, v := range [6]float32{o.A[0], o.A[1], o.B[0], o.B[1], o.Bottom, o.Top} {
				put(shelterHead+6*k+j, v)
			}
		}
	}
	return dst
}

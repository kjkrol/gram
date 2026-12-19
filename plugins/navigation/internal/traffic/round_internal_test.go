package traffic

import (
	"testing"

	"github.com/kjkrol/aabbworld/collide"
	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/aabbworld/plane"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/collision"
	"github.com/kjkrol/gram/plugins/navigation/internal/bodies"
	"github.com/kjkrol/gram/plugins/world"
)

// three houses of a cell of Madeira's, a unit between two of them: the place where its walk goes
// into the next cell lies by the third, as near as a body's middle keeps off it, and moves with
// the unit; the way round goes past the same corner wherever that place lies
func TestAWalksPlaceAtTheMarginOfAHouseLeadsTheSameWayRoundOnEitherSideOfIt(t *testing.T) {
	v := geom.NewVec
	houses := [][]geom.Vec{
		{v(22.33, 7.12), v(25.55, 1.97), v(32.34, 6.21), v(29.11, 11.37)},
		{v(22.31, 17.27), v(26.05, 12.47), v(32.36, 17.40), v(28.61, 22.19)},
		{v(29.36, 28.56), v(34.17, 20.24), v(42.48, 25.04), v(46.64, 27.44), v(41.83, 35.76),
			v(34.18, 37.06), v(32.06, 35.83)},
	}
	s := standing(houses)
	have, end := v(33.1, 17.8), v(6, 28)
	m := memberAt(have)
	var first geom.Vec
	// across the margin of the first house, outside the house itself
	for y := float32(9); y <= 9.8; y += 0.1 {
		bent := s.round(&m, have, []geom.Vec{v(24.7, y), end})
		if y == 9 {
			first = bent[0]
			continue
		}
		if d := bent[0].Sub(first); f32.Hypot(d.X, d.Y) > 1 {
			t.Errorf("the walk's place at (24.7, %.1f) led round by %v, from (24.7, 9) by %v", y,
				bent[0], first)
		}
	}
}

// houses of a cell of Madeira's, two of them nearer each other than a body is wide: a unit by a
// corner of one going past the other is led round the other's far side, never between them
func TestAWayRoundAHouseGoesByNoCornerWithinAnother(t *testing.T) {
	v := geom.NewVec
	houses := [][]geom.Vec{
		{v(26.67, 24.79), v(32.31, 17.02), v(39.82, 20.70), v(40.99, 21.55), v(42.67, 24.55),
			v(37.02, 32.31), v(31.26, 28.13)},
		{v(13.83, 18.47), v(25.11, 2.94), v(34.17, 9.53), v(33.24, 15.17), v(31.73, 17.24),
			v(22.89, 25.06)},
		{v(16.02, 35.87), v(21.25, 27.82), v(28.94, 31.10), v(30.15, 31.89), v(31.98, 34.79),
			v(26.75, 42.84)},
		{v(48.02, 14.54), v(53.25, 6.49), v(60.94, 9.77), v(62.15, 10.55), v(63.98, 13.46),
			v(58.75, 21.51)},
		{v(59.26, 27.68), v(62.27, 19.88), v(63.01, 18.64), v(65.85, 16.71), v(74.08, 21.65),
			v(67.49, 32.62), v(63.37, 30.15)},
		{v(37.77, 5.96), v(41.19, -1.68), v(41.99, -2.88), v(44.93, -4.66), v(52.89, 0.71),
			v(48.91, 6.61), v(45.73, 11.32)},
	}
	s := standing(houses)
	have := v(21.5, 25.06)
	m := memberAt(have)
	bent := s.round(&m, have, []geom.Vec{v(56, 14), v(88, 14)})
	if k := s.rounds.held(bent[0]); k >= 0 {
		t.Errorf("led round by %v, within house %d", bent[0], k)
	}
}

// houses of a cell of Madeira's, a unit pressed against one of them, its way on past another: it
// leaves by no way through the one it stands against
func TestAWayRoundAHouseLeavesThroughNoneAUnitStandsAgainst(t *testing.T) {
	v := geom.NewVec
	houses := [][]geom.Vec{
		{v(26.28, -3.75), v(29.27, -9.15), v(33.26, -16.34), v(43.06, -10.92), v(43.62, -7.18),
			v(40.21, -1.03), v(36.07, 1.68), v(30.53, -1.39)},
		{v(5.33, -7.35), v(11.11, -15.02), v(18.56, -11.21), v(19.71, -10.34), v(21.33, -7.31),
			v(15.56, 0.35), v(9.87, -3.93)},
		{v(26.67, 24.79), v(32.31, 17.02), v(39.82, 20.70), v(40.99, 21.55), v(42.67, 24.55),
			v(37.02, 32.31), v(31.26, 28.13)},
		{v(13.83, 18.47), v(25.11, 2.94), v(34.17, 9.53), v(33.24, 15.17), v(31.73, 17.24),
			v(22.89, 25.06)},
		{v(37.77, 5.96), v(41.19, -1.68), v(41.99, -2.88), v(44.93, -4.66), v(52.89, 0.71),
			v(48.91, 6.61), v(45.73, 11.32)},
		{v(16.02, 35.87), v(21.25, 27.82), v(28.94, 31.10), v(30.15, 31.89), v(31.98, 34.79),
			v(26.75, 42.84)},
		{v(26.09, 42.08), v(27.39, 40.01), v(34.41, 37.35), v(42.55, 42.44), v(40.01, 46.51),
			v(37.47, 50.58), v(34.92, 54.65), v(26.78, 49.56)},
	}
	s := standing(houses)
	have := v(33.7, 8.6)
	m := memberAt(have)
	bent := s.round(&m, have, []geom.Vec{v(24, 46), v(-15.68, 76.08)})
	for i, h := range houses {
		if through(have, bent[0], h) {
			t.Errorf("led round by %v, through house %d", bent[0], i)
		}
	}
}

// a house of Madeira's of more corners than a ring keeps, some of them in a line, where the island
// lies: a unit walking past it is led round it
func TestAHouseOfManyCornersIsLedRound(t *testing.T) {
	v := geom.NewVec
	house := []geom.Vec{v(11877.83, 8150.19), v(11882.48, 8145.03), v(11883.65, 8144.18),
		v(11886.89, 8143.61), v(11893.57, 8152.81), v(11898.17, 8159.14), v(11892.17, 8163.51),
		v(11889.11, 8165.72), v(11882.43, 8156.52)}
	s := standing([][]geom.Vec{house})
	have := v(11880, 8170)
	m := memberAt(have)
	if bent := s.round(&m, have, []geom.Vec{v(11896, 8140), v(11900, 8130)}); through(have,
		bent[0], house) {
		t.Errorf("led straight through the house by %v", bent)
	}
}

// standing is a System leading its units round houses, each the ring of its corners
func standing(houses [][]geom.Vec) *System {
	s := &System{}
	s.WithStanding(func(_ world.Layers, _ collision.Band, _ geom.AABB,
		each func(sides []collide.FieldWall) bool) {
		for _, h := range houses {
			sides := make([]collide.FieldWall, len(h))
			for i, a := range h {
				sides[i] = collide.FieldWall{A: a, B: h[(i+1)%len(h)]}
			}
			each(sides)
		}
	})
	s.rounds.gate, s.rounds.gateAt = -1, -1
	return s
}

// memberAt is a unit a world unit wide standing at have
func memberAt(have geom.Vec) bodies.Member {
	m := bodies.Member{}
	m.Pos.AABB = plane.NewAABB(geom.NewVec(have.X-0.5, have.Y-0.5), 1, 1)
	return m
}

package cell

// Way is what runs across a cell over its ground, a band Width wide from the cell's middle out
// towards each neighbour its Links name; its Kind decides who may cross and what it costs. The
// zero Way is none.
type Way struct {
	Kind  Kind
	Width float32
	Links Links
	Fade  float32 // how far it has faded out across the cell, 0 to 1 gone
	Mix   float32 // how far its look has turned into another's, 0 to 1
}

// Links is which ways a Way runs on out of its cell: bit i towards its i-th neighbour, the
// grid's Toward.
type Links uint32

// Has reports whether the way runs out towards neighbour i.
func (l Links) Has(i int) bool { return uint(i) < 32 && l&(1<<i) != 0 }

// Runs reports whether anything runs across the cell.
func (w Way) Runs() bool { return w.Width > 0 }

// Over is ground as whoever crosses the cell meets it: who may, the pace and the grading from the
// Way's kind, the rest from the ground.
func (w Way) Over(ground Kind) Kind {
	if !w.Runs() {
		return ground
	}
	ground.Allows, ground.Pace, ground.Paces = w.Kind.Allows, w.Kind.Pace, w.Kind.Paces
	ground.Graded = w.Kind.Graded
	return ground
}

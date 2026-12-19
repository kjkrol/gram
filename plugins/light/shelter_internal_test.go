package light

import (
	"testing"

	"github.com/kjkrol/gram/render"
	"github.com/kjkrol/uid"
)

func TestShelters_PastAsManyAsAFrameHoldsOneIsRefusedAndWhatIsUnderItLitAsTheOpen(t *testing.T) {
	var s shelters
	for id := range uid.UID64(render.MaxShelters) {
		if k, ok := s.place(id); !ok || int(k) != int(id) {
			t.Fatalf("the shelter %d placed at %d (%v), want at %d", id, k, ok, id)
		}
	}
	past := uid.UID64(render.MaxShelters)
	if k, ok := s.place(past); ok || s.held(past) != 0 || !s.full {
		t.Fatalf("one past the most placed at %d (%v), held %d; want refused, lit as the open",
			k, ok, s.held(past))
	}
	if s.held(0) != 1 {
		t.Errorf("the first held as %d, want its place and one more", s.held(0))
	}
	delete(s.at, 7)
	s.free = append(s.free, 7)
	if k, ok := s.place(past); !ok || k != 7 {
		t.Errorf("a place let go, the one past placed at %d (%v), want at the one let go", k, ok)
	}
}

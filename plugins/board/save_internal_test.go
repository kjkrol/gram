package board

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/kjkrol/gram/plugins/board/grid"
)

func TestTheGeometryOfASaveIsTheNumberOfItsCellsAlone(t *testing.T) {
	g := &geometry{&Plugin{board: &board{Grid: grid.DefaultGrids{}.Square(4, 4, 32)}}}
	now, err := g.GobEncode()
	if err != nil {
		t.Fatal(err)
	}
	if err := g.GobDecode(now); err != nil {
		t.Errorf("a save of this build refused: %v", err)
	}
	// a number told after the cells' (the links' width, 32) is left unread
	if err := g.GobDecode(binary.AppendUvarint(now, 32)); err != nil {
		t.Errorf("a save telling the width of the links refused: %v", err)
	}
	if err := g.GobDecode(nil); err == nil || !strings.Contains(err.Error(), "no number") {
		t.Errorf("a save telling no number of its cells read: %v", err)
	}
}

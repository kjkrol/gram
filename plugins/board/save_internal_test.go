package board

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/kjkrol/gram/plugins/board/grid"
)

func TestASaveOfNarrowerLinksIsRefusedAsItIsRead(t *testing.T) {
	g := &geometry{&Plugin{board: &board{Grid: grid.DefaultGrids{}.Square(4, 4, 32)}}}
	now, err := g.GobEncode()
	if err != nil {
		t.Fatal(err)
	}
	if err := g.GobDecode(now); err != nil {
		t.Errorf("a save of this build refused: %v", err)
	}
	// a save of 8-bit links tells the number of its cells alone
	before := binary.AppendUvarint(nil, 0)
	if err := g.GobDecode(before); err == nil || !strings.Contains(err.Error(), "8 bits") {
		t.Errorf("a save of 8-bit links read: %v", err)
	}
}

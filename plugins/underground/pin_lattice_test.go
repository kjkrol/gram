package underground_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// latticeTubes are the levels of the massif whose stretches the lattice pins: a tunnel under the
// ridge, one turning twice, one into a chamber, a chamber alone
var latticeTubes = [][]string{
	{"{kind: tunnel, from: [2, 3], to: [7, 3]}"},
	{"{kind: tunnel, from: [2, 1], to: [7, 4], via: [[5, 1], [5, 4]]}"},
	{
		"{kind: tunnel, from: [2, 3], to: [4, 3]}",
		"{kind: cave, from: [4, 2], to: [5, 4], depth: 20}",
	},
	{"{kind: cave, from: [3, 2], to: [5, 4], depth: 20}"},
}

func TestStretches_OfALatticeStayAsTheyWere(t *testing.T) {
	var got strings.Builder
	for _, entities := range latticeTubes {
		d := newMassif(t)
		if err := d.lay(level(entities...)); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&got, "# %s\n", strings.Join(entities, " "))
		for _, s := range d.under.Stretches() {
			fmt.Fprintln(&got, s)
		}
	}
	want, err := os.ReadFile(filepath.Join("testdata", "lattice-stretches.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("the lattice's stretches changed:\n%s\nwant\n%s", got.String(), want)
	}
}

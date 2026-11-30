package mapfile_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func TestATilesLinesAreReadAsTheyWereKept(t *testing.T) {
	_, _, dir := cut(t)
	kept := []mapfile.LinePiece{
		{From: geom.NewVec(130.5, 4.25), To: geom.NewVec(190.125, 60), Heights: [2]float32{
			12.3, 14.05}, Half: 3.5, Rank: 3, Kind: 1},
		{From: geom.NewVec(190.125, 60), To: geom.NewVec(250, 61.5), Heights: [2]float32{
			14.05, -0.5}, Half: 2.75, Rank: 1, Under: true, Kind: 1, Along: 1234.25},
		{From: geom.NewVec(140, 200), To: geom.NewVec(141, 230), Half: 0.75, Rank: 2,
			Water: true, Kind: 15},
	}
	if err := mapfile.KeepLines(dir, 0, 1, 0, kept); err != nil {
		t.Fatal(err)
	}
	if err := mapfile.KeepLined(dir, "level.yaml"); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := l.LinesKept(); !ok || err != nil {
		t.Fatalf("the manifest says no lines: %v", err)
	}
	read, err := l.LinesOf(0, 1, 0)
	if err != nil || len(read) != len(kept) {
		t.Fatalf("the tile's lines read as %v: %v", read, err)
	}
	if none, err := l.LinesOf(0, 0, 0); none != nil || err != nil {
		t.Errorf("a tile keeping none read as %v, %v", none, err)
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1.0/256 }
	for i, w := range kept {
		r := read[i]
		if !near(r.From.X, w.From.X) || !near(r.From.Y, w.From.Y) || !near(r.To.X, w.To.X) ||
			!near(r.To.Y, w.To.Y) || !near(r.Heights[0], w.Heights[0]) ||
			!near(r.Heights[1], w.Heights[1]) || !near(r.Half, w.Half) || r.Rank != w.Rank ||
			r.Water != w.Water || r.Under != w.Under || r.Kind != w.Kind || r.Along != w.Along {
			t.Errorf("the line %d read as %+v, kept as %+v", i, r, w)
		}
	}
	file := filepath.Join(dir, "0", "1_0", "lines.bin")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, 5, 9, len(raw) - 3} {
		bad := append([]byte(nil), raw...)
		bad[at] ^= 0x5a
		if err := os.WriteFile(file, bad, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := l.LinesOf(0, 1, 0); err == nil && len(got) == len(kept) &&
			got[2] == read[2] {
			t.Errorf("the byte %d changed, the lines read as kept", at)
		}
	}
	if err := mapfile.KeepLines(dir, 0, 1, 0, nil); err != nil {
		t.Fatal(err)
	}
	if none, err := l.LinesOf(0, 1, 0); none != nil || err != nil {
		t.Errorf("a tile told to keep none read as %v, %v", none, err)
	}
}

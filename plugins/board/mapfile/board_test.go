package mapfile_test

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

const rules = 7

// aBoard is a board over the level in testdata cut in tiles of 128 m: a lane's cell across the
// seam at x 128 with its line, a verge's in one tile, a road told plainly over three, and a
// mask from one tile into the next
func aBoard() *mapfile.Board {
	inf := float32(math.Inf(1))
	return &mapfile.Board{
		Rules: rules,
		Points: []mapfile.BoardPoint{
			{At: geom.NewVec(100, 50), Height: 3.25, Keep: 1, Group: 1},
			{At: geom.NewVec(128, 50), Height: 3.5, Keep: 1, Step: 2, Group: 1},
			{At: geom.NewVec(150, 50), Height: 3.75, Keep: 1, Group: 1},
			{At: geom.NewVec(140, 60), Height: 3.75, Keep: 0.25, Drawn: true, Group: 1},
			{At: geom.NewVec(300, 300), Height: -1, Keep: 1, Group: 2, Kind: 2},
			{At: geom.NewVec(301, 301), Height: -1, Keep: 1, Drawn: true, Kind: 6},
		},
		Plain: []mapfile.BoardPoint{
			{At: geom.NewVec(10, 200), Keep: inf, From: 1.5, Drawn: true},
			{At: geom.NewVec(200, 200), Keep: inf, From: 1.5, Drawn: true},
			{At: geom.NewVec(380, 200), Keep: inf, From: 1.5, Drawn: true},
		},
		Masks: [][]geom.Vec{
			{geom.NewVec(90, 40), geom.NewVec(160, 40), geom.NewVec(160, 60),
				geom.NewVec(90, 60)},
			{geom.NewVec(290, 290), geom.NewVec(310, 290), geom.NewVec(300, 310)},
		},
		Cells: []mapfile.BoardCell{
			{Group: 1, Stretch: 4, Strip: 1, Junction: -1, Piece: 0,
				Way: []geom.Vec{geom.NewVec(100, 50), geom.NewVec(150, 50.5)}},
			{Group: 2, Kind: 2, Stretch: 9, Strip: 3, Junction: -1, Piece: 1},
		},
	}
}

func boarded(t *testing.T) (*mapfile.File, string) {
	t.Helper()
	_, _, dir := cut(t)
	if err := mapfile.CutBoard(dir, "level.yaml", aBoard()); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return l, dir
}

func TestABoardKeptInTilesIsReadAsItWasLaid(t *testing.T) {
	l, _ := boarded(t)
	if ok, err := l.Boarded(rules); !ok || err != nil {
		t.Fatalf("the level carries a board: %v, %v", ok, err)
	}
	b, err := l.BoardWithin(everywhere(), rules)
	if err != nil {
		t.Fatal(err)
	}
	want := aBoard()
	byPlace := func(ps []mapfile.BoardPoint) []mapfile.BoardPoint {
		ps = slices.Clone(ps)
		slices.SortFunc(ps, func(a, b mapfile.BoardPoint) int {
			return int(a.At.X-b.At.X)*1000 + int(a.At.Y-b.At.Y)
		})
		return ps
	}
	if !reflect.DeepEqual(byPlace(b.Points), byPlace(want.Points)) ||
		!reflect.DeepEqual(byPlace(b.Plain), byPlace(want.Plain)) {
		t.Errorf("the points read %v and %v, laid %v and %v", b.Points, b.Plain, want.Points,
			want.Plain)
	}
	if !reflect.DeepEqual(b.Masks, want.Masks) || !reflect.DeepEqual(b.Cells, want.Cells) {
		t.Errorf("the masks and cells read %v %v, laid %v %v", b.Masks, b.Cells, want.Masks,
			want.Cells)
	}
	if b.Rules != rules {
		t.Errorf("a board of the rules %d read, laid by %d", b.Rules, rules)
	}
}

func TestATilesBoardIsWhatLiesInItsSquare(t *testing.T) {
	l, _ := boarded(t)
	for _, tc := range []struct {
		from, to      geom.Vec
		points, plain int
		masks         int
		cells         []uint32
	}{
		// the square of the first tile, its edges shared with the next ones
		{geom.NewVec(0, 0), geom.NewVec(128, 128), 1, 0, 1, []uint32{1}},
		// a point on the seam lies in the tile past it, with its group the same
		{geom.NewVec(128, 0), geom.NewVec(256, 128), 3, 0, 1, []uint32{1}},
		{geom.NewVec(256, 256), geom.NewVec(384, 384), 2, 0, 1, []uint32{2}},
		{geom.NewVec(0, 128), geom.NewVec(384, 256), 0, 3, 0, nil},
	} {
		b, err := l.BoardWithin(geom.NewAABB(tc.from, tc.to), rules)
		if err != nil {
			t.Fatal(err)
		}
		var cells []uint32
		for _, c := range b.Cells {
			cells = append(cells, c.Group)
		}
		if len(b.Points) != tc.points || len(b.Plain) != tc.plain || len(b.Masks) != tc.masks ||
			!slices.Equal(cells, tc.cells) {
			t.Errorf("from %v to %v: %d points, %d plain, %d masks, cells %v; want %d, %d, %d, %v",
				tc.from, tc.to, len(b.Points), len(b.Plain), len(b.Masks), cells, tc.points,
				tc.plain, tc.masks, tc.cells)
		}
	}
}

func TestABoardOfOtherRulesOrNoneIsRefused(t *testing.T) {
	l, dir := boarded(t)
	if _, err := l.Boarded(rules + 1); err == nil ||
		!strings.Contains(err.Error(), "laid by the rules of version 7") {
		t.Errorf("a board of other rules: %v", err)
	}
	if _, err := l.BoardWithin(everywhere(), rules+1); err == nil {
		t.Errorf("a board of other rules read")
	}
	_, none, _ := cut(t)
	if ok, err := none.Boarded(rules); ok || err != nil {
		t.Errorf("a level of no board carries one: %v, %v", ok, err)
	}
	if _, err := none.BoardWithin(everywhere(), rules); err == nil {
		t.Errorf("the board of a level of none read")
	}
	// a tile's board of other rules among the level's
	other := aBoard()
	other.Rules = rules + 1
	_, _, elsewhere := cut(t)
	if err := mapfile.CutBoard(elsewhere, "level.yaml", other); err != nil {
		t.Fatal(err)
	}
	tile := filepath.Join("0", "2_2", "board.bin")
	raw, err := os.ReadFile(filepath.Join(elsewhere, tile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, tile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BoardWithin(everywhere(), rules); err == nil ||
		!strings.Contains(err.Error(), "the rules of version 8") {
		t.Errorf("a tile of other rules: %v", err)
	}
	// the layout before, whose cells kept no line
	raw[4] = 1
	if err := os.WriteFile(filepath.Join(dir, tile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BoardWithin(everywhere(), rules); err == nil ||
		!strings.Contains(err.Error(), "format 1") {
		t.Errorf("a tile of the format before: %v", err)
	}
	// and a file of another layout
	raw[4] = 9
	if err := os.WriteFile(filepath.Join(dir, tile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BoardWithin(everywhere(), rules); err == nil ||
		!strings.Contains(err.Error(), "format 9") {
		t.Errorf("a tile of another format: %v", err)
	}
}

func TestABoardIsKeptInTilesAlone(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/level")); err != nil {
		t.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", aBoard()); err == nil {
		t.Errorf("a board kept in a level in one piece")
	}
	_, _, tiled := cut(t)
	b := aBoard()
	b.Cells = b.Cells[:1]
	if err := mapfile.CutBoard(tiled, "level.yaml", b); err == nil {
		t.Errorf("a board whose points name a group of no cell kept")
	}
}

// TestATilesBoardIsToldItsHeightsAnew tells the points of the tile at 1, 0 other heights and a
// step: the tile keeps them, its points, groups, mask and cell as they were; points told in
// another place, of another kind or fewer are refused and the tile's file left as it was, as
// are the points of a tile that keeps none.
func TestATilesBoardIsToldItsHeightsAnew(t *testing.T) {
	l, dir := boarded(t)
	tile := geom.NewAABB(geom.NewVec(128, 0), geom.NewVec(256, 128))
	was, err := l.BoardWithin(tile, rules)
	if err != nil {
		t.Fatal(err)
	}
	anew := slices.Clone(was.Points)
	for i := range anew {
		anew[i].Height, anew[i].Step, anew[i].Group = float32(10+i), uint32(i), 0
	}
	if err := mapfile.KeepBoardHeights(dir, 1, 0, rules, anew, nil); err != nil {
		t.Fatal(err)
	}
	now, err := l.BoardWithin(tile, rules)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(was.Points)
	for i := range want {
		want[i].Height, want[i].Step = float32(10+i), uint32(i)
	}
	if !reflect.DeepEqual(now.Points, want) || !reflect.DeepEqual(now.Masks, was.Masks) ||
		!reflect.DeepEqual(now.Cells, was.Cells) {
		t.Errorf("the tile told its heights anew keeps %v, %v, %v; want %v, %v, %v", now.Points,
			now.Masks, now.Cells, want, was.Masks, was.Cells)
	}
	file := filepath.Join(dir, "0", "1_0", "board.bin")
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	moved := slices.Clone(anew)
	moved[1].At.X++
	kind := slices.Clone(anew)
	kind[0].Kind = 3
	for name, points := range map[string][]mapfile.BoardPoint{"moved": moved,
		"of another kind": kind, "fewer": anew[1:]} {
		if err := mapfile.KeepBoardHeights(dir, 1, 0, rules, points, nil); err == nil {
			t.Errorf("points %s told a tile and not refused", name)
		}
		if raw, _ := os.ReadFile(file); !slices.Equal(raw, kept) {
			t.Errorf("points %s refused, and the tile's file is another", name)
		}
	}
	if err := mapfile.KeepBoardHeights(dir, 0, 2, rules, anew, nil); err == nil {
		t.Error("points told a tile that keeps none and not refused")
	}
	if err := mapfile.KeepBoardHeights(dir, 0, 2, rules, nil, nil); err != nil {
		t.Errorf("no points told a tile that keeps none: %v", err)
	}
}

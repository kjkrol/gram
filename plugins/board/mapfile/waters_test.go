package mapfile_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
)

func TestKeepWaters_WritesATilesWaterAsWatersOfReadsIt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "level.yaml"), []byte("size: [1024, 512]\n"+
		"tiles: {side: 512, margin: 0, tiers: [0]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []mapfile.Water{
		{Cell: 7, Kind: mapfile.Stream, Width: 1.5, Down: 9},
		{Cell: 9, Kind: mapfile.Stream, Width: 0, Down: mapfile.NoCell},
		{Cell: 12, Kind: mapfile.Channel, Width: 0.75, Down: 7},
	}
	if err := mapfile.KeepWaters(dir, 1, 0, want); err != nil {
		t.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.WatersOf(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
	if none, err := l.WatersOf(0, 0); err != nil || none != nil {
		t.Errorf("a tile without water reads %v, %v", none, err)
	}
}

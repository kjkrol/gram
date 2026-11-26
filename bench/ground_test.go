package bench_test

import (
	"os"
	"testing"

	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
)

// Benchmark_Ground_Sector reads the densest sector's mesh of the standard scale from the tile
// of a baked level that keeps it, into the layout the GPU takes: the stretch of Funchal in
// roads/site's testdata (© OpenStreetMap contributors, under the ODbL), cut into tiles of 256 m,
// its board kept and its ground baked.
func Benchmark_Ground_Sector(b *testing.B) {
	const side = 592
	dir := b.TempDir()
	err := mosaic.Cut(os.DirFS("../plugins/roads/site/testdata/funchal"), "level.yaml", dir,
		mosaic.Cutting{Tile: 256})
	if err != nil {
		b.Fatal(err)
	}
	m, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	if err := mapfile.CutBoard(dir, "level.yaml", m.Lay(side, side).Kept()); err != nil {
		b.Fatal(err)
	}
	baked, err := mosaic.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	err = mosaic.Bake(baked, m.Roads, side, side, dir, "level.yaml", mosaic.Baking{})
	if err != nil {
		b.Fatal(err)
	}
	l, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		b.Fatal(err)
	}
	col, row, mesh, most := 0, 0, 0, uint32(0)
	for r := range 3 {
		for c := range 3 {
			g, err := l.GroundOf(0, c, r)
			if err != nil || g == nil {
				b.Fatal(err)
			}
			for i := range g.Meshes {
				if err := g.Read(i); err != nil {
					b.Fatal(err)
				}
				if n := uint32(len(g.Meshes[i].Indices)); g.Meshes[i].Finest == 2 && n > most {
					col, row, mesh, most = c, r, i, n
				}
			}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		g, err := l.GroundOf(0, col, row)
		if err != nil {
			b.Fatal(err)
		}
		if err := g.Read(mesh); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(most/3), "triangles")
}

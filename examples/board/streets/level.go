package main

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/kjkrol/gram/model"
	"github.com/kjkrol/gram/plugins/board/grid"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic"
	"github.com/kjkrol/gram/plugins/mosaic/site"
)

// the level's source in one piece, and the board laid over its cells
var (
	//go:embed level
	levelFiles embed.FS
	//go:embed board.yaml
	boardFiles embed.FS
)

// levelDir is where the level lies baked: in the user's cache, in a folder named after what
// the level holds and the rules its roads are baked by
func levelDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write([]byte{mosaic.BandsRules})
	for _, name := range []string{"level.yaml", "heights.png", "features.geojson"} {
		data, err := levelFiles.ReadFile("level/" + name)
		if err != nil {
			return "", err
		}
		sum.Write(data)
	}
	for _, name := range []string{PierModel, RailModel, CabinModel, FarmhouseModel, TowerModel} {
		data, err := modelFiles.ReadFile("models/" + name + ".glb")
		if err != nil {
			return "", err
		}
		sum.Write(data)
	}
	return filepath.Join(cache, "gram", "board-streets-"+hex.EncodeToString(sum.Sum(nil)[:6])), nil
}

// bakedBy is how the level's ground is baked: its roads from afar too, its bridges on piers and
// between parapets of the models made for them, its houses of models a cell a room, the ground
// round its houses on terraces walled in the pavement's stone. The roads built and razed while
// the demo runs bake what they reach alike.
func bakedBy() mosaic.Baking {
	return mosaic.Baking{
		Far:  FarApart,
		Afar: func(string) bool { return true },
		Pier: modelOf(PierModel),
		Rail: modelOf(RailModel),
		Models: map[string]model.Mesh{
			CabinTag:     modelOf(CabinModel),
			FarmhouseTag: modelOf(FarmhouseModel),
			TowerTag:     modelOf(TowerModel),
		},
		Terraces: mosaic.Terraces{Face: mosaic.Pavement},
	}
}

// cells are the level's cells, read from where it lies baked by this gram's rules
func cells(dir string) (grid.Mapped, error) {
	level, err := mapfile.Load(os.DirFS(dir), "level.yaml")
	if err != nil {
		return nil, err
	}
	if _, ok, err := level.GroundKept(); err != nil || !ok {
		return nil, cmp.Or(err, errors.New("its tiles keep no ground"))
	}
	return grid.DefaultGrids{}.Mosaic(level, site.Rules)
}

// bake has the level lie baked where the demo reads it, unless it lies there already: cut into
// tiles, its board laid and kept in them, its ground baked with its roads from afar too
func bake() error {
	dir, err := levelDir()
	if err != nil {
		return err
	}
	if _, err := cells(dir); err == nil {
		return nil
	}
	start := time.Now()
	baking := dir + ".baking"
	if err := os.RemoveAll(baking); err != nil {
		return err
	}
	err = mosaic.Cut(levelFiles, "level/level.yaml", baking, mosaic.Cutting{Tile: TileSide})
	if err != nil {
		return err
	}
	worked, err := mosaic.Load(os.DirFS(baking), "level.yaml")
	if err != nil {
		return err
	}
	board := worked.Lay(WorldSide, WorldSide)
	if err := mapfile.CutBoard(baking, "level.yaml", board.Kept()); err != nil {
		return err
	}
	laid, err := mosaic.Load(os.DirFS(baking), "level.yaml")
	if err != nil {
		return err
	}
	err = mosaic.Bake(laid, worked.Roads, WorldSide, WorldSide, baking, "level.yaml", bakedBy())
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Rename(baking, dir); err != nil {
		return err
	}
	log.Printf("the level baked into %s in %v", dir, time.Since(start).Round(time.Second))
	return nil
}

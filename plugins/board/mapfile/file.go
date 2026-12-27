package mapfile

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"go.yaml.in/yaml/v3"
)

// File is a level read: its ground and what lies on it, whole or in tiles read as asked for.
type File struct {
	// Width and Height are the level's size, metres.
	Width  float32
	Height float32
	// Seed is what a reader scatters from where it must.
	Seed uint64
	// Heights is the ground's heights of a level in one piece; nil, a level in tiles or a
	// ground level at zero.
	Heights *Heights
	// Features is what lies on a level in one piece; a level in tiles gives its own by Within.
	Features []Feature
	// Sections is how a road of each highway lies across, Corner the radius the kerbs round
	// a junction's corners at.
	Sections map[string]Section
	Corner   float32
	// Sea is how deep the sea lies under the level, told to the picture alone; nil, none told.
	Sea     *Sea
	seaFile string
	parts   map[string]yaml.Node
	tiles   *tiling
}

// Section is a road across: its lanes, and a pavement and a verge either side.
type Section struct {
	Lanes int     `yaml:"lanes"`
	Lane  float32 `yaml:"lane"`
	Walk  float32 `yaml:"walk"`
	Kerb  float32 `yaml:"kerb"`
	Verge float32 `yaml:"verge"`
	// Green is how wide a strip of green lies between a kerb and its pavement, none for zero.
	Green float32 `yaml:"green"`
	// Sidewalk is where a road has its pavements when its tags say nothing, in OpenStreetMap's
	// words (both, left, right, no); unset, both where Walk is set.
	Sidewalk string `yaml:"sidewalk"`
}

type manifest struct {
	Size    [2]float32 `yaml:"size"`
	Seed    uint64     `yaml:"seed"`
	Corner  float32    `yaml:"corner"`
	Heights struct {
		File   string  `yaml:"file"`
		Pixel  float32 `yaml:"pixel"`
		Lowest float32 `yaml:"lowest"`
		Step   float32 `yaml:"step"`
	} `yaml:"heights"`
	Features string             `yaml:"features"`
	Roads    map[string]Section `yaml:"roads"`
	Sea      struct {
		File  string  `yaml:"file"`
		Pixel float32 `yaml:"pixel"`
		Step  float32 `yaml:"step"`
	} `yaml:"sea"`
	Tiles *struct {
		Side   float32 `yaml:"side"`
		Margin float32 `yaml:"margin"`
		Tiers  []int   `yaml:"tiers"`
		Board  *struct {
			Rules uint32 `yaml:"rules"`
		} `yaml:"board"`
		Ground  *groundPart  `yaml:"ground"`
		Lines   *linesPart   `yaml:"lines"`
		Storeys *storeysPart `yaml:"storeys"`
	} `yaml:"tiles"`
	Parts map[string]yaml.Node `yaml:",inline"`
}

// groundPart is what a manifest says of the ground its tiles keep
type groundPart struct {
	Format     uint32             `yaml:"format"`
	Tolerances map[string]float32 `yaml:"tolerances"`
	Afar       map[int]float32    `yaml:"afar"`
}

// linesPart is what a manifest says of the lines its overview's tiles keep
type linesPart struct {
	Format uint32 `yaml:"format"`
}

// storeysPart is what a manifest says of the storeys its overview's tiles keep: their format,
// the counts of what was found of them, by name, and whether the ground lays their tubes' floors
type storeysPart struct {
	Format uint32         `yaml:"format"`
	Told   map[string]int `yaml:"told"`
	Floors bool           `yaml:"floors"`
}

// DefaultCorner is the radius of a junction's corners where the manifest sets none.
const DefaultCorner = 8

// Load is the level whose manifest is name in fsys, the files it names beside it; of a level
// in tiles nothing but the manifest is read yet.
func Load(fsys fs.FS, name string) (*File, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("board: %s: %w", name, err)
	}
	if m.Size[0] <= 0 || m.Size[1] <= 0 {
		return nil, fmt.Errorf("board: %s: no size", name)
	}
	l := &File{
		Width:    m.Size[0],
		Height:   m.Size[1],
		Seed:     m.Seed,
		Sections: m.Roads,
		Corner:   m.Corner,
		parts:    m.Parts,
	}
	if l.Corner == 0 {
		l.Corner = DefaultCorner
	}
	dir := path.Dir(name)
	if m.Sea.File != "" {
		l.seaFile = m.Sea.File
		if l.Sea, err = readSea(fsys, path.Join(dir, m.Sea.File), m.Sea.Pixel,
			m.Sea.Step); err != nil {
			return nil, err
		}
	}
	if m.Tiles != nil {
		l.tiles, err = newTiling(fsys, dir, name, &m)
		return l, err
	}
	if m.Heights.File != "" {
		file := path.Join(dir, m.Heights.File)
		l.Heights, err = readHeights(fsys, file, m.Heights.Pixel, m.Heights.Lowest, m.Heights.Step)
		if err != nil {
			return nil, err
		}
		if !l.Heights.covers(l.Width, l.Height) {
			return nil, fmt.Errorf(
				"board: %s: %dx%d pixels of %g do not cover %gx%g",
				file, l.Heights.Columns, l.Heights.Rows, l.Heights.Pixel, l.Width, l.Height,
			)
		}
	}
	if m.Features != "" {
		file := path.Join(dir, m.Features)
		if l.Features, err = readFeatures(fsys, file, l.Height); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// Part decodes the manifest's part of a name, a reader's own, into what into points at, and
// says whether the manifest has one.
func (l *File) Part(name string, into any) (bool, error) {
	node, ok := l.parts[name]
	if !ok {
		return false, nil
	}
	if err := node.Decode(into); err != nil {
		return true, fmt.Errorf("board: the manifest's %s: %w", name, err)
	}
	return true, nil
}

// HeightStep is the metres a step of the level's heights, zero where it has none.
func (l *File) HeightStep() float32 {
	switch {
	case l.tiles != nil:
		return l.tiles.step
	case l.Heights != nil:
		return l.Heights.Step
	}
	return 0
}

// Grounded is whether the level has heights of its own.
func (l *File) Grounded() bool {
	return l.Heights != nil || l.tiles != nil && l.tiles.pixel > 0
}

// HeightAt is the ground's height at a place of the world.
func (l *File) HeightAt(x, y float32) float32 { return l.HeightAtTier(x, y, 0) }

// HeightAtTier is the ground's height at a place as a tier of the tiles has it; a level in
// one piece has one ground.
func (l *File) HeightAtTier(x, y float32, tier int) float32 {
	switch {
	case l.tiles != nil:
		return l.tiles.heightAt(x, y, tier, l.Width, l.Height)
	case l.Heights != nil:
		return l.Heights.At(x, y)
	}
	return 0
}

// Within is what lies on the level at a tier of the tiles where it may touch a box: all of a
// level in one piece, the features of the tiles the box touches of one in tiles, each whole
// one once.
func (l *File) Within(box geom.AABB, tier int) ([]Feature, error) {
	if l.tiles == nil {
		return l.Features, nil
	}
	return l.tiles.within(box, tier, l.Width, l.Height)
}

// Beside opens a file of a reader's own form a level in tiles keeps beside its manifest; an
// error matching fs.ErrNotExist where it keeps none.
func (l *File) Beside(name string) (fs.File, error) {
	if l.tiles == nil {
		return nil, fs.ErrNotExist
	}
	return l.tiles.fsys.Open(path.Join(l.tiles.dir, name))
}

// Tiled is the side of a level's tiles at their finest, and whether it is in tiles at all.
func (l *File) Tiled() (side float32, ok bool) {
	if l.tiles == nil {
		return 0, false
	}
	return l.tiles.side, true
}

// Margin is how far past its tile what a tile holds may lie, metres; an area wider than a tile
// is cut to the tile grown by it.
func (l *File) Margin() float32 {
	if l.tiles == nil {
		return 0
	}
	return l.tiles.margin
}

// Tier reports whether a level has a tier of tiles; one in one piece has the finest alone.
func (l *File) Tier(tier int) bool {
	if l.tiles == nil {
		return tier == 0
	}
	return l.tiles.has(tier)
}

// Hold says how many tiles' heights a level in tiles keeps read at the most, the longest
// unasked let go first and read again when asked; zero keeps every one.
func (l *File) Hold(tiles int) {
	if l.tiles != nil {
		l.tiles.hold(tiles)
	}
}

// Whole reads all of a level in tiles at its finest, so nothing is left to fail later.
func (l *File) Whole() error {
	if l.tiles == nil {
		return nil
	}
	all, err := l.Within(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height)), 0)
	if err != nil {
		return err
	}
	l.Features = all
	return l.tiles.heightsOf(0, l.Width, l.Height)
}

// Boarded reports whether a level's tiles carry a board, refusing one laid by rules other
// than those of the version rules.
func (l *File) Boarded(rules uint32) (bool, error) {
	if l.tiles == nil || !l.tiles.boarded {
		return false, nil
	}
	if l.tiles.rules != rules {
		return true, rulesRefused(l.tiles.rules, rules)
	}
	return true, nil
}

// GroundKept is the tolerances, by a level's name, the meshes a level's tiles keep of its
// ground were drawn at (Ground), and whether they keep any; a ground of another format is
// refused.
func (l *File) GroundKept() (map[string]float32, bool, error) {
	if l.tiles == nil || l.tiles.ground == nil {
		return nil, false, nil
	}
	switch f := l.tiles.ground.Format; {
	case f == 3:
		return nil, true, fmt.Errorf("board: the level's ground is of format 3, where this "+
			"reader reads %d: write its grounds from afar anew (gramap -afar)", groundFormat)
	case f != groundFormat:
		return nil, true, fmt.Errorf("board: the level's ground is of format %d, where this "+
			"reader reads %d: bake it anew", f, groundFormat)
	}
	return l.tiles.ground.Tolerances, true, nil
}

// AfarTiers is the tiers whose tiles keep the ground told from afar, a step each, the finest
// first: its one mesh a tile (GroundOf), drawn at L5; none where the tiles keep no ground.
func (l *File) AfarTiers() []int {
	if l.tiles == nil || l.tiles.ground == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(l.tiles.ground.Afar))
}

// AfarTolerances is how far from the map's heights each step of the ground told from afar may
// lie, world units, in the order of AfarTiers.
func (l *File) AfarTolerances() []float32 {
	var out []float32
	for _, tier := range l.AfarTiers() {
		out = append(out, l.tiles.ground.Afar[tier])
	}
	return out
}

// BoardWithin is the board the tiles a box overlaps carry, laid by the rules of the version
// rules: their points, the masks reaching them and what the points' groups are, each mask and
// group once. A level with no board is refused, as is one laid by other rules.
func (l *File) BoardWithin(box geom.AABB, rules uint32) (*Board, error) {
	ok, err := l.Boarded(rules)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("board: the level carries no board")
	}
	return l.tiles.board(box, l.Width, l.Height)
}

package mapfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"go.yaml.in/yaml/v3"
)

// clippedTag marks a piece of an area wider than a tile, cut to its tile and the margin
const clippedTag = "clipped"

// Cutting is how a level is cut into tiles.
type Cutting struct {
	// Tile is a tile's side in metres, a power of two; Margin how far past a tile a feature
	// may lie and still be the tile's.
	Tile   float32
	Margin float32
	// Overview says whether a feature of these tags, extent metres across, is drawn from far
	// off, so lies in the overview tier too, where its kind does not say: the roads, the
	// pedestrian streets, the squares and the coasts lie there always, a way to walk never.
	Overview func(tags map[string]string, extent float32) bool
}

func (c Cutting) far(f Feature, extent float32) bool {
	switch f.Kind() {
	case Roadway, Pedestrian, Square, Coast:
		return true
	case Pavement, Crossing, Steps:
		return false
	}
	return c.Overview != nil && c.Overview(f.Tags, extent)
}

// Cut writes the level whose manifest is name in fsys, one in one piece, into the folder out
// as tiles of two tiers: the level as it is and its overview.
func Cut(fsys fs.FS, name, out string, c Cutting) error {
	l, err := Load(fsys, name)
	if err != nil {
		return err
	}
	if l.tiles != nil {
		return fmt.Errorf("board: %s is in tiles already", name)
	}
	if k := math.Log2(float64(c.Tile)); c.Tile <= 0 || k != math.Trunc(k) {
		return fmt.Errorf("board: a tile's side of %g is no power of two", c.Tile)
	}
	if h := l.Heights; h != nil {
		if n := float64(c.Tile / h.Pixel); n < 1 || n != math.Trunc(n) {
			return fmt.Errorf("board: a tile of %g is no whole number of pixels of %g",
				c.Tile, h.Pixel)
		}
	}
	for i := range l.Features {
		if l.Features[i].ID == "" {
			l.Features[i].ID = fmt.Sprintf("f%d", i)
		}
	}
	t := &tiling{side: c.Tile, margin: c.Margin, tiers: []int{0, Overview}}
	for _, tier := range t.tiers {
		if err := os.MkdirAll(filepath.Join(out, fmt.Sprint(tier)), 0o755); err != nil {
			return err
		}
		cols, rows := t.across(tier, l.Width, l.Height)
		for row := range rows {
			for col := range cols {
				if err := l.cutTile(t, tileKey{tier, col, row}, out, c); err != nil {
					return err
				}
			}
		}
	}
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	text, err := tiledManifest(raw, t)
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	if l.seaFile != "" {
		sea, err := fs.ReadFile(fsys, path.Join(path.Dir(name), l.seaFile))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(l.seaFile)), sea,
			0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(out, filepath.Base(name)), text, 0o644)
}

func (l *File) cutTile(t *tiling, k tileKey, out string, c Cutting) error {
	side := t.sideOf(k.tier)
	lo := geom.NewVec(float32(k.col)*side, float32(k.row)*side)
	hi := geom.NewVec(min(lo.X+side, l.Width), min(lo.Y+side, l.Height))
	grown := geom.NewAABB(
		geom.NewVec(lo.X-t.margin, lo.Y-t.margin),
		geom.NewVec(hi.X+t.margin, hi.Y+t.margin),
	)
	var lying []Feature
	for _, f := range l.Features {
		extent := extentOf(f.Path)
		if k.tier > 0 && !c.far(f, extent) {
			continue
		}
		if piece, ok := pieceIn(f, extent, side, grown); ok {
			lying = append(lying, piece)
		}
	}
	var high *Heights
	if h := l.Heights; h != nil {
		every := 1 << k.tier
		per := int(math.Round(float64(side / h.Pixel)))
		i0, j0 := k.col*per, k.row*per
		i1, j1 := min(i0+per, h.Columns-1), min(j0+per, h.Rows-1)
		if i1-i0 >= every && j1-j0 >= every {
			high = h.cut(i0, j0, i1, j1, every)
		}
	}
	if len(lying) == 0 && (high == nil || !high.land()) {
		return nil
	}
	dir := filepath.Join(out, fmt.Sprint(k.tier), fmt.Sprintf("%d_%d", k.col, k.row))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if high != nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, high.image()); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "heights.png"), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	if len(lying) == 0 {
		return nil
	}
	return os.WriteFile(filepath.Join(dir, "features.geojson"), geoJSON(lying, l.Height), 0o644)
}

func extentOf(path []geom.Vec) float32 {
	lo, hi := path[0], path[0]
	for _, v := range path {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return max(hi.X-lo.X, hi.Y-lo.Y)
}

// pieceIn is the feature as a tile holds it, if it does: whole where it touches the tile's
// grown box, an area wider than a tile cut to that box
func pieceIn(f Feature, extent, side float32, box geom.AABB) (Feature, bool) {
	switch f.Shape {
	case Point:
		return f, inside(f.Path[0], box)
	case Line:
		for k := 1; k < len(f.Path); k++ {
			if crosses(f.Path[k-1], f.Path[k], box) {
				return f, true
			}
		}
		return f, false
	}
	if extent <= side {
		lo, hi := f.Path[0], f.Path[0]
		for _, v := range f.Path {
			lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
			hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
		}
		return f, lo.X <= box.BottomRight.X && hi.X >= box.TopLeft.X &&
			lo.Y <= box.BottomRight.Y && hi.Y >= box.TopLeft.Y
	}
	piece := Feature{ID: f.ID, Shape: Area, Tags: map[string]string{clippedTag: "true"}}
	for name, v := range f.Tags {
		piece.Tags[name] = v
	}
	if piece.Path = clip(f.Path, box); len(piece.Path) < 3 {
		return f, false
	}
	for _, hole := range f.Holes {
		if cut := clip(hole, box); len(cut) >= 3 {
			piece.Holes = append(piece.Holes, cut)
		}
	}
	return piece, true
}

func inside(v geom.Vec, box geom.AABB) bool {
	return v.X >= box.TopLeft.X && v.X <= box.BottomRight.X &&
		v.Y >= box.TopLeft.Y && v.Y <= box.BottomRight.Y
}

// crosses is whether the stretch from a to b touches the box (Liang and Barsky's)
func crosses(a, b geom.Vec, box geom.AABB) bool {
	t0, t1 := 0.0, 1.0
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	for _, e := range [4][2]float64{
		{-dx, float64(a.X - box.TopLeft.X)},
		{dx, float64(box.BottomRight.X - a.X)},
		{-dy, float64(a.Y - box.TopLeft.Y)},
		{dy, float64(box.BottomRight.Y - a.Y)},
	} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return false
			}
			continue
		}
		if r := q / p; p < 0 {
			t0 = max(t0, r)
		} else {
			t1 = min(t1, r)
		}
		if t0 > t1 {
			return false
		}
	}
	return true
}

// clip is an outline cut to a box (Sutherland and Hodgman's)
func clip(outline []geom.Vec, box geom.AABB) []geom.Vec {
	type edge struct {
		in func(geom.Vec) bool
		at func(a, b geom.Vec) geom.Vec
	}
	onX := func(x float32) func(a, b geom.Vec) geom.Vec {
		return func(a, b geom.Vec) geom.Vec {
			return geom.NewVec(x, a.Y+(b.Y-a.Y)*(x-a.X)/(b.X-a.X))
		}
	}
	onY := func(y float32) func(a, b geom.Vec) geom.Vec {
		return func(a, b geom.Vec) geom.Vec {
			return geom.NewVec(a.X+(b.X-a.X)*(y-a.Y)/(b.Y-a.Y), y)
		}
	}
	lo, hi := box.TopLeft, box.BottomRight
	out := outline
	for _, e := range []edge{
		{func(v geom.Vec) bool { return v.X >= lo.X }, onX(lo.X)},
		{func(v geom.Vec) bool { return v.X <= hi.X }, onX(hi.X)},
		{func(v geom.Vec) bool { return v.Y >= lo.Y }, onY(lo.Y)},
		{func(v geom.Vec) bool { return v.Y <= hi.Y }, onY(hi.Y)},
	} {
		in := out
		out = nil
		for k, v := range in {
			prev := in[(k+len(in)-1)%len(in)]
			switch {
			case e.in(v) && e.in(prev):
				out = append(out, v)
			case e.in(v):
				out = append(out, e.at(prev, v), v)
			case e.in(prev):
				out = append(out, e.at(prev, v))
			}
		}
		if len(out) == 0 {
			return nil
		}
	}
	return out
}

// geoJSON writes features as a collection, their places turned back north up
func geoJSON(features []Feature, height float32) []byte {
	at := func(v geom.Vec) [2]float64 {
		return [2]float64{round(v.X), round(height - v.Y)}
	}
	ring := func(path []geom.Vec, closed bool) [][2]float64 {
		out := make([][2]float64, 0, len(path)+1)
		for _, v := range path {
			out = append(out, at(v))
		}
		if closed {
			out = append(out, at(path[0]))
		}
		return out
	}
	var b bytes.Buffer
	b.WriteString("{\n\"type\": \"FeatureCollection\",\n\"features\": [\n")
	for i, f := range features {
		var kind string
		var places any
		switch f.Shape {
		case Point:
			kind, places = "Point", at(f.Path[0])
		case Line:
			kind, places = "LineString", ring(f.Path, false)
		default:
			rings := [][][2]float64{ring(f.Path, true)}
			for _, hole := range f.Holes {
				rings = append(rings, ring(hole, true))
			}
			kind, places = "Polygon", rings
		}
		line, err := json.Marshal(map[string]any{
			"type":       "Feature",
			"id":         f.ID,
			"properties": f.Tags,
			"geometry":   map[string]any{"type": kind, "coordinates": places},
		})
		if err != nil {
			panic(err)
		}
		b.Write(line)
		if i < len(features)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n}\n")
	return b.Bytes()
}

// a place to a millimetre
func round(v float32) float64 { return math.Round(float64(v)*1000) / 1000 }

// CutBoard writes a board into the level in tiles whose manifest is name in the folder dir:
// each point into the tile of the finest tier it lies in, each mask into every tile it
// reaches, each tile with what its points' groups are, and the manifest saying the rules that
// laid it. A board the tiles kept before is let go.
func CutBoard(dir, name string, b *Board) error {
	l, err := Load(os.DirFS(dir), name)
	if err != nil {
		return err
	}
	t := l.tiles
	if t == nil {
		return fmt.Errorf("board: %s is in one piece: a board is kept in tiles", name)
	}
	cells := map[uint32]BoardCell{}
	for _, c := range b.Cells {
		cells[c.Group] = c
	}
	cols, rows := t.across(0, l.Width, l.Height)
	tiles := make([]tileBoard, cols*rows)
	of := func(at geom.Vec) *tileBoard {
		k := t.tileAt(at, 0, l.Width, l.Height)
		return &tiles[k.row*cols+k.col]
	}
	for _, p := range b.Points {
		tb := of(p.At)
		tb.points = append(tb.points, p)
	}
	for _, p := range b.Plain {
		tb := of(p.At)
		tb.plain = append(tb.plain, p)
	}
	for i, mask := range b.Masks {
		if len(mask) == 0 {
			continue
		}
		lo, hi := bounds(mask)
		for k := range tiles {
			if overlaps(lo, hi, t.boxOf(tileKey{0, k % cols, k / cols}, l.Width, l.Height)) {
				tiles[k].masks = append(tiles[k].masks, i)
				tiles[k].shapes = append(tiles[k].shapes, mask)
			}
		}
	}
	for k := range tiles {
		tb := &tiles[k]
		tb.rules = b.Rules
		var groups []uint32
		for _, p := range slices.Concat(tb.points, tb.plain) {
			if p.Group != 0 {
				groups = append(groups, p.Group)
			}
		}
		slices.Sort(groups)
		for _, g := range slices.Compact(groups) {
			c, ok := cells[g]
			if !ok {
				return fmt.Errorf("board: a point of the group %d, which the board names no cell",
					g)
			}
			tb.cells = append(tb.cells, c)
		}
		file := filepath.Join(dir, filepath.FromSlash(t.file(tileKey{0, k % cols, k / cols},
			boardFile)))
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if len(tb.points)+len(tb.plain)+len(tb.masks) == 0 {
			continue
		}
		data, err := tb.encode()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			return err
		}
	}
	manifest := filepath.Join(dir, filepath.FromSlash(name))
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	text, err := boardedManifest(raw, b.Rules)
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	return os.WriteFile(manifest, text, 0o644)
}

// KeepBoardHeights writes anew the heights and the steps of the points the tile of the finest
// tier at a column and row keeps of the board of the level in tiles in dir, laid by the rules
// of the version rules: points and plain are the tile's own in its order, each where it stood
// and what it was, its group the caller's to tell. A board that differs in anything else is
// refused and the tile left as it was.
func KeepBoardHeights(dir string, col, row int, rules uint32, points, plain []BoardPoint) error {
	file := filepath.Join(dir, "0", fmt.Sprintf("%d_%d", col, row), boardFile)
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		if len(points)+len(plain) == 0 {
			return nil
		}
		return fmt.Errorf("board: %s: %d points told of a tile that keeps none", file,
			len(points)+len(plain))
	}
	if err != nil {
		return err
	}
	b, err := decodeBoard(raw)
	if err != nil {
		return fmt.Errorf("board: %s: %w", file, err)
	}
	if b.rules != rules {
		return fmt.Errorf("board: %s: %w", file, rulesRefused(b.rules, rules))
	}
	for _, told := range [2]struct {
		kept, anew []BoardPoint
	}{{b.points, points}, {b.plain, plain}} {
		if len(told.kept) != len(told.anew) {
			return fmt.Errorf("board: %s: %d points told where the tile keeps %d", file,
				len(told.anew), len(told.kept))
		}
		for i := range told.kept {
			k, p := &told.kept[i], told.anew[i]
			if k.At != p.At || k.Kind != p.Kind || k.Drawn != p.Drawn || k.Keep != p.Keep ||
				k.From != p.From {
				return fmt.Errorf("board: %s: the point at %v is told other than the tile "+
					"keeps it at %v", file, p.At, k.At)
			}
		}
	}
	for i := range points {
		b.points[i].Height, b.points[i].Step = points[i].Height, points[i].Step
	}
	for i := range plain {
		b.plain[i].Height, b.plain[i].Step = plain[i].Height, plain[i].Step
	}
	data, err := b.encode()
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// boardedManifest is a manifest of a level in tiles saying the rules its board was laid by
func boardedManifest(raw []byte, rules uint32) ([]byte, error) {
	return tilesSaying(raw, "board", map[string]uint32{"rules": rules})
}

// tilesSaying is a manifest of a level in tiles whose tiles' part says value under key, in
// place of what it said there
func tilesSaying(raw []byte, key string, value any) ([]byte, error) {
	return saying(raw, "tiles", key, value)
}

// saying is a manifest whose part under part, its top where that is "", says value under key,
// in place of what it said there
func saying(raw []byte, part, key string, value any) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("no mapping")
	}
	m := doc.Content[0]
	if part != "" {
		var in *yaml.Node
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == part {
				in = m.Content[i+1]
			}
		}
		if in == nil || in.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("no %s", part)
		}
		m = in
	}
	var said yaml.Node
	if err := said.Encode(value); err != nil {
		return nil, err
	}
	var flow func(n *yaml.Node)
	flow = func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode {
			n.Style = yaml.FlowStyle
		}
		for _, c := range n.Content {
			flow(c)
		}
	}
	flow(&said)
	at := -1
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			at = i + 1
			break
		}
	}
	if at < 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, nil)
		at = len(m.Content) - 1
	}
	m.Content[at] = &said
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// tiledManifest is a manifest with the files it names taken out and its tiles said
func tiledManifest(raw []byte, t *tiling) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("no mapping")
	}
	top := doc.Content[0]
	without := func(m *yaml.Node, key string) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				m.Content = append(m.Content[:i], m.Content[i+2:]...)
				return
			}
		}
	}
	without(top, "features")
	without(top, "tiles")
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "heights" {
			without(top.Content[i+1], "file")
		}
	}
	var tiles yaml.Node
	if err := tiles.Encode(map[string]any{
		"side":   t.side,
		"margin": t.margin,
		"tiers":  t.tiers,
	}); err != nil {
		return nil, err
	}
	tiles.Style = yaml.FlowStyle
	for _, c := range tiles.Content {
		c.Style = yaml.FlowStyle
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Value: "tiles",
		HeadComment: "cut into tiles: never edited by hand, cut anew from the level in one piece"}
	top.Content = append(top.Content, key, &tiles)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

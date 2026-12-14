package mosaic

import (
	"cmp"
	"errors"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/board/mapfile"
	"github.com/kjkrol/gram/plugins/mosaic/site"
	roads "github.com/kjkrol/gram/plugins/roads/site"
)

// LineRank is the rank a road of a highway is drawn by from afar (mapfile.LinePiece): 3 a
// motorway, trunk or primary road or a link of one, 2 a secondary or tertiary one, 0 a way
// walked alone and 1 any other carriageway.
func LineRank(highway string) uint8 {
	switch strings.TrimSuffix(highway, "_link") {
	case "motorway", "trunk", "primary":
		return 3
	case "secondary", "tertiary":
		return 2
	case "footway", "path", "steps", "pedestrian", "crossing", "cycleway", "bridleway",
		"corridor", "elevator", "platform":
		return 0
	}
	return 1
}

const (
	// how far a line drawn from afar strays from its road's or stream's at the most, metres
	lineStray float32 = 2
	// how long a piece of it is at the most, and how far the ground told from afar between its
	// ends strays from the straight line between their heights, metres: the picture widens a
	// piece's quad by lineRise (topography's lines afar)
	lineLongest float32 = 128
	lineRise    float32 = 1
	// how far apart the ground told from afar is read along a piece, metres
	lineSample float32 = 8
	// the side of the squares a tile's triangles are filed by, metres
	lineBucket float32 = 64
)

// tracing files the stretches of the lines drawn from afar by the overview's tile they lie in,
// side a side: those of the tiles wanted alone, nil all
type tracing struct {
	side       float32
	cols, rows int
	lines      [][]traced
	want       func(col, row int) bool
}

func tracingOver(l *mapfile.File, want func(col, row int) bool) *tracing {
	side, _ := l.Tiled()
	side *= 1 << mapfile.Overview
	t := &tracing{side: side, want: want}
	t.cols, t.rows = int(f32.Ceil(l.Width/side)), int(f32.Ceil(l.Height/side))
	t.lines = make([][]traced, t.cols*t.rows)
	return t
}

func (t *tracing) put(path []geom.Vec, like traced) {
	for _, piece := range cutToTiles(simplified(path, lineStray), t.side) {
		c, r := min(piece.col, t.cols-1), min(piece.row, t.rows-1)
		if c < 0 || r < 0 || t.want != nil && !t.want(c, r) {
			continue
		}
		like.path = piece.path
		if like.under {
			like.along = piece.along
		}
		t.lines[r*t.cols+c] = append(t.lines[r*t.cols+c], like)
	}
}

// roads files the stretches of n's roads that are drawn from afar, as b ranks them
func (t *tracing) roads(m Map, n *roads.Network, b Baking) {
	rank := b.Ranks
	if rank == nil {
		rank = LineRank
	}
	// a road on a deck runs at the deck's height, not the ground's under it
	decks := map[int]*site.Deck{}
	if off := m.held(n).off; off != nil {
		for i := range off.Decks {
			if d := &off.Decks[i]; !d.Tube {
				decks[d.Stretch] = d
			}
		}
	}
	for i, s := range n.Stretches {
		if s.Across.Half() <= 0 {
			continue
		}
		if r := rank(s.Highway); r > 0 {
			t.put(s.Path, traced{half: s.Across.Half(), rank: min(r, mapfile.LineRanks-1),
				kind: Carriageway, under: s.Level < 0 || tunnelled(s.Tags), deck: decks[i]})
		}
	}
}

// KeepLines writes into each tile of the overview of the level in dir, its manifest name,
// baked already, the lines of its roads and open water drawn from afar (mapfile.LinePiece) at
// the heights of the finest step of the ground told from afar it keeps: Bake's last step, and
// the one to write them alone into a level baked before. n is the network the board is of;
// nil, the level's own.
func KeepLines(m Map, n *roads.Network, dir, name string, b Baking) error {
	l := m.level
	if l == nil {
		return errors.New("mosaic: lines are written once a level's tiles carry its board")
	}
	if !l.Tier(mapfile.Overview) {
		return nil
	}
	m = m.filled()
	b = b.filled(m)
	finest := b.steps(m)[0].tier
	world := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(l.Width, l.Height))
	if n == nil {
		features, err := l.Within(world, mapfile.Overview)
		if err != nil {
			return err
		}
		if n, err = roads.NewNetwork(features, roads.TableOf(l)); err != nil {
			return err
		}
	}
	all, err := l.Within(world, 0)
	if err != nil {
		return err
	}
	tiles := tracingOver(l, nil)
	tiles.roads(m, n, b)
	var streams []mapfile.Feature
	for _, f := range all {
		k := f.Kind()
		if k == mapfile.Stream && len(f.Path) > 1 {
			streams = append(streams, f)
		}
		if k != mapfile.Channel || underground(f.Tags) || len(f.Path) < 2 {
			continue
		}
		tiles.put(f.Path, traced{half: cmp.Or(widthOf(f.Tags["width"]), b.Water.Channel) / 2,
			rank: 1, water: true, kind: Channel})
	}
	up := upstreamOf(streams)
	for i, f := range streams {
		if underground(f.Tags) {
			continue
		}
		t := traced{half: b.Water.Stream / 2, rank: 1, water: true, kind: Stream}
		from := 0
		if f.Tags["waterway"] != "river" {
			for from < len(f.Path) && up[i][from] < RiverUpstream {
				from++
			}
		}
		if from > 0 {
			tiles.put(f.Path[:min(from+1, len(f.Path))], t)
		}
		if from < len(f.Path)-1 {
			t.rank = 2
			tiles.put(f.Path[from:], t)
		}
	}
	errs := make([]error, len(tiles.lines))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				errs[i] = keepTileLines(l, m, finest, dir, i%tiles.cols, i/tiles.cols,
					tiles.lines[i])
			}
		})
	}
	for i := range tiles.lines {
		next <- i
	}
	close(next)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return mapfile.KeepLined(dir, name)
}

// RiverUpstream is how much of a watercourse, world units, runs down into a place of an open
// stream's line for the line to be drawn from there on at a river's rank, 2.
const RiverUpstream float32 = 2000

// upstreamOf is, for each of the streams' lines by its index, the length of the watercourse
// running down into each of its points: its own line up to there and every line ending on it
// before, a line running down from its first point to its last, the lines under the ground
// among them
func upstreamOf(streams []mapfile.Feature) [][]float32 {
	type at struct{ line, point int }
	key := func(p geom.Vec) [2]int32 {
		return [2]int32{int32(f32.Round(p.X * 100)), int32(f32.Round(p.Y * 100))}
	}
	on := map[[2]int32][]at{}
	for i, f := range streams {
		for k, p := range f.Path {
			on[key(p)] = append(on[key(p)], at{i, k})
		}
	}
	// the lines ending on each, by the point of it they end at: on one alone, never on one
	// ending there too
	into := make([][]at, len(streams))
	for i, f := range streams {
		for _, o := range on[key(f.Path[len(f.Path)-1])] {
			if o.line != i && o.point < len(streams[o.line].Path)-1 {
				into[o.line] = append(into[o.line], at{i, o.point})
				break
			}
		}
	}
	up := make([][]float32, len(streams))
	walking := make([]bool, len(streams))
	var walk func(i int) float32
	walk = func(i int) float32 {
		if up[i] != nil {
			return up[i][len(up[i])-1]
		}
		if walking[i] {
			return 0 // a loop the map's lines run round
		}
		walking[i] = true
		path := streams[i].Path
		u := make([]float32, len(path))
		for _, t := range into[i] {
			u[t.point] += walk(t.line)
		}
		run := float32(0)
		for k := range path {
			if k > 0 {
				run += f32.Hypot(path[k].X-path[k-1].X, path[k].Y-path[k-1].Y)
			}
			run += u[k]
			u[k] = run
		}
		up[i] = u
		return run
	}
	for i := range streams {
		walk(i)
	}
	return up
}

// traced is a stretch of a line within a tile, and how it is drawn
type traced struct {
	path  []geom.Vec
	half  float32
	rank  uint8
	water bool
	under bool
	kind  Kind
	// how far along its line the stretch starts, a line under the ground's alone
	along float32
	// the deck the road runs on over the ground, nil none: the line runs at its height
	deck *site.Deck
}

// deckHeight is a deck's height over the place of its path nearest a place
func deckHeight(d *site.Deck, at geom.Vec) float32 {
	best, along, run := float32(math.Inf(1)), float32(0), float32(0)
	for i := 1; i < len(d.Path); i++ {
		a, v := d.Path[i-1], d.Path[i].Sub(d.Path[i-1])
		long := f32.Hypot(v.X, v.Y)
		if long == 0 {
			continue
		}
		t := min(max(((at.X-a.X)*v.X+(at.Y-a.Y)*v.Y)/(long*long), 0), 1)
		q := geom.NewVec(a.X+v.X*t, a.Y+v.Y*t)
		if e := f32.Hypot(q.X-at.X, q.Y-at.Y); e < best {
			best, along = e, run+long*t
		}
		run += long
	}
	return d.Height(along, 0)
}

// tunnelled reports whether a road's tags say it runs in a tunnel, a building's passage aside
func tunnelled(tags map[string]string) bool {
	v := tags["tunnel"]
	return v != "" && v != "no" && v != "building_passage"
}

// keepTileLines keeps the overview's tile at col and row the pieces of its lines
func keepTileLines(l *mapfile.File, m Map, finest int, dir string, col, row int,
	lines []traced) error {
	out, err := tileLines(l, m, finest, lines)
	if err != nil {
		return err
	}
	return mapfile.KeepLines(dir, mapfile.Overview, col, row, out)
}

// tileLines are the pieces of a tile's lines, at the heights the level's ground told from afar
// has there
func tileLines(l *mapfile.File, m Map, finest int, lines []traced) ([]mapfile.LinePiece,
	error) {
	if len(lines) == 0 {
		return nil, nil
	}
	side, _ := l.Tiled()
	side *= float32(int(1) << finest)
	grounds := map[[2]int]*farGround{}
	var failed error
	height := func(at geom.Vec) float32 {
		key := [2]int{int(at.X / side), int(at.Y / side)}
		far, read := grounds[key]
		if !read {
			g, err := l.GroundOf(finest, key[0], key[1])
			if err == nil && g != nil {
				far, err = farOf(g)
			}
			failed = cmp.Or(failed, err)
			grounds[key] = far
		}
		if far != nil {
			if h, ok := far.at(at); ok {
				return h
			}
		}
		return m.Far(at)
	}
	var out []mapfile.LinePiece
	for _, t := range lines {
		run := t.along
		height := height
		if d := t.deck; d != nil {
			ground := height
			height = func(at geom.Vec) float32 { return max(deckHeight(d, at), ground(at)) }
		}
		for i := 1; i < len(t.path); i++ {
			out = piecesOf(out, t.path[i-1], t.path[i], height, mapfile.LinePiece{Half: t.half,
				Rank: t.rank, Water: t.water, Under: t.under, Kind: uint8(t.kind), Along: run})
			if t.under {
				d := t.path[i].Sub(t.path[i-1])
				run += f32.Hypot(d.X, d.Y)
			}
		}
	}
	return out, failed
}

// piecesOf appends to out the pieces from a to b no longer than lineLongest, each split where
// the ground between its ends strays more than lineRise from the line between their heights
func piecesOf(out []mapfile.LinePiece, a, b geom.Vec, height func(geom.Vec) float32,
	like mapfile.LinePiece) []mapfile.LinePiece {
	d := b.Sub(a)
	long := f32.Hypot(d.X, d.Y)
	if long == 0 {
		return out
	}
	samples := max(int(f32.Ceil(long/lineSample)), 1)
	at := func(k int) geom.Vec {
		t := float32(k) / float32(samples)
		if k == samples {
			return b
		}
		return geom.NewVec(a.X+d.X*t, a.Y+d.Y*t)
	}
	hs := make([]float32, samples+1)
	for k := range hs {
		hs[k] = height(at(k))
	}
	most := max(int(lineLongest/(long/float32(samples))), 1)
	var split func(i, j int)
	split = func(i, j int) {
		worst, far := -1, lineRise
		for k := i + 1; k < j; k++ {
			t := float32(k-i) / float32(j-i)
			if s := f32.Abs(hs[k] - (hs[i] + (hs[j]-hs[i])*t)); s > far {
				worst, far = k, s
			}
		}
		if worst < 0 && j-i > most {
			worst = (i + j) / 2
		}
		if worst < 0 {
			p := like
			p.From, p.To, p.Heights = at(i), at(j), [2]float32{hs[i], hs[j]}
			if p.Under {
				p.Along += long * float32(i) / float32(samples)
			}
			out = append(out, p)
			return
		}
		split(i, worst)
		split(worst, j)
	}
	split(0, samples)
	return out
}

// tiled is a stretch of a path lying in the overview's tile at col and row, and how far along
// the path it starts
type tiled struct {
	col, row int
	path     []geom.Vec
	along    float32
}

// cutToTiles is path cut where it crosses the edges of tiles side a side, each stretch in the
// tile it lies in
func cutToTiles(path []geom.Vec, side float32) []tiled {
	var out []tiled
	tileOf := func(a, b geom.Vec) (int, int) {
		mid := geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2)
		return int(f32.Floor(mid.X / side)), int(f32.Floor(mid.Y / side))
	}
	var run float32
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		// the share of the way from a to b at which each tile's edge is crossed
		ts := []float32{0, 1}
		d := b.Sub(a)
		long, before := f32.Hypot(d.X, d.Y), run
		run += long
		for _, axis := range [2][2]float32{{a.X, d.X}, {a.Y, d.Y}} {
			if axis[1] == 0 {
				continue
			}
			lo, hi := min(axis[0], axis[0]+axis[1]), max(axis[0], axis[0]+axis[1])
			for e := f32.Ceil(lo/side) * side; e < hi; e += side {
				if t := (e - axis[0]) / axis[1]; t > 0 && t < 1 {
					ts = append(ts, t)
				}
			}
		}
		slices.Sort(ts)
		for k := 1; k < len(ts); k++ {
			from := geom.NewVec(a.X+d.X*ts[k-1], a.Y+d.Y*ts[k-1])
			to := geom.NewVec(a.X+d.X*ts[k], a.Y+d.Y*ts[k])
			if k == len(ts)-1 {
				to = b
			}
			if k == 1 {
				from = a
			}
			if from == to {
				continue
			}
			c, r := tileOf(from, to)
			if n := len(out); n > 0 && out[n-1].col == c && out[n-1].row == r &&
				out[n-1].path[len(out[n-1].path)-1] == from {
				out[n-1].path = append(out[n-1].path, to)
				continue
			}
			out = append(out, tiled{col: c, row: r, path: []geom.Vec{from, to},
				along: before + long*ts[k-1]})
		}
	}
	return out
}

// simplified is path with no point it can go without straying more than stray (Douglas and
// Peucker's)
func simplified(path []geom.Vec, stray float32) []geom.Vec {
	if len(path) < 3 {
		return path
	}
	keep := make([]bool, len(path))
	keep[0], keep[len(path)-1] = true, true
	var mark func(i, j int)
	mark = func(i, j int) {
		worst, far := -1, stray
		for k := i + 1; k < j; k++ {
			if d := segDist(path[k], path[i], path[j]); d > far {
				worst, far = k, d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			mark(i, worst)
			mark(worst, j)
		}
	}
	mark(0, len(path)-1)
	var out []geom.Vec
	for i, p := range path {
		if keep[i] {
			out = append(out, p)
		}
	}
	return out
}

// farGround is a tile's ground told from afar: its triangles, filed by the squares of
// lineBucket their boxes meet
type farGround struct {
	corner  geom.Vec
	cols    int
	buckets map[int][]int32
	tris    [][3][3]float32
}

func farOf(g *mapfile.Ground) (*farGround, error) {
	f := &farGround{corner: g.Origin, buckets: map[int][]int32{}, cols: 1 << 16}
	for i := range g.Meshes {
		if err := g.Read(i); err != nil {
			return nil, err
		}
		ms := &g.Meshes[i]
		for t := 0; t+2 < len(ms.Indices); t += 3 {
			var tri [3][3]float32
			for c := range 3 {
				v := g.Vertex(ms, int(ms.Indices[t+c]))
				tri[c] = [3]float32{v.At.X, v.At.Y, v.Height}
			}
			id := int32(len(f.tris))
			f.tris = append(f.tris, tri)
			x0, y0 := f.square(min(tri[0][0], tri[1][0], tri[2][0]),
				min(tri[0][1], tri[1][1], tri[2][1]))
			x1, y1 := f.square(max(tri[0][0], tri[1][0], tri[2][0]),
				max(tri[0][1], tri[1][1], tri[2][1]))
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					f.buckets[y*f.cols+x] = append(f.buckets[y*f.cols+x], id)
				}
			}
		}
		ms.Vertices, ms.Indices = nil, nil
	}
	return f, nil
}

func (f *farGround) square(x, y float32) (int, int) {
	return int(f32.Floor((x-f.corner.X)/lineBucket)) + f.cols/2,
		int(f32.Floor((y-f.corner.Y)/lineBucket)) + f.cols/2
}

// at is the height of the triangle at holds, false where none does
func (f *farGround) at(p geom.Vec) (float32, bool) {
	x, y := f.square(p.X, p.Y)
	const edge = -1e-4
	for _, id := range f.buckets[y*f.cols+x] {
		t := &f.tris[id]
		ax, ay := t[1][0]-t[0][0], t[1][1]-t[0][1]
		bx, by := t[2][0]-t[0][0], t[2][1]-t[0][1]
		det := ax*by - ay*bx
		if det == 0 {
			continue
		}
		px, py := p.X-t[0][0], p.Y-t[0][1]
		u := (px*by - py*bx) / det
		v := (ax*py - ay*px) / det
		if u >= edge && v >= edge && u+v <= 1-edge {
			return t[0][2] + (t[1][2]-t[0][2])*u + (t[2][2]-t[0][2])*v, true
		}
	}
	return 0, false
}

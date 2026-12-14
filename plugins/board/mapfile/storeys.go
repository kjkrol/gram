package mapfile

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"github.com/kjkrol/aabbworld/geom"
)

// Storey is a storey of a cell of the game's a level keeps: a connected piece of its roads off
// the ground within the cell, the ways it is walked by and where they lead.
type Storey struct {
	Cell uint32
	// Level is the cell's level the storey makes, 1 to 3, the ground's 0 under it.
	Level uint8
	// Complex is the number of the roads off the ground joined to one another it is a piece of.
	Complex uint32
	// Thickness is how thick its decks stand under their carriageways; Room how much room its
	// tubes keep over their floors, metres.
	Thickness float32
	Room      float32
	Nodes     []StoreyNode
	Ways      []StoreyWay
	// Hubs are the floors of the junctions off the ground its ways run into.
	Hubs []StoreyHub
}

// StoreyNode is where a storey's ways end, of a kind.
type StoreyNode struct {
	At     geom.Vec
	Height float32
	Kind   NodeKind
	// Neighbour is which of the cell's neighbours a crossing leads into, as the cell lists them;
	// Level the level it arrives at there, the ground's 0 at a head.
	Neighbour int32
	Level     uint8
}

// NodeKind is what a storey's node is.
type NodeKind uint8

// The nodes: a place joining the storey's ways, a crossing into a neighbour of its cell, a
// landing onto the ground within its own cell where there is no cell to cross from, a dead end.
const (
	NodeJoint NodeKind = iota
	NodeCrossing
	NodeLanding
	NodeDead
)

// StoreyWay is a broken line of a storey between two of its nodes, half its width walked either
// side, a tube's where Under.
type StoreyWay struct {
	From, To uint16
	Half     float32
	Under    bool
	Stations []Station
}

// Station is a place of a way: its carriageway's height there and how much it rises across a
// metre to its left, both straight between two stations.
type Station struct {
	At     geom.Vec
	Height float32
	Tilt   float32
}

// StoreyHub is a junction's floor off the ground: its outline, and each arm's end line across
// it with its height there, a place within standing the higher the nearer the higher lines.
type StoreyHub struct {
	Outline []geom.Vec
	Lines   [][2]geom.Vec
	Heights []float32
}

// Height is the hub's height at a place: its lines' heights, each the more the nearer it.
func (h *StoreyHub) Height(at geom.Vec) float32 {
	var sum, w float64
	for k, l := range h.Lines {
		d := segOff(at, l[0], l[1])
		if d < 1e-3 {
			return h.Heights[k]
		}
		sum += float64(h.Heights[k]) / (d * d)
		w += 1 / (d * d)
	}
	if w == 0 {
		return 0
	}
	return float32(sum / w)
}

// At is the storey at a place: its height there, how far the place lies off the nearest way's
// line, to its left where positive, and whether it lies on it, within half that way's width
// or within a hub's outline.
func (s *Storey) At(at geom.Vec) (height, off float32, on bool) {
	for k := range s.Hubs {
		if within(s.Hubs[k].Outline, at) {
			return s.Hubs[k].Height(at), 0, true
		}
	}
	best := math.Inf(1)
	for _, w := range s.Ways {
		for i := 1; i < len(w.Stations); i++ {
			a, b := w.Stations[i-1], w.Stations[i]
			t, o := footOn(at, a.At, b.At)
			if beyond := math.Abs(o) - float64(w.Half); beyond < best {
				best = beyond
				tilt := a.Tilt + (b.Tilt-a.Tilt)*float32(t)
				height = a.Height + (b.Height-a.Height)*float32(t) + tilt*float32(o)
				off = float32(o)
			}
		}
	}
	return height, off, best <= 0
}

// Walk appends to dst the stations of the shortest walk along the storey's ways from one node
// to another, each tilt to the walk's left, and tells its length; none where no way leads.
func (s *Storey) Walk(from, to int, dst []Station) ([]Station, float32) {
	n := len(s.Nodes)
	if from < 0 || to < 0 || from >= n || to >= n {
		return dst, 0
	}
	dist := make([]float64, n)
	by := make([]int, n)
	done := make([]bool, n)
	for i := range dist {
		dist[i], by[i] = math.Inf(1), -1
	}
	dist[from] = 0
	for {
		u := -1
		for i := range n {
			if !done[i] && !math.IsInf(dist[i], 1) && (u < 0 || dist[i] < dist[u]) {
				u = i
			}
		}
		if u < 0 || u == to {
			break
		}
		done[u] = true
		for k, w := range s.Ways {
			v := -1
			switch u {
			case int(w.From):
				v = int(w.To)
			case int(w.To):
				v = int(w.From)
			}
			if v >= 0 && !done[v] && dist[u]+wayLength(w) < dist[v] {
				dist[v], by[v] = dist[u]+wayLength(w), k
			}
		}
	}
	if math.IsInf(dist[to], 1) {
		return dst, 0
	}
	var ways []int
	for at := to; at != from; {
		w := s.Ways[by[at]]
		ways = append(ways, by[at])
		at = int(w.From) + int(w.To) - at
	}
	at := from
	for i := len(ways) - 1; i >= 0; i-- {
		w := s.Ways[ways[i]]
		st := w.Stations
		if int(w.From) == at {
			for k, p := range st {
				if k > 0 || len(dst) == 0 || dst[len(dst)-1].At != p.At {
					dst = append(dst, p)
				}
			}
		} else {
			for k := len(st) - 1; k >= 0; k-- {
				p := st[k]
				p.Tilt = -p.Tilt
				if k < len(st)-1 || len(dst) == 0 || dst[len(dst)-1].At != p.At {
					dst = append(dst, p)
				}
			}
		}
		at = int(w.From) + int(w.To) - at
	}
	return dst, float32(dist[to])
}

func wayLength(w StoreyWay) float64 {
	l := 0.0
	for i := 1; i < len(w.Stations); i++ {
		a, b := w.Stations[i-1].At, w.Stations[i].At
		l += math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	}
	return l
}

// footOn is how far along the stretch from a to b, 0 to 1, the place of it nearest p lies, and
// how far off p lies, to its left where positive
func footOn(p, a, b geom.Vec) (t, off float64) {
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	px, py := float64(p.X-a.X), float64(p.Y-a.Y)
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = min(max((px*dx+py*dy)/l2, 0), 1)
	}
	off = math.Hypot(px-t*dx, py-t*dy)
	if dx*py-dy*px < 0 {
		off = -off
	}
	return t, off
}

func segOff(p, a, b geom.Vec) float64 {
	_, off := footOn(p, a, b)
	return math.Abs(off)
}

// within reports whether p lies within a ring, crossed by a ray towards +x
func within(ring []geom.Vec, p geom.Vec) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y) {
			in = !in
		}
	}
	return in
}

const (
	storeysFile   = "storeys.bin"
	storeysFormat = 1
	// a tilt's step: a rise across a metre of a 65536th
	tiltUnit = 1.0 / 65536
	// the words of a storey, a node, a way, a station, a hub, a hub's corner and a hub's line
	storeyWords  = 8
	nodeWords    = 5
	wayWords     = 5
	stationWords = 4
	hubWords     = 2
	cornerWords  = 2
	hubLineWords = 5
	storeysHead  = 12 + 4*7
)

var storeysMagic = [4]byte{'G', 'R', 'S', 'T'}

// KeepStoreys writes the storeys of the cells whose middles lie in the overview's tile at a
// column and row into the level in tiles in dir, laid by the rules of the version rules; a tile
// keeping none loses those it kept.
func KeepStoreys(dir string, col, row int, rules uint32, storeys []Storey) error {
	if len(storeys) == 0 {
		err := os.Remove(filepath.Join(dir, fmt.Sprint(Overview), fmt.Sprintf("%d_%d", col, row),
			storeysFile))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := encodeStoreys(rules, storeys)
	if err != nil {
		return err
	}
	return keepTileFile(dir, Overview, col, row, storeysFile, data)
}

// StoreysOf are the storeys of the cells whose middles lie in the overview's tile at a column
// and row, laid by the rules of the version rules; none where it keeps none. Storeys laid by
// other rules are refused.
func (l *File) StoreysOf(col, row int, rules uint32) ([]Storey, error) {
	if l.tiles == nil {
		return nil, fmt.Errorf("board: a level in one piece keeps no storeys")
	}
	file := l.tiles.file(tileKey{Overview, col, row}, storeysFile)
	raw, err := fs.ReadFile(l.tiles.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	laid, storeys, err := decodeStoreys(raw)
	if err != nil {
		return nil, fmt.Errorf("board: %s: %w", file, err)
	}
	if laid != rules {
		return nil, fmt.Errorf("board: %s: %w", file, rulesRefused(laid, rules))
	}
	return storeys, nil
}

// KeepStoreyed has the manifest name of the level in tiles in dir say its overview's tiles keep
// the storeys of its cells, and what told tells of them, counts by name; floors, that its
// ground lays the floors of its storeys' tubes.
func KeepStoreyed(dir, name string, told map[string]int, floors bool) error {
	manifest := filepath.Join(dir, filepath.FromSlash(name))
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	part := map[string]any{"format": storeysFormat}
	if len(told) > 0 {
		part["told"] = told
	}
	if floors {
		part["floors"] = true
	}
	text, err := tilesSaying(raw, "storeys", part)
	if err != nil {
		return fmt.Errorf("board: %s: %w", name, err)
	}
	return os.WriteFile(manifest, text, 0o644)
}

// TubesFloored reports whether the level's ground lays the floors of its storeys' tubes, which a
// tube drawn from inside leaves to it.
func (l *File) TubesFloored() bool {
	return l.tiles != nil && l.tiles.storeys != nil && l.tiles.storeys.Floors
}

// StoreysKept reports whether a level's overview's tiles keep the storeys of its cells, and what
// the manifest tells of them; storeys of another format are refused.
func (l *File) StoreysKept() (bool, map[string]int, error) {
	if l.tiles == nil || l.tiles.storeys == nil {
		return false, nil, nil
	}
	s := l.tiles.storeys
	if s.Format != storeysFormat {
		return true, nil, fmt.Errorf("board: the level's storeys are of format %d, where this "+
			"reader reads %d: write them anew", s.Format, storeysFormat)
	}
	return true, s.Told, nil
}

func tiltOf(v float32) uint32 { return uint32(int32(math.Round(float64(v) / tiltUnit))) }

func fromTilt(w uint32) float32 { return float32(float64(int32(w)) * tiltUnit) }

// encodeStoreys is a tile's storeys as its file keeps them: seven tables, the storeys, their
// nodes, ways, stations, hubs, hubs' corners and hubs' lines, each in columns as lines.bin's,
// a place or a height in PlaceUnit steps, deflated
// StoreysAsKept are storeys as a level's tiles keep them, their places and heights in the
// file's units.
func StoreysAsKept(storeys []Storey) ([]Storey, error) {
	raw, err := encodeStoreys(0, storeys)
	if err != nil {
		return nil, err
	}
	_, kept, err := decodeStoreys(raw)
	return kept, err
}

func encodeStoreys(rules uint32, storeys []Storey) ([]byte, error) {
	var t [7][]uint32
	for _, s := range storeys {
		if s.Level < 1 || s.Level > 3 || len(s.Nodes) > math.MaxUint16 {
			return nil, fmt.Errorf("a storey of the cell %d at the level %d, of %d nodes", s.Cell,
				s.Level, len(s.Nodes))
		}
		t[0] = append(t[0], s.Cell, uint32(s.Level), s.Complex, unitsOf(s.Thickness),
			unitsOf(s.Room), uint32(len(s.Nodes)), uint32(len(s.Ways)), uint32(len(s.Hubs)))
		for _, n := range s.Nodes {
			if n.Kind > NodeDead {
				return nil, fmt.Errorf("a node of the kind %d", n.Kind)
			}
			flags := uint32(n.Level) | uint32(n.Kind)<<8
			t[1] = append(t[1], unitsOf(n.At.X), unitsOf(n.At.Y), unitsOf(n.Height),
				uint32(n.Neighbour), flags)
		}
		for _, w := range s.Ways {
			if int(w.From) >= len(s.Nodes) || int(w.To) >= len(s.Nodes) || len(w.Stations) < 2 {
				return nil, fmt.Errorf("a way of the cell %d's storey from %d to %d of %d "+
					"stations", s.Cell, w.From, w.To, len(w.Stations))
			}
			under := uint32(0)
			if w.Under {
				under = 1
			}
			t[2] = append(t[2], uint32(w.From), uint32(w.To), unitsOf(w.Half), under,
				uint32(len(w.Stations)))
			for _, st := range w.Stations {
				t[3] = append(t[3], unitsOf(st.At.X), unitsOf(st.At.Y), unitsOf(st.Height),
					tiltOf(st.Tilt))
			}
		}
		for _, h := range s.Hubs {
			if len(h.Lines) != len(h.Heights) {
				return nil, fmt.Errorf("a hub of %d lines and %d heights", len(h.Lines),
					len(h.Heights))
			}
			t[4] = append(t[4], uint32(len(h.Outline)), uint32(len(h.Lines)))
			for _, c := range h.Outline {
				t[5] = append(t[5], unitsOf(c.X), unitsOf(c.Y))
			}
			for k, l := range h.Lines {
				t[6] = append(t[6], unitsOf(l[0].X), unitsOf(l[0].Y), unitsOf(l[1].X),
					unitsOf(l[1].Y), unitsOf(h.Heights[k]))
			}
		}
	}
	strides := [7]int{storeyWords, nodeWords, wayWords, stationWords, hubWords, cornerWords,
		hubLineWords}
	var out bytes.Buffer
	w := &writer{w: &out}
	w.put(storeysMagic[:], uint32(storeysFormat), rules)
	for k := range t {
		w.put(uint32(len(t[k]) / strides[k]))
	}
	z, err := zlib.NewWriterLevel(&out, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	for k := range t {
		if _, err := z.Write(columns(t[k], strides[k])); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), w.err
}

func decodeStoreys(raw []byte) (uint32, []Storey, error) {
	word := func(at int) uint32 {
		return uint32(raw[at]) | uint32(raw[at+1])<<8 | uint32(raw[at+2])<<16 |
			uint32(raw[at+3])<<24
	}
	if len(raw) < storeysHead || !bytes.Equal(raw[:4], storeysMagic[:]) {
		return 0, nil, fmt.Errorf("no storeys")
	}
	if f := word(4); f != storeysFormat {
		return 0, nil, fmt.Errorf("storeys of format %d, where this reader reads %d", f,
			storeysFormat)
	}
	rules := word(8)
	strides := [7]int{storeyWords, nodeWords, wayWords, stationWords, hubWords, cornerWords,
		hubLineWords}
	var counts [7]int
	size := 0
	for k := range counts {
		counts[k] = int(word(12 + 4*k))
		if counts[k] > 1<<26 {
			return 0, nil, fmt.Errorf("a table of %d records", counts[k])
		}
		size += 4 * strides[k] * counts[k]
	}
	z, err := zlib.NewReader(bytes.NewReader(raw[storeysHead:]))
	if err != nil {
		return 0, nil, err
	}
	data := make([]byte, size+1)
	got, err := io.ReadFull(z, data)
	if got != size || err != io.ErrUnexpectedEOF && (got > 0 || err != io.EOF) {
		return 0, nil, fmt.Errorf("storeys' stream of %d bytes, %d told: %v", got, size, err)
	}
	var t [7][]uint32
	at := 0
	for k := range t {
		t[k] = make([]uint32, strides[k]*counts[k])
		uncolumns(data[at:at+4*len(t[k])], t[k], strides[k])
		at += 4 * len(t[k])
	}
	var next [7]int
	take := func(k int) ([]uint32, error) {
		if next[k] >= counts[k] {
			return nil, fmt.Errorf("storeys telling more of their table %d than its %d", k,
				counts[k])
		}
		r := t[k][strides[k]*next[k] : strides[k]*(next[k]+1)]
		next[k]++
		return r, nil
	}
	vec := func(x, y uint32) geom.Vec { return geom.NewVec(fromUnits(x), fromUnits(y)) }
	storeys := make([]Storey, counts[0])
	for i := range storeys {
		r, _ := take(0)
		s := Storey{Cell: r[0], Level: uint8(r[1]), Complex: r[2], Thickness: fromUnits(r[3]),
			Room: fromUnits(r[4]), Nodes: make([]StoreyNode, r[5]), Ways: make([]StoreyWay, r[6]),
			Hubs: make([]StoreyHub, r[7])}
		for k := range s.Nodes {
			n, err := take(1)
			if err != nil {
				return 0, nil, err
			}
			s.Nodes[k] = StoreyNode{At: vec(n[0], n[1]), Height: fromUnits(n[2]),
				Kind: NodeKind(n[4] >> 8), Neighbour: int32(n[3]), Level: uint8(n[4])}
		}
		for k := range s.Ways {
			w, err := take(2)
			if err != nil {
				return 0, nil, err
			}
			if int(w[0]) >= len(s.Nodes) || int(w[1]) >= len(s.Nodes) {
				return 0, nil, fmt.Errorf("a way to a node %d of %d", max(w[0], w[1]),
					len(s.Nodes))
			}
			way := StoreyWay{From: uint16(w[0]), To: uint16(w[1]), Half: fromUnits(w[2]),
				Under: w[3] == 1, Stations: make([]Station, w[4])}
			for j := range way.Stations {
				st, err := take(3)
				if err != nil {
					return 0, nil, err
				}
				way.Stations[j] = Station{At: vec(st[0], st[1]), Height: fromUnits(st[2]),
					Tilt: fromTilt(st[3])}
			}
			s.Ways[k] = way
		}
		for k := range s.Hubs {
			h, err := take(4)
			if err != nil {
				return 0, nil, err
			}
			hub := StoreyHub{Outline: make([]geom.Vec, h[0]), Lines: make([][2]geom.Vec, h[1]),
				Heights: make([]float32, h[1])}
			for j := range hub.Outline {
				c, err := take(5)
				if err != nil {
					return 0, nil, err
				}
				hub.Outline[j] = vec(c[0], c[1])
			}
			for j := range hub.Lines {
				l, err := take(6)
				if err != nil {
					return 0, nil, err
				}
				hub.Lines[j] = [2]geom.Vec{vec(l[0], l[1]), vec(l[2], l[3])}
				hub.Heights[j] = fromUnits(l[4])
			}
			s.Hubs[k] = hub
		}
		storeys[i] = s
	}
	if next != counts {
		return 0, nil, fmt.Errorf("storeys telling %v of their tables' %v", next, counts)
	}
	return rules, storeys, z.Close()
}

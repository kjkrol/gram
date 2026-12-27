package site

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/board/mapfile"
)

// Table is how a level's roads lie across and meet: each highway's numbers, the radius the
// kerbs round a junction's corners at, the level's size and the hand its traffic keeps to.
type Table struct {
	Sections map[string]mapfile.Section
	Corner   float32
	// Size is the level's, metres: a road ending on its edge is cut there, not ended; zero, no
	// edge.
	Size geom.Vec
	// KeepLeft has traffic keep to the left of the road as the map is read.
	KeepLeft bool
	// Banded says the roads lie as bands, a carriageway one strip of cells whatever its lanes:
	// a crossing costs a board its own cell and the carriageway's cut, never too dear.
	Banded bool
}

// TableOf is a level's own table.
func TableOf(f *mapfile.File) Table {
	return Table{Sections: f.Sections, Corner: f.Corner, Size: geom.NewVec(f.Width, f.Height)}
}

// StripKind is what a strip across a road is.
type StripKind uint8

// The strips: a lane, a pavement by the kerb, the verge closing the road either side, a
// pedestrian street's whole width between its verges, a track's way, a walkway, a footway's
// whole width, a flight of steps' whole width, and the green between a kerb and its pavement.
const (
	Lane StripKind = iota
	Pavement
	Verge
	Pedestrian
	Track
	Walkway
	Flight
	Green
)

func (k StripKind) String() string {
	switch k {
	case Lane:
		return "lane"
	case Pavement:
		return "pavement"
	case Pedestrian:
		return "pedestrian"
	case Track:
		return "track"
	case Walkway:
		return "walkway"
	case Flight:
		return "flight"
	case Green:
		return "green"
	}
	return "verge"
}

// Within reports whether a strip of the kind lies between the road's kerbs: a lane, a track's
// way, a pedestrian street's, a walkway or a flight.
func (k StripKind) Within() bool {
	return k == Lane || k == Pedestrian || k == Track || k == Walkway || k == Flight
}

// Way is the way a lane's traffic runs, along its road's path or against it.
type Way uint8

// The ways: along the path, against it, and both, a lane shared.
const (
	Forward Way = iota
	Backward
	Both
)

// Strip is a strip along a road: what it is, which way a lane's traffic runs, and its width
// and its middle's offset from the road's line, positive on the line's left as the world lies
// (the map's right), as a plane.Line's offsets are.
type Strip struct {
	Kind   StripKind
	Way    Way
	Width  float32
	Offset float32
}

// Across is a road's cross-section: its strips from the right of its line to the left as the
// world lies, the carriageway's lanes about the line, and how high its pavements stand.
type Across struct {
	Strips []Strip
	Kerb   float32
}

// Half is how far from the line the carriageway's edge runs either side.
func (a Across) Half() float32 {
	var h float32
	for _, s := range a.Strips {
		if s.Kind.Within() {
			h += s.Width
		}
	}
	return h / 2
}

// Beyond is how far past the kerb on a side its strips reach: its pavement and its verge, the
// left as the world lies where side > 0.
func (a Across) Beyond(side float32) float32 {
	var w float32
	for _, s := range a.Strips {
		if !s.Kind.Within() && s.Offset*side > 0 {
			w += s.Width
		}
	}
	return w
}

// deckVerge is the widest a bridge's road keeps its verge, metres: a kerb under its railing
const deckVerge = 0.5

// decked is the cross-section as a bridge carries it: its lanes and its pavements whole, each
// verge no wider than deckVerge, kept by its inner edge
func (a Across) decked() Across {
	out := Across{Strips: slices.Clone(a.Strips), Kerb: a.Kerb}
	for i, s := range out.Strips {
		if s.Kind != Verge || s.Width <= deckVerge {
			continue
		}
		side := float32(1)
		if s.Offset < 0 {
			side = -1
		}
		out.Strips[i].Offset = s.Offset - side*(s.Width-deckVerge)/2
		out.Strips[i].Width = deckVerge
	}
	return out
}

// Walk is how wide the pavement on a side is, none where it has none.
func (a Across) Walk(side float32) float32 {
	for _, s := range a.Strips {
		if s.Kind == Pavement && s.Offset*side > 0 {
			return s.Width
		}
	}
	return 0
}

// Edge is how far from the line what is walked on a side reaches: its pavement's far edge, the
// carriageway's where it has none.
func (a Across) Edge(side float32) float32 {
	for _, s := range a.Strips {
		if s.Kind == Pavement && s.Offset*side > 0 {
			return max(s.Offset, -s.Offset) + s.Width/2
		}
	}
	return a.Half()
}

// Lanes is how many lanes the carriageway has, a track's ways among them.
func (a Across) Lanes() int {
	n := 0
	for _, s := range a.Strips {
		if s.Kind == Lane || s.Kind == Track {
			n++
		}
	}
	return n
}

// Paved reports whether the road has a pavement on its left as the world lies (side > 0) or on
// its right.
func (a Across) Paved(side float32) bool {
	for _, s := range a.Strips {
		if s.Kind == Pavement && s.Offset*side > 0 {
			return true
		}
	}
	return false
}

func (a Across) same(b Across) bool {
	if a.Kerb != b.Kerb || len(a.Strips) != len(b.Strips) {
		return false
	}
	for i := range a.Strips {
		if a.Strips[i] != b.Strips[i] {
			return false
		}
	}
	return true
}

// widest is the widest a width tag may say a carriageway is, metres, and narrowest the
// narrowest, from the proof's reading of service roads; past them the tag is not believed
var widest, narrowest = float32(30), float32(2)

// Across is how a road of a highway lies across by its tags: the lanes the map gives (lanes;
// one way, half the highway's, at least one), as wide as its width says or the highway's lane,
// a pavement by each kerb its sidewalk tags give or the highway's default, a verge either side.
// A ring has no pavement its tags do not give; a pedestrian street is one strip as wide as its
// width says or as the highway's lanes are together, a track's lanes its ways. The highway's
// numbers are the section of its kind where the table has one (Section).
func (t Table) Across(highway string, tags map[string]string) (Across, error) {
	return t.acrossBy(highway, tags, [2]int8{}, 0)
}

// Section is the table's numbers for a highway of the tags: the section named by the highway
// and its kind as OpenStreetMap tells it, the value of the tag named as the highway or, of a
// track, of tracktype (service/driveway, track/grade1), else the highway's own.
func (t Table) Section(highway string, tags map[string]string) (mapfile.Section, bool) {
	key := highway
	if highway == track {
		key = "tracktype"
	}
	if v := tags[key]; v != "" {
		if s, ok := t.Sections[highway+"/"+v]; ok {
			return s, true
		}
	}
	s, ok := t.Sections[highway]
	return s, ok
}

// acrossBy is Across with the pavements by the kerbs as kerb says, the world's right side's
// first: +1 one, -1 none, 0 as the tags say; a pavement the section has no width for is walk
// wide
func (t Table) acrossBy(
	highway string, tags map[string]string, kerb [2]int8, walk float32,
) (Across, error) {
	s, ok := t.Section(highway, tags)
	if !ok {
		return Across{}, fmt.Errorf("site: the level has no section for highway=%s", highway)
	}
	if highway == pedestrian {
		return street(s, tags), nil
	}
	ring := tags["junction"] == "roundabout" || tags["junction"] == "circular"
	way := Both
	switch tags["oneway"] {
	case "yes", "true", "1":
		way = Forward
	case "-1", "reverse":
		way = Backward
	case "no", "false", "0":
	default:
		if ring {
			way = Forward
		}
	}
	lanes := max(1, s.Lanes)
	if n, err := strconv.Atoi(tags["lanes"]); err == nil && n >= 1 {
		lanes = n
	} else if way != Both {
		lanes = max(1, s.Lanes/2)
	}
	lane := s.Lane
	if w, ok := metres(tags["width"]); ok && w >= narrowest && w <= widest {
		lane = w / float32(lanes)
	} else if w, ok := metres(tags["est_width"]); ok && w >= narrowest && w <= widest {
		lane = w / float32(lanes)
	}
	left, right, err := sides(s.Sidewalk, s.Walk > 0 && !ring)
	if err != nil {
		return Across{}, fmt.Errorf("site: highway=%s: %w", highway, err)
	}
	left, right = pavements(tags, left, right)
	if s.Walk <= 0 {
		left, right = false, false
	}
	// the map's left is the world's right
	walks := [2]float32{s.Walk, s.Walk}
	for k, on := range [2]*bool{&left, &right} {
		switch kerb[k] {
		case 1:
			*on = true
			if walks[k] <= 0 {
				walks[k] = walk
			}
		case -1:
			*on = false
		}
	}
	half := float32(lanes) * lane / 2
	var a Across
	a.Kerb = s.Kerb
	// the map's right is the world's left, positive: a side's strips outward from the kerb
	side := func(sign float32, walk bool, width float32) {
		out := half
		if walk && s.Green > 0 {
			a.Strips = append(a.Strips, Strip{Kind: Green, Width: s.Green,
				Offset: sign * (out + s.Green/2)})
			out += s.Green
		}
		if walk {
			a.Strips = append(a.Strips, Strip{Kind: Pavement, Width: width,
				Offset: sign * (out + width/2)})
			out += width
		}
		a.Strips = append(a.Strips, Strip{Kind: Verge, Width: s.Verge,
			Offset: sign * (out + s.Verge/2)})
	}
	side(-1, left, walks[0])
	for i, j := 0, len(a.Strips)-1; i < j; i, j = i+1, j-1 {
		a.Strips[i], a.Strips[j] = a.Strips[j], a.Strips[i]
	}
	// keeping right as the map is read, the traffic along the path keeps to the world's left
	along := float32(1)
	if t.KeepLeft {
		along = -1
	}
	kind := Lane
	if highway == track {
		kind = Track
	}
	for i := 0; i < lanes; i++ {
		off := (float32(i)+0.5)*lane - half
		w := way
		if way == Both && lanes > 1 {
			switch {
			case 2*i+1 == lanes:
				w = Both
			case off*along > 0:
				w = Forward
			default:
				w = Backward
			}
		}
		a.Strips = append(a.Strips, Strip{Kind: kind, Way: w, Width: lane, Offset: off})
	}
	side(1, right, walks[1])
	return a, nil
}

// The sections the rules tell apart: a pedestrian street's, and a square's drawn as an area, a
// track's, a service road's, a footway's, a flight of steps', a crossing's and a car park's.
const (
	pedestrian = "pedestrian"
	track      = "track"
	service    = "service"
	footway    = "footway"
	steps      = "steps"
	crossing   = "crossing"
	parking    = "parking"
)

// street is a pedestrian street across: its way as wide as the street, a verge either side
func street(s mapfile.Section, tags map[string]string) Across {
	w := float32(max(1, s.Lanes)) * s.Lane
	if v, ok := metres(tags["width"]); ok && v >= narrowest && v <= widest {
		w = v
	}
	return Across{Kerb: s.Kerb, Strips: []Strip{
		{Kind: Verge, Width: s.Verge, Offset: -(w + s.Verge) / 2},
		{Kind: Pedestrian, Way: Both, Width: w},
		{Kind: Verge, Width: s.Verge, Offset: (w + s.Verge) / 2},
	}}
}

// a footway's width tag is believed between these, metres
var footWidest, footNarrowest = float32(10), float32(1)

// footwayAcross is a footway across, or a flight of steps' where flight: its way as wide as
// its width says or as its section's lanes are together, a verge either side; none where the
// table has no section for it
func (t Table) footwayAcross(tags map[string]string, flight bool) (Across, bool) {
	name, kind := footway, Walkway
	if flight {
		name, kind = steps, Flight
	}
	s, ok := t.Section(name, tags)
	if !ok {
		return Across{}, false
	}
	w := float32(max(1, s.Lanes)) * s.Lane
	if v, ok := metres(tags["width"]); ok && v >= footNarrowest && v <= footWidest {
		w = v
	}
	if w <= 0 {
		return Across{}, false
	}
	return Across{Kerb: s.Kerb, Strips: []Strip{
		{Kind: Verge, Width: s.Verge, Offset: -(w + s.Verge) / 2},
		{Kind: kind, Way: Both, Width: w},
		{Kind: Verge, Width: s.Verge, Offset: (w + s.Verge) / 2},
	}}, true
}

// Walk is what lies across a footway of the tags, or a flight of steps where flight; false
// where the table has no section for it.
func (t Table) Walk(tags map[string]string, flight bool) (Across, bool) {
	return t.footwayAcross(tags, flight)
}

// CrossingWidth is how wide along its road a crossing of the tags lies; false where the table
// lays no crossings.
func (t Table) CrossingWidth(tags map[string]string) (float32, bool) {
	if !t.laysCrossings() {
		return 0, false
	}
	return float32(t.crossWidth(tags)), true
}

// metres is a width tag's number of metres, a unit of m allowed
func metres(v string) (float32, bool) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "m"))
	w, err := strconv.ParseFloat(v, 32)
	return float32(w), err == nil
}

// sides is where a highway's pavements are by its table's word, as the map's left and right
func sides(word string, walks bool) (left, right bool, err error) {
	switch word {
	case "":
		return walks, walks, nil
	case "both", "yes":
		return walks, walks, nil
	case "left":
		return walks, false, nil
	case "right":
		return false, walks, nil
	case "no", "none":
		return false, false, nil
	}
	return false, false, fmt.Errorf("sidewalk: %s, want both, left, right or no", word)
}

// pavements are the pavements a road's sidewalk tags give, the map's left and right, over the
// highway's own; a pavement the map draws as a line of its own (separate) is none by the kerb
func pavements(tags map[string]string, left, right bool) (bool, bool) {
	switch tags["sidewalk"] {
	case "both", "yes":
		left, right = true, true
	case "left":
		left, right = true, false
	case "right":
		left, right = false, true
	case "no", "none", "separate":
		left, right = false, false
	}
	said := func(v string, was bool) bool {
		switch v {
		case "yes":
			return true
		case "no", "none", "separate":
			return false
		}
		return was
	}
	both := tags["sidewalk:both"]
	left, right = said(both, left), said(both, right)
	return said(tags["sidewalk:left"], left), said(tags["sidewalk:right"], right)
}

package gltf

import (
	"fmt"
	"slices"
	"strings"
)

// Box is a node drawn in nothing told as the box it spans: a cube a unit either side of its
// origin, as the file places it (Blender's cube empty), with its eight Corners and its Name.
type Box struct {
	Name    string
	Corners [8][3]float32
	// Points, of a flight, are where its line runs on past its first leg, the box: the origins
	// of the nodes drawn in nothing hung on it, in the order of their names; Landing says of
	// each whether its name holds "landing", the line turning there on a landing.
	Points  [][3]float32
	Landing []bool
}

// Plan is what a file says of its inside by nodes drawn in nothing: its Rooms, the Doors
// between them and out of them, its flights of Stairs, each the box it spans, and where its
// Lamps hang.
type Plan struct {
	Rooms  []Box
	Doors  []Box
	Stairs []Box
	Lamps  [][3]float32
}

// what the names of the nodes of a file's plan begin with, in any case, and of its door's leaf
const (
	rooming  = "room"
	dooring  = "door"
	stairing = "stairs"
	lamping  = "lamp"
	leafing  = "leaf"
	landed   = "landing"
)

// plan finds the nodes the file tells its inside by, drawn in nothing and named from "room",
// "door", "stairs" and "lamp", and the part named from "leaf", a door's, which hangs on an
// upright hinge through its own origin; the nodes drawn in nothing hung on a flight's are the
// points of its line, whatever their names, and the parts hung on a room's are of that room
func (r *reader) plan() error {
	flown := map[int]bool{}
	for i, n := range r.doc.Nodes {
		if p := r.hangs[i]; n.Mesh == nil && p >= 0 && r.doc.Nodes[p].Mesh == nil &&
			strings.HasPrefix(strings.ToLower(r.doc.Nodes[p].Name), stairing) {
			flown[i] = true
		}
	}
	for i, n := range r.doc.Nodes {
		name := strings.ToLower(n.Name)
		if flown[i] {
			continue
		}
		if n.Mesh != nil {
			if !strings.HasPrefix(name, leafing) {
				continue
			}
			if r.hinge >= 0 {
				return fmt.Errorf("gltf: the nodes %q and %q are each a part on a hinge of "+
					"the file, which hangs one part", r.doc.Nodes[r.hinge].Name, n.Name)
			}
			r.hinge, r.out.Hung = i, &Hung{Hinge: origin(r.rest[i]), Upright: true}
			continue
		}
		switch {
		case strings.HasPrefix(name, rooming):
			r.out.Plan.Rooms = append(r.out.Plan.Rooms, r.box(i))
			if r.rooms == nil {
				r.rooms = map[int]int{}
			}
			r.rooms[i] = len(r.out.Plan.Rooms)
		case strings.HasPrefix(name, dooring):
			r.out.Plan.Doors = append(r.out.Plan.Doors, r.box(i))
		case strings.HasPrefix(name, stairing):
			r.out.Plan.Stairs = append(r.out.Plan.Stairs, r.flight(i, flown))
		case strings.HasPrefix(name, lamping):
			r.out.Plan.Lamps = append(r.out.Plan.Lamps, origin(r.rest[i]))
		}
	}
	return nil
}

// roomOf is the number, from 1, of the plan's room the node at hangs on, the nearest of those
// over it; 0 where it hangs on none
func (r *reader) roomOf(at int) int {
	for hops := 0; at >= 0 && hops <= len(r.hangs); at, hops = r.hangs[at], hops+1 {
		if n, ok := r.rooms[at]; ok {
			return n
		}
	}
	return 0
}

// box is the node at as the box it spans: its corners a unit either side of its origin along
// its own x, y and z, the lowest bit of a corner's number its x, as the file places them
func (r *reader) box(at int) Box {
	b := Box{Name: r.doc.Nodes[at].Name}
	for k := range b.Corners {
		p := [3]float32{-1, -1, -1}
		for axis := range 3 {
			if k>>axis&1 != 0 {
				p[axis] = 1
			}
		}
		b.Corners[k] = r.rest[at].point(p)
	}
	return b
}

// flight is the node at as a flight's box, the points of its line past it those of the nodes
// flown hung on it, by their names
func (r *reader) flight(at int, flown map[int]bool) Box {
	b := r.box(at)
	var points []int
	for i := range flown {
		if r.hangs[i] == at {
			points = append(points, i)
		}
	}
	slices.SortFunc(points, func(i, j int) int {
		return strings.Compare(r.doc.Nodes[i].Name, r.doc.Nodes[j].Name)
	})
	for _, i := range points {
		b.Points = append(b.Points, origin(r.rest[i]))
		b.Landing = append(b.Landing,
			strings.Contains(strings.ToLower(r.doc.Nodes[i].Name), landed))
	}
	return b
}
